// Package agent: enrollment, the poll loop, running commands and self-update.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"crypto/ed25519"

	"coremon/internal/feature"
	"coremon/internal/feature/apps"
	"coremon/internal/feature/system"
	"coremon/internal/feature/updates"
	"coremon/internal/probe"
	"coremon/internal/proto"
	"coremon/internal/seal"
)

func features() []feature.Feature {
	return []feature.Feature{updates.New(), system.New(), apps.New()}
}

type Options struct {
	ConfigPath string
	StateDir   string
	Version    string
	RunLock    bool // take the one-agent-at-a-time lock (the real program; not tests)
}

type Agent struct {
	opt       Options
	cfg       Config
	id        Identity
	cl        *client
	out       *outputBuffer
	feats     map[string]feature.Feature
	infos     []proto.FeatureInfo
	locks     map[string]*sync.Mutex
	mu        sync.Mutex
	running   map[string]bool
	heartbeat int
	exitReq   chan int
	agentKey  ed25519.PrivateKey
	mode      Mode
	locked    bool // report_only_locked from agent.json, read at start
	pr        *prober
	met       *meter
	gs        *guestWatch
	hw        *healthWatch
	nb        *lldpWatch
}

type Mode struct {
	ReportOnly bool  `json:"report_only"`
	Since      int64 `json:"since"`
}

func (a *Agent) modePath() string { return filepath.Join(a.opt.StateDir, "mode.json") }

func (a *Agent) reportOnly() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.mode.ReportOnly
}

var errReportLocked = errors.New("report-only mode is locked on this device (report_only_locked in agent.json): change it there")

var errConsoleDisabled = errors.New("the console is disabled on this device")

var errRebootDisabled = errors.New("reboot is disabled on this device")

func (a *Agent) consoleOff() error {
	if a.cfg.ConsoleDisabled {
		return errConsoleDisabled
	}
	return nil
}

func (a *Agent) setMode(reportOnly bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !reportOnly && a.locked {
		return errReportLocked
	}
	if a.mode.ReportOnly == reportOnly {
		return nil
	}
	m := Mode{ReportOnly: reportOnly, Since: time.Now().Unix()}
	if err := saveJSON(a.modePath(), m, 0o600); err != nil {
		return err
	}
	a.mode = m
	if reportOnly {
		log.Printf("report-only mode ON: no checks, installs or reboots until the master allows changes")
	} else {
		log.Printf("report-only mode OFF: changes allowed")
	}
	return nil
}

func Run(ctx context.Context, opt Options) (int, error) {
	if opt.RunLock {
		if err := takeRunLock(); err != nil {
			return 1, err
		}
	}
	a := &Agent{opt: opt, running: map[string]bool{}, exitReq: make(chan int, 1),
		feats: map[string]feature.Feature{}, locks: map[string]*sync.Mutex{}, heartbeat: 60, pr: newProber(), met: newMeter(), gs: newGuestWatch(), hw: newHealthWatch(), nb: newLLDPWatch()}
	for _, f := range features() {
		info := f.Info()
		a.feats[info.Name] = f
		a.infos = append(a.infos, info)
		a.locks[info.Name] = &sync.Mutex{}
	}
	if err := loadJSON(opt.ConfigPath, &a.cfg); err != nil {
		return 1, fmt.Errorf("read config %s: %w", opt.ConfigPath, err)
	}
	if err := a.cfg.validate(); err != nil {
		return 1, fmt.Errorf("config: %w", err)
	}
	if err := os.MkdirAll(opt.StateDir, 0o700); err != nil {
		return 1, err
	}
	if err := loadJSON(a.modePath(), &a.mode); err != nil && !os.IsNotExist(err) {
		log.Printf("mode file unreadable (%v): staying in report-only mode until the master decides", err)
		a.mode = Mode{ReportOnly: true}
	}
	a.locked = a.cfg.ReportOnlyLocked
	if a.locked {
		if err := a.setMode(true); err != nil {
			return 1, fmt.Errorf("report-only lock: %w", err)
		}
		log.Printf("starting in report-only mode, locked in %s", opt.ConfigPath)
	} else if a.mode.ReportOnly {
		log.Printf("starting in report-only mode")
	}
	key, err := loadAgentKey(filepath.Join(opt.StateDir, "agent.key"))
	if err != nil {
		return 1, fmt.Errorf("agent key: %w", err)
	}
	a.agentKey = key
	a.cl = newSealedClient(a.cfg.MasterURL, a.cfg.MasterKeys, key)

	if err := a.ensureEnrolled(ctx); err != nil {
		if errors.Is(err, errDeviceLimit) {
			log.Printf("registration refused: %v; the agent stops and tries again at the next start", err)
			stopService()
			return 0, nil
		}
		return 1, err
	}
	a.cl.setAgentID(a.id.AgentID)
	a.out = newOutputBuffer(a.cl)

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go a.out.loop(ctx)
	go a.pr.loop(ctx)
	go a.met.loop(ctx)
	go a.gs.loop(ctx)
	go a.hw.loop(ctx)
	go a.nb.loop(ctx)
	go a.probeSendLoop(ctx)
	go a.pollLoop(ctx)

	log.Printf("coremon agent %s running as %s, master %s", opt.Version, a.id.AgentID, a.cfg.MasterURL)
	select {
	case <-ctx.Done():
		return 0, nil
	case code := <-a.exitReq:
		return code, nil
	}
}

