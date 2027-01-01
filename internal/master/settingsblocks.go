package master

// Settings > General is split into blocks, each saved on its own
// (POST /api/ui/settings/{block}); a block only changes its own settings
// and writes its own audit entry.
//   - agents:  heartbeat, update check interval, lowest allowed agent version
//   - access:  website port, master URL, 2FA code and trusted networks
//   - security: how long a sign-in lasts
//   - lookups: OS support dates, vulnerability checks, GitHub repository, vendor list
//   - history: audit log, job history and check history retention, received probe results
//   - time:    the time zone of the installation
//   - remote:  remote commands (the console on agent device pages)
//   - lldp:    network layout: LLDP, SNMP and how often switches are read

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

type settingsBlock struct {
	CheckIntervalHours int    `json:"check_interval_hours"`
	HeartbeatSec       int    `json:"heartbeat_sec"`
	MinAgentVersion    string `json:"min_agent_version"`
	UIPort             int    `json:"ui_port"`
	MasterURL          string `json:"master_url"`
	OutsideURL         string `json:"outside_url"`
	TFAMode            string `json:"tfa_mode"`
	TFATrusted         string `json:"tfa_trusted"`
	TFANever           string `json:"tfa_never"`
	TFARequired        bool   `json:"tfa_required"`
	SessionHours       int    `json:"session_hours"`
	OSInfoDays         int    `json:"os_info_days"`
	VulnDays           int    `json:"vuln_days"`
	GitHubRepo         string `json:"github_repo"`
	OUIList            bool   `json:"oui_list"`
	RetentionDays      int    `json:"retention_days"`
	CheckHistDays      int    `json:"check_history_days"`
	ProbeResultsShown  bool   `json:"probe_results_shown"`
	DevicesHome        string `json:"devices_home"`
	TimeZone           string `json:"time_zone"`
	RemoteCmds         bool   `json:"remote_commands"`
	RemoteRO           bool   `json:"remote_readonly"`
	LLDP               bool   `json:"lldp"`
	SNMP               bool   `json:"snmp"`
	SNMPMin            int    `json:"snmp_min"`
	SNMPPortSec        int    `json:"snmp_port_sec"`
}

func devicesHome(v string) string {
	if v == "list" {
		return "list"
	}
	return "cards"
}

