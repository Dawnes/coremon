package master

// UPS (NUT): one UPS per device, read from the NUT server on the device's
// address by the master or its remote probe. Monitoring only (probe/nut.go).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"coremon/internal/probe"
	"coremon/internal/proto"
)

const (
	upsListWait  = 30 * time.Second
	upsCharge    = "charge"
	upsRuntime   = "runtime"
	upsLoad      = "load"
	maxUPSStatus = 64
	maxUPSDesc   = 80
)

func (c *Checks) upsTaken(sv *Service) string {
	if sv.Method != probe.MethodNUT {
		return ""
	}
	for _, x := range c.Services {
		if x.ID != sv.ID && x.Method == probe.MethodNUT {
			return "this device already has a UPS (" + x.Name + "): at most one per device"
		}
	}
	return ""
}

func (req *serviceReq) applyUPS(sv *Service) error {
	sv.Greeting, sv.Reverse = false, false
	sv.Interval, sv.Retries, sv.Timeout = probe.NUTInterval, probe.NUTReadings-1, defaultSvcTimeout
	if req.Port != nil {
		sv.Port = *req.Port
	}
	if req.UPS != nil {
		sv.UPS = strings.TrimSpace(*req.UPS)
	}
	if req.MinRuntime != nil {
		sv.MinRuntime = *req.MinRuntime
	}
	return probe.Validate(sv.spec())
}

func (sv *Service) describeUPS() string {
	d := fmt.Sprintf("%s UPS %s port %d, every %ds", sv.Name, sv.UPS, sv.Port, sv.Interval)
	if sv.MinRuntime > 0 {
		d += fmt.Sprintf(", down below %d min runtime", sv.MinRuntime)
	}
	return d
}

func cleanUPS(u *proto.UPSInfo) *proto.UPSInfo {
	if u == nil {
		return nil
	}
	num := func(v *float64, top float64) *float64 {
		if v == nil || !(*v >= 0 && *v <= top) {
			return nil
		}
		x := round2(*v)
		return &x
	}
	return &proto.UPSInfo{Status: cleanText(u.Status, maxUPSStatus), Charge: num(u.Charge, 100), Runtime: num(u.Runtime, 30*daySec), Load: num(u.Load, 1000)}
}

func (sv *Service) noteUPS(u *proto.UPSInfo, t int64) {
	if sv.Method != probe.MethodNUT {
		return
	}
	sv.UPSNow = cleanUPS(u)
	if sv.UPSNow == nil {
		return
	}
	add := func(k string, v *float64, per float64) {
		if v == nil {
			return
		}
		if sv.Series == nil {
			sv.Series = map[string][]valSlot{}
		}
		sv.Series[k] = addVal(sv.Series[k], *v/per, t)
	}
	add(upsCharge, sv.UPSNow.Charge, 1)
	add(upsRuntime, sv.UPSNow.Runtime, 60)
	add(upsLoad, sv.UPSNow.Load, 1)
}

func (sv *Service) viewUPS(v *serviceView, now int64, full bool) {
	v.UPS, v.MinRuntime, v.UPSNow, v.Readings = sv.UPS, sv.MinRuntime, sv.UPSNow, probe.NUTReadings
	if !full {
		return
	}
	v.Series = map[string][]valPoint{}
	for k, xs := range sv.Series {
		v.Series[k] = recentVals(xs, now)
	}
}

// handleUPSList asks the NUT server of a device which UPSes it has, through
// the system that checks the device.
func (s *Server) handleUPSList(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Port int `json:"port"`
	}
	if !readJSON(w, r, &req, 256) {
		return
	}
	if req.Port < 1 || req.Port > 65535 {
		http.Error(w, "the port must be 1-65535", http.StatusBadRequest)
		return
	}
	s.st.mu.Lock()
	d := s.checkDevOr404(w, r, true)
	if d == nil {
		s.st.mu.Unlock()
		return
	}
	addr, by := d.Address, d.Probe
	if addr == "" && d.Agent != nil {
		if l := agentAddresses(d.Agent); len(l) > 0 {
			addr = l[0]
		}
	}
	s.st.mu.Unlock()
	if addr == "" {
		http.Error(w, "this device has no address yet", http.StatusConflict)
		return
	}
	var list []proto.UPSItem
	var err error
	if by == "" {
		ctx, cancel := context.WithTimeout(r.Context(), upsListWait)
		list, err = probe.ListUPS(ctx, addr, req.Port, defaultSvcTimeout*time.Second)
		cancel()
	} else {
		list, err = s.upsListFrom(r, by, proto.UPSListParams{Address: addr, Port: req.Port})
	}
	if err != nil {
		http.Error(w, clip(err.Error(), 200), http.StatusBadGateway)
		return
	}
	out := []map[string]any{}
	for _, u := range list {
		if !probe.ValidUPSName(u.Name) || len(out) == 50 {
			continue
		}
		x := map[string]any{"name": u.Name, "desc": cleanText(u.Desc, maxUPSDesc), "error": cleanText(u.Error, 200)}
		if in := cleanUPS(u.Info); in != nil {
			x["info"], x["text"] = in, probe.UPSText(in)
		}
		out = append(out, x)
	}
	writeJSON(w, map[string]any{"list": out})
}

func (s *Server) upsListFrom(r *http.Request, agentID string, p proto.UPSListParams) ([]proto.UPSItem, error) {
	s.st.mu.Lock()
	a := s.st.st.Agents[agentID]
	if a == nil || a.Status == StatusPending || a.Removing || s.belowMin(a) || !s.online(a, time.Now().Unix()) {
		s.st.mu.Unlock()
		return nil, errors.New("the agent that checks this device is not connected")
	}
	if s.openJobOf(a.ID, proto.CmdUPSList) != nil {
		s.st.mu.Unlock()
		return nil, errors.New("that agent is already asked for a UPS list")
	}
	params, _ := json.Marshal(p)
	j := s.enqueue(a, &Job{Type: proto.CmdUPSList, Params: params, Actor: actor(r), Timeout: int(upsListWait / time.Second)})
	ch := make(chan proto.Result, 1)
	if s.pings == nil {
		s.pings = map[string]chan proto.Result{}
	}
	s.pings[j.ID] = ch
	s.st.mu.Unlock()

	timer := time.NewTimer(upsListWait)
	defer timer.Stop()
	var res proto.Result
	answered := false
	select {
	case res = <-ch:
		answered = true
	case <-timer.C:
	case <-r.Context().Done():
	}
	s.st.mu.Lock()
	delete(s.pings, j.ID)
	if !answered && !j.done() {
		j.Status, j.Finished, j.Error = JobCancelled, time.Now().Unix(), "no answer within 30 s"
		s.st.markJobs()
	}
	s.st.mu.Unlock()
	if !answered {
		return nil, errors.New("the agent did not answer within 30 s")
	}
	if !res.OK {
		return nil, errors.New(cleanText(res.Error, 200))
	}
	var l proto.UPSList
	if json.Unmarshal(res.Data, &l) != nil {
		return nil, errors.New("the agent sent no readable answer")
	}
	return l.List, nil
}