// The master has its maximum number of devices: the agent stops instead of
// retrying, and "status" shows why.
var errDeviceLimit = errors.New("the master has reached its device limit")

type Refused struct {
	At     int64  `json:"at"`
	Reason string `json:"reason"`
}

func refusedPath(stateDir string) string { return filepath.Join(stateDir, "refused.json") }

func (a *Agent) identityPath() string { return filepath.Join(a.opt.StateDir, "identity.json") }

func (a *Agent) ensureEnrolled(ctx context.Context) error {
	if err := loadJSON(a.identityPath(), &a.id); err == nil && a.id.AgentID != "" {
		return nil
	}
	if a.cfg.Token == "" {
		return errors.New("not enrolled and no enrollment token in config")
	}
	backoff := 10 * time.Second
	for {
		var resp proto.EnrollResponse
		err := a.cl.postJSON(ctx, "/api/agent/enroll", proto.EnrollRequest{
			Token: a.cfg.Token, CoreVersion: a.opt.Version, Facts: collectFacts(),
			AgentKey: seal.AgentKey(a.agentKey.Public().(ed25519.PublicKey)),
		}, &resp, 30*time.Second)
		if err == nil {
			a.id = Identity{AgentID: resp.AgentID, SigningKey: resp.SigningKey}
			if err := saveJSON(a.identityPath(), a.id, 0o600); err != nil {
				return fmt.Errorf("save identity: %w", err)
			}

			a.dropToken()
			os.Remove(refusedPath(a.opt.StateDir))
			log.Printf("enrolled as %s; waiting for approval in the master UI", a.id.AgentID)
			return nil
		}
		var he *httpError
		if errors.As(err, &he) && he.Status == http.StatusConflict && strings.Contains(he.Body, "device limit") {
			saveJSON(refusedPath(a.opt.StateDir), Refused{At: time.Now().Unix(), Reason: he.Body}, 0o600)
			return fmt.Errorf("%w: %s", errDeviceLimit, he.Body)
		}
		log.Printf("enrollment failed: %v (retrying in %s)", err, backoff)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(backoff):
		}
		if backoff < 5*time.Minute {
			backoff *= 2
		}
	}
}

func (a *Agent) runningIDs() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	ids := []string{}
	for id := range a.running {
		ids = append(ids, id)
	}
	return ids
}