func (s *Server) handleSettingsBlock(w http.ResponseWriter, r *http.Request) {
	block := r.PathValue("block")
	var req settingsBlock
	if !readJSON(w, r, &req, 8192) {
		return
	}
	bad := func(msg string) { http.Error(w, msg, http.StatusBadRequest) }
	var nets, never []string
	switch block {
	case "agents":
		if req.CheckIntervalHours < 1 || req.CheckIntervalHours > 168 {
			bad("check interval must be 1-168 hours")
			return
		}
		if req.HeartbeatSec < minHeartbeat || req.HeartbeatSec > maxHeartbeat {
			bad(fmt.Sprintf("heartbeat must be %d-%d seconds", minHeartbeat, maxHeartbeat))
			return
		}
	case "access":
		if req.UIPort != 8443 && req.UIPort != 443 {
			bad("website port must be 8443 or 443")
			return
		}
		req.MasterURL = strings.TrimRight(strings.TrimSpace(req.MasterURL), "/")
		if req.MasterURL != "" && !masterURLRe.MatchString(req.MasterURL) {
			bad("the website address must look like https://host:port")
			return
		}
		req.OutsideURL = strings.TrimRight(strings.TrimSpace(req.OutsideURL), "/")
		if req.OutsideURL != "" && !masterURLRe.MatchString(req.OutsideURL) {
			bad("the address for outside devices must look like https://host:port")
			return
		}
		if req.TFAMode != tfaAlways && req.TFAMode != tfaUntrusted {
			bad("2FA mode must be always or untrusted")
			return
		}
		var err error
		if nets, err = parseTrusted(req.TFATrusted); err != nil {
			bad(err.Error())
			return
		}
		if never, err = parseNever(req.TFANever); err != nil {
			bad("never trust: " + err.Error())
			return
		}
		if len(nets) == 0 {
			if req.TFARequired {
				bad("enter a trusted network first")
				return
			}
			req.TFAMode = tfaAlways
		}
		if req.TFARequired && userFrom(r).TOTPSecret == "" && !inTrustedNet(Settings{TFATrusted: nets, TFANever: never}, clientIP(r)) {
			bad("you would lock yourself out: turn on 2FA for your own account first, or add your current address to the trusted networks")
			return
		}
	case "security":
		if !validSessionHours(req.SessionHours) {
			bad("sign out after must be 4, 12 or 24 hours")
			return
		}
	case "lookups":
		if !validOSInfoDays(req.OSInfoDays) {
			bad("OS support lookup must be every 3, 14, 30 or 90 days")
			return
		}
		if !validVulnDays(req.VulnDays) {
			bad("vulnerability check must be every 1, 7, 30 or 90 days")
			return
		}
		req.GitHubRepo = strings.Trim(strings.TrimSpace(req.GitHubRepo), "/")
		req.GitHubRepo = strings.TrimPrefix(req.GitHubRepo, "https://github.com/")
		if req.GitHubRepo != "" && !ghRepoRe.MatchString(req.GitHubRepo) {
			bad("GitHub repository must look like owner/name")
			return
		}
	case "history":
		if req.RetentionDays < minRetention || req.RetentionDays > maxRetention {
			bad(fmt.Sprintf("retention must be %d-%d days", minRetention, maxRetention))
			return
		}
		if req.CheckHistDays < minCheckHistDays || req.CheckHistDays > maxCheckHistDays {
			bad(fmt.Sprintf("check history must be %d-%d days", minCheckHistDays, maxCheckHistDays))
			return
		}
		switch req.DevicesHome {
		case "", "cards":
			req.DevicesHome = ""
		case "list":
		default:
			bad("the Devices menu opens on cards or list")
			return
		}
	case "time":
		if !tzNameRe.MatchString(req.TimeZone) {
			bad("choose a time zone")
			return
		}
		if _, err := time.LoadLocation(req.TimeZone); err != nil {
			bad("unknown time zone " + req.TimeZone)
			return
		}
	case "lldp":
		if !slices.Contains(snmpChoices, req.SNMPMin) {
			bad("a full scan can run every 5, 15 or 30 minutes, or every 1, 3, 12 or 24 hours")
			return
		}
		if !slices.Contains(portCheckChoices, req.SNMPPortSec) {
			bad("a quick scan can run every 30 seconds, or every 1, 2, 3, 5, 10 or 15 minutes")
			return
		}
	case "remote":
	default:
		http.Error(w, "unknown settings block", http.StatusNotFound)
		return
	}

	who, ip := actor(r), clientIP(r)
	s.st.mu.Lock()
	old := s.st.st.Settings
	set := &s.st.st.Settings
	var detail string
	switch block {
	case "agents":
		if req.MinAgentVersion != "" && !contains(s.repo.coreVersions(), req.MinAgentVersion) {
			s.st.mu.Unlock()
			bad("lowest allowed agent version must be one of the versions stored on the master")
			return
		}
		if req.MinAgentVersion != "" {
			set.MinAgentVersion = req.MinAgentVersion
		}
		set.CheckIntervalHours, set.HeartbeatSec = req.CheckIntervalHours, req.HeartbeatSec
		detail = fmt.Sprintf("heartbeat=%ds check=%dh min-agent=%s", set.HeartbeatSec, set.CheckIntervalHours, set.MinAgentVersion)
	case "access":
		set.UIPort, set.MasterURL, set.OutsideURL, set.TFAMode, set.TFATrusted, set.TFANever = req.UIPort, req.MasterURL, req.OutsideURL, req.TFAMode, nets, never
		set.TFARequired = req.TFARequired
		detail = fmt.Sprintf("port=%d url=%q outside=%q", set.UIPort, set.MasterURL, set.OutsideURL)
	case "security":
		set.SessionHours = req.SessionHours
		s.sess.setHours(set.SessionHours)
		detail = fmt.Sprintf("sign out after %d hours (was %d)", set.SessionHours, old.SessionHours)
	case "lookups":
		set.OSInfoDays, set.VulnDays, set.GitHubRepo, set.GitHubSeeded, set.OUIOff = req.OSInfoDays, req.VulnDays, req.GitHubRepo, true, !req.OUIList
		detail = fmt.Sprintf("os-info=%dd vulns=%dd repo=%q vendor-list=%s", set.OSInfoDays, set.VulnDays, set.GitHubRepo, onOff(req.OUIList))
	case "history":
		set.RetentionDays, set.CheckHistDays, set.ProbeResultsShown, set.DevicesHome = req.RetentionDays, req.CheckHistDays, req.ProbeResultsShown, req.DevicesHome
		detail = fmt.Sprintf("retention=%dd check-history=%dd devices-opens-on=%s", set.RetentionDays, set.CheckHistDays, devicesHome(set.DevicesHome))
	case "time":
		set.TimeZone = req.TimeZone
		detail = "time zone " + old.TimeZone + " → " + set.TimeZone
	case "remote":
		set.RemoteCmds, set.RemoteRO = req.RemoteCmds, req.RemoteRO
		detail = fmt.Sprintf("remote commands %s, read-only users %s", onOff(set.RemoteCmds), onOff(set.RemoteRO))
		if !set.RemoteCmds {
			s.cons = nil
		}
	case "lldp":
		detail = "LLDP " + onOff(req.LLDP) + ", SNMP " + onOff(req.SNMP) + ", full scan " + everyText(req.SNMPMin) + ", quick scan " + everySecText(req.SNMPPortSec)
		set.SNMPOff, set.SNMPMin, set.SNMPPortSec = !req.SNMP, req.SNMPMin, req.SNMPPortSec
		if set.SNMPOff {
			s.snmp.mu.Lock()
			s.snmp.m = nil
			s.snmp.mu.Unlock()
		}
		if set.LLDPOff == req.LLDP {
			set.LLDPOff = !req.LLDP
			for _, a := range s.st.st.Agents {
				a.LLDP, a.Neighbors = nil, nil
				s.wake(a.ID)
			}
		}
	}
	now := *set
	s.st.markDirty()
	s.st.mu.Unlock()

	s.audit.write(who, ip, "settings."+block, "", detail)
	if old.ProbeResultsShown != now.ProbeResultsShown {
		s.audit.write(who, ip, "settings.probe_results", "", "show received probe results on Remote Probes: "+onOff(now.ProbeResultsShown))
	}
	if old.TFAMode != now.TFAMode || strings.Join(old.TFATrusted, ",") != strings.Join(now.TFATrusted, ",") || strings.Join(old.TFANever, ",") != strings.Join(now.TFANever, ",") {
		s.audit.write(who, ip, "settings.2fa_trusted", "", fmt.Sprintf("ask 2FA code: %s; trusted networks: %s; never trust: %s", tfaModeText(now.TFAMode),
			orNone(strings.Join(now.TFATrusted, ", ")), orNone(strings.Join(now.TFANever, ", "))))
	}
	if old.TFARequired != now.TFARequired {
		s.audit.write(who, ip, "settings.2fa_required", "", "refuse users without 2FA from untrusted networks: "+onOff(now.TFARequired))
	}
	if old.OSInfoDays != now.OSInfoDays {
		s.kickOSInfo()
	}
	if old.VulnDays != now.VulnDays {
		s.kickVulns()
	}
	if old.OUIOff && !now.OUIOff {
		select {
		case s.net.ouiKick <- struct{}{}:
		default:
		}
	}
	if old.GitHubRepo != now.GitHubRepo {
		s.kickIndex()
	}
	if old.RetentionDays != now.RetentionDays || old.CheckHistDays != now.CheckHistDays {
		s.setNextPurge(purgeAfterChange(time.Now()))
	}
	if old.UIPort != now.UIPort && s.handler != nil {
		s.applyUIPort(s.handler)
	}
	res := map[string]any{"settings": now, "next_purge": s.nextPurgeAt().Unix(), "ui_port_error": s.uiPortError()}
	for k, v := range tfaView(now, ip) {
		res[k] = v
	}
	writeJSON(w, res)
}