func (a *Agent) pollLoop(ctx context.Context) {
	backoff := 2 * time.Second
	for ctx.Err() == nil {
		var resp proto.PollResponse

		timeout := time.Duration(a.heartbeat+30) * time.Second
		rep, taken := a.pr.take(probeBatch, time.Now())
		met, metTaken := a.met.take(time.Now())
		guests := a.gs.take(time.Now())
		health, healthTaken := a.hw.take(time.Now())
		err := a.cl.postJSON(ctx, "/api/agent/poll", proto.PollRequest{
			Protocol:        proto.ProtocolVersion,
			CoreVersion:     a.opt.Version,
			Facts:           collectFacts(),
			Features:        a.infos,
			Running:         a.runningIDs(),
			ReportOnly:      a.reportOnly(),
			ReportLocked:    a.locked,
			ConsoleDisabled: a.cfg.ConsoleDisabled,
			RebootDisabled:  a.cfg.RebootDisabled,
			Pins:            pinsNow(a.cl),
			Probe:           &rep,
			Metrics:         met,
			Guests:          guests,
			Health:          health,
			LLDP:            a.nb.report(time.Now()),
		}, &resp, timeout)
		if err != nil {
			a.pr.putBack(taken)
			a.met.putBack(metTaken)
			a.hw.putBack(healthTaken)
			if ctx.Err() != nil {
				return
			}
			wait := backoff
			var he *httpError
			if errors.As(err, &he) && (he.Status == 401 || he.Status == 403) {
				if a.tokenPending() {
					log.Printf("master does not know this agent (%d); enrolling again with the new token", he.Status)
					if err := a.reenroll(ctx); err == nil {
						backoff = 2 * time.Second
						continue
					}
				}
				wait = 5 * time.Minute
				log.Printf("master rejected this agent (%d): revoked or removed; retrying in %s", he.Status, wait)
			} else {
				log.Printf("poll failed: %v (retry in %s)", err, wait)
				if backoff < time.Minute {
					backoff *= 2
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
			continue
		}
		backoff = 2 * time.Second
		a.gs.sent(guests, time.Now())
		a.hw.ask(resp.Health)
		a.nb.set(resp.LLDP)
		if resp.Heartbeat >= 5 && resp.Heartbeat <= 600 {
			a.heartbeat = resp.Heartbeat
		}
		if a.tokenPending() {
			a.dropToken()
		}

		for _, c := range resp.Commands {
			if immediate(c.Type) && a.claim(c.ID) {
				a.execute(ctx, c)
			}
			if slowImmediate(c.Type) && a.claim(c.ID) {
				go a.execute(ctx, c)
			}
		}
		for _, c := range resp.Commands {
			if immediate(c.Type) || slowImmediate(c.Type) {
				continue
			}
			switch a.claimLimited(c.ID) {
			case claimed:
				go a.execute(ctx, c)
			case claimBusy:
				go a.reject(ctx, c, errBusy)
			}
		}
	}
}

func immediate(t string) bool {
	return t == proto.CmdSetMode || t == proto.CmdSetPins || t == proto.CmdPing || t == proto.CmdProbeList || t == proto.CmdProbeClear ||
		t == proto.CmdConsoleStop
}

func slowImmediate(t string) bool {
	return t == proto.CmdGuests || t == proto.CmdUnitLog || t == proto.CmdConsole || t == proto.CmdPortScan || t == proto.CmdNetPing || t == proto.CmdUPSList
}

func (a *Agent) claim(id string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.running[id] {
		return false
	}
	a.running[id] = true
	return true
}

const maxRunning = 16

type claimResult int

const (
	claimDuplicate claimResult = iota
	claimed
	claimBusy
)

func (a *Agent) claimLimited(id string) claimResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.running[id] {
		return claimDuplicate
	}
	if len(a.running) >= maxRunning {
		return claimBusy
	}
	a.running[id] = true
	return claimed
}

var errBusy = fmt.Errorf("agent busy: %d commands already in progress; try again later", maxRunning)

func (a *Agent) reject(ctx context.Context, c proto.Command, err error) {
	res := proto.Result{CommandID: c.ID, OK: false, Error: err.Error()}
	for attempt := 0; attempt < 3; attempt++ {
		if perr := a.cl.postJSON(ctx, "/api/agent/result", res, nil, 30*time.Second); perr == nil {
			return
		}
		time.Sleep(time.Duration(attempt+1) * 2 * time.Second)
	}
}

var errReportOnly = errors.New("this system is in report-only mode: it refuses checks, installs and reboots until the master allows changes")

func (a *Agent) callFeature(ctx context.Context, c proto.Command, timeout time.Duration) (data json.RawMessage, err error) {
	f := a.feats[c.Feature]
	if f == nil {
		return nil, fmt.Errorf("this agent has no feature %q", c.Feature)
	}
	l := a.locks[c.Feature]
	l.Lock()
	defer l.Unlock()
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("internal error in %s.%s: %v", c.Feature, c.Action, p)
		}
	}()
	fc := feature.NewCtx(ctx, c.Params, func(s string) { a.out.add(c.ID, s) })
	res, err := f.Call(fc, c.Action)
	if ctx.Err() == context.DeadlineExceeded {
		return nil, fmt.Errorf("action timed out after %s", timeout)
	}
	if res != nil {
		data, _ = json.Marshal(res)
	}
	return data, err
}

func (a *Agent) execute(ctx context.Context, c proto.Command) {
	logf := func(format string, args ...any) { a.out.add(c.ID, fmt.Sprintf(format, args...)) }
	timeout := time.Duration(c.Timeout) * time.Second
	if timeout <= 0 {
		timeout = time.Hour
	}
	var data json.RawMessage
	var err error
	after := func() {}

	switch c.Type {
	case proto.CmdAction:
		if a.reportOnly() && c.Feature != "apps" {
			err = errReportOnly
			break
		}
		if a.cfg.RebootDisabled && c.Feature == "system" && c.Action == "reboot" {
			err = errRebootDisabled
			break
		}
		data, err = a.callFeature(ctx, c, timeout)
		healthStale()
	case proto.CmdPing:
		keys, used := a.cl.getPins()
		data, _ = json.Marshal(proto.PingReply{TimeMs: time.Now().UnixMilli(), Version: a.opt.Version, KeyUsed: used, Keys: keys})
	case proto.CmdSetPins:
		var p proto.PinParams
		if err = json.Unmarshal(c.Params, &p); err == nil {
			err = a.setPins(p.Pins)
		}
		if err == nil {
			data, _ = json.Marshal(p)
			logf("master keys: slot 1 %s, slot 2 %s", shortPin(p.Pins[0]), shortPin(p.Pins[1]))
		}
	case proto.CmdSetMode:
		var p proto.ModeParams
		if err = json.Unmarshal(c.Params, &p); err == nil {
			err = a.setMode(p.ReportOnly)
		}
		if err == nil {
			data, _ = json.Marshal(p)
			if p.ReportOnly {
				logf("report-only mode on")
			} else {
				logf("changes allowed")
			}
		}
	case proto.CmdProbeList:
		// Allowed in report-only mode too: probing only looks at the network.
		var l proto.ProbeList
		if err = json.Unmarshal(c.Params, &l); err == nil {
			err = a.pr.setList(l, time.Now())
		}
		if err == nil {
			v, n := a.pr.version()
			data, _ = json.Marshal(proto.ProbeAck{Version: v, Checks: n})
			logf("check list %s: %d check(s)", shortVer(v), n)
		}
	case proto.CmdGuests:
		// Allowed in report-only mode too: it only reads.
		r := a.gs.collect(ctx, true, time.Now())
		if r == nil {
			err = errors.New("this device is not a Proxmox VE host")
			break
		}
		data, _ = json.Marshal(r)
		a.gs.sent(r, time.Now())
		logf("%d container(s) and VM(s) on node %s", len(r.Guests), r.Node)
	case proto.CmdUnitLog:
		// Allowed in report-only mode too: it only reads. The lines go into
		// the result only, not into the job output.
		var p proto.UnitLogParams
		var l *proto.UnitLog
		if err = json.Unmarshal(c.Params, &p); err == nil {
			if l, err = unitLog(p.Unit); err == nil {
				data, _ = json.Marshal(l)
			}
		}
	case proto.CmdPortScan:
		// Allowed in report-only mode too: it only looks at the network.
		var p proto.PortScanParams
		var r *proto.PortScanResult
		if err = json.Unmarshal(c.Params, &p); err == nil {
			sctx, cancel := context.WithTimeout(ctx, timeout)
			r, err = portScan(sctx, p)
			cancel()
			if err == nil {
				data, _ = json.Marshal(r)
				logf("detailed scan of %d device(s), %d ports each", len(r.Hosts), len(p.Ports))
			}
		}
	case proto.CmdUPSList:
		// Allowed in report-only mode too: it only looks at the network.
		var p proto.UPSListParams
		var l []proto.UPSItem
		if err = json.Unmarshal(c.Params, &p); err == nil {
			if err = probe.ValidAddress(p.Address); err == nil && (p.Port < 1 || p.Port > 65535) {
				err = errors.New("invalid port")
			}
		}
		if err == nil {
			if l, err = probe.ListUPS(ctx, p.Address, p.Port, 5*time.Second); err == nil {
				data, _ = json.Marshal(proto.UPSList{List: l})
			}
		}
	case proto.CmdConsole:
		// The agent decides what may run (console.go); refused in
		// report-only mode. The output goes up as it comes.
		if err = a.consoleOff(); err == nil {
			data, _ = json.Marshal(a.console(ctx, c))
		}
	case proto.CmdConsoleStop:
		var p proto.ConsoleStopParams
		if err = json.Unmarshal(c.Params, &p); err == nil {
			consoleStopRun(p.Run)
		}
	case proto.CmdNetPing:
		if a.reportOnly() {
			err = errReportOnly
			break
		}
		var p proto.NetPingParams
		var r proto.NetPingResult
		if err = json.Unmarshal(c.Params, &p); err == nil {
			if r, err = probe.NetPing(ctx, p); err == nil {
				data, _ = json.Marshal(r)
			}
		}
	case proto.CmdProbeClear:
		a.pr.clear()
		data, _ = json.Marshal(proto.ProbeAck{})
		logf("check list cleared; waiting for a new one")
	case proto.CmdCoreUpdate:
		// Only ever upward: the version is part of what the release key
		// signs, so a lower or equal one is refused whatever the master asks.
		if err = upgradeOnly(a.opt.Version, c.Artifact); err == nil {
			err = selfUpdate(ctx, a.cl, a.id.SigningKey, c.Artifact, logf)
		}
		if err == nil {
			logf("agent replaced; restarting")
			after = func() { a.requestExit(exitRestart) }
		}
	case proto.CmdUninstall:
		logf("uninstalling agent from this system")
		after = func() {
			if err := uninstall(a.opt); err != nil {
				log.Printf("uninstall: %v", err)
			}
			a.requestExit(0)
		}
	default:
		err = fmt.Errorf("unknown command type %q", c.Type)
	}

	res := proto.Result{CommandID: c.ID, OK: err == nil, Data: data}
	if err != nil {
		res.Error = err.Error()
		logf("ERROR: %v", err)
	}
	a.out.flush(ctx)
	for attempt := 0; attempt < 5; attempt++ {
		if perr := a.cl.postJSON(ctx, "/api/agent/result", res, nil, 30*time.Second); perr == nil {
			break
		} else {
			log.Printf("result upload failed: %v", perr)
			time.Sleep(time.Duration(attempt+1) * 2 * time.Second)
		}
	}
	a.mu.Lock()
	delete(a.running, c.ID)
	a.mu.Unlock()
	after()
}

func shortVer(v string) string {
	if v == "" {
		return "(empty)"
	}
	if len(v) > 8 {
		return v[:8]
	}
	return v
}

const exitRestart = 75

func (a *Agent) requestExit(code int) {
	select {
	case a.exitReq <- code:
	default:
	}
}
