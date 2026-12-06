// Package proto defines the messages between agent and master. The agent always connects out.
package proto

import "encoding/json"

const ProtocolVersion = 5

type Facts struct {
	Hostname  string   `json:"hostname"`
	OSName    string   `json:"os_name"`
	OSID      string   `json:"os_id"`
	OSVersion string   `json:"os_version"`
	Kernel    string   `json:"kernel"`
	OS        string   `json:"os"`
	Arch      string   `json:"arch"`
	Virt      string   `json:"virt"`
	UptimeSec int64    `json:"uptime_sec"`
	CPUs      int      `json:"cpus"`
	MemTotal  uint64   `json:"mem_total"`
	IPs       []string `json:"ips"`

	Gateway   string   `json:"gateway,omitempty"`
	GatewayIf string   `json:"gateway_if,omitempty"`
	DNS       []string `json:"dns,omitempty"`
	DNSVia    string   `json:"dns_via,omitempty"`

	// The platform (Proxmox VE or Backup Server), the main network card and
	// every address with its origin.
	Platform *Platform  `json:"platform,omitempty"`
	NIC      *NIC       `json:"nic,omitempty"`
	Addrs    []AddrInfo `json:"addrs,omitempty"`

	Health *Health `json:"health,omitempty"`
}

// Platform: what the device is besides its operating system.
type Platform struct {
	ID      string `json:"id"`   // "pve" (Proxmox VE) or "pbs" (Proxmox Backup Server)
	Name    string `json:"name"` // e.g. "Proxmox VE"
	Version string `json:"version"`
}

// NIC: the network card the default route goes through. A bridge, bond or
// VLAN is followed to the physical card below it (Phys).
type NIC struct {
	Iface   string `json:"iface"`          // the interface of the default route, e.g. "vmbr0"
	Phys    string `json:"phys,omitempty"` // the physical card below it, e.g. "enp3s0"
	MAC     string `json:"mac"`
	Virtual bool   `json:"virtual,omitempty"` // a virtual card (VM, container)
}

// AddrInfo: one address of the device and how it was set.
type AddrInfo struct {
	IP     string `json:"ip"`
	Prefix int    `json:"prefix"`
	Iface  string `json:"iface"`
	Origin string `json:"origin"` // "static", "dhcp", "slaac" or "" (unknown)
}

type Health struct {
	At          int64    `json:"at"`
	FailedCount int      `json:"failed_count"`
	Failed      []string `json:"failed"`
	AutoUpdates string   `json:"auto_updates"`
	LastUpgrade *Upgrade `json:"last_upgrade,omitempty"`
}

type Upgrade struct {
	Time     int64  `json:"time"`
	Packages int    `json:"packages"`
	By       string `json:"by"`
}

type ActionSpec struct {
	Name     string `json:"name"`
	Title    string `json:"title"`
	Timeout  int    `json:"timeout"`
	Mutating bool   `json:"mutating"`
}

type FeatureInfo struct {
	Name    string       `json:"name"`
	Title   string       `json:"title"`
	Actions []ActionSpec `json:"actions"`
}

func (f *FeatureInfo) Action(name string) *ActionSpec {
	if f == nil {
		return nil
	}
	for i := range f.Actions {
		if f.Actions[i].Name == name {
			return &f.Actions[i]
		}
	}
	return nil
}

type EnrollRequest struct {
	Token       string `json:"token"`
	CoreVersion string `json:"core_version"`
	Facts       Facts  `json:"facts"`
	AgentKey    string `json:"agent_key,omitempty"`
}

type EnrollResponse struct {
	AgentID    string `json:"agent_id"`
	Secret     string `json:"secret"`
	SigningKey string `json:"signing_key"`
}

type PollRequest struct {
	Protocol    int           `json:"protocol"`
	CoreVersion string        `json:"core_version"`
	Facts       Facts         `json:"facts"`
	Features    []FeatureInfo `json:"features"`
	Running     []string      `json:"running"`
	ReportOnly  bool          `json:"report_only"`
	// ReportLocked: report-only is set in the device's own agent.json and
	// cannot be switched off by the master.
	ReportLocked bool      `json:"report_locked,omitempty"`
	Pins         [2]string `json:"pins"`
	// Probe: set by agents that check agentless devices for the master.
	Probe *ProbeReport `json:"probe,omitempty"`
	// Metrics: the agent's own disk, memory and load readings.
	Metrics *Metrics `json:"metrics,omitempty"`
	// Guests: on a Proxmox VE host, its containers and VMs; sent when
	// something changed and at least every 15 minutes.
	Guests *GuestReport `json:"guests,omitempty"`
}

// CmdGuests: read the containers and VMs right away; result data GuestReport.
const CmdGuests = "pve.guests"

// CmdUnitLog: the status and last log lines of one failed service, asked
// for by an administrator; params UnitLogParams, result data UnitLog. The
// agent only answers for a unit that is in its own failed list now.
const CmdUnitLog = "system.unitlog"

type UnitLogParams struct {
	Unit string `json:"unit"` // as the master shows it
}

type UnitLog struct {
	Unit   string `json:"unit"`
	Status string `json:"status"` // systemctl status (or rc-service status)
	Log    string `json:"log"`    // the last log lines since the last boot
	Lines  int    `json:"lines"`  // how many were asked for
}

// UnitLogLines: how many log lines CmdUnitLog sends.
const UnitLogLines = 75

// Remote console: one command line typed in the console popup. The output
// goes through the normal output upload (OutputItem with the command ID) as
// it comes; the result says how it ended (data ConsoleEnd). CmdConsoleStop
// ends a running line early (params ConsoleStopParams).
const (
	CmdConsole     = "console.run"
	CmdConsoleStop = "console.stop"
)

// Console modes: what the user may run. Full (admins): anything except the
// agent's fixed list of forbidden commands; readonly: only the agent's few
// read-only commands.
const (
	ConsoleFull     = "full"
	ConsoleReadOnly = "readonly"
)

type ConsoleParams struct {
	Line string `json:"line"`
	Mode string `json:"mode"`
	Cwd  string `json:"cwd,omitempty"` // the session's current directory ("" = /root)
}

type ConsoleStopParams struct {
	Run string `json:"run"` // the command ID of the line to stop
}

type ConsoleEnd struct {
	Code    int    `json:"code"`              // exit code (-1: not started or killed)
	Denied  bool   `json:"denied,omitempty"`  // not allowed: nothing was run
	Timeout bool   `json:"timeout,omitempty"` // stopped after ConsoleLimitSec
	Stopped bool   `json:"stopped,omitempty"` // stopped by the user
	Clipped bool   `json:"clipped,omitempty"` // more output than ConsoleMaxOutput
	Cwd     string `json:"cwd,omitempty"`     // the current directory after the line (cd)
}

const (
	ConsoleLimitSec  = 15
	ConsoleMaxOutput = 64 << 10
	ConsoleMaxLine   = 2048
)

// GuestReport: the containers and VMs on this Proxmox VE node (not those on
// other nodes of a cluster).
type GuestReport struct {
	Node   string  `json:"node"`
	Guests []Guest `json:"guests"`
	Error  string  `json:"error,omitempty"` // the list could not be read
}

type Guest struct {
	ID       int      `json:"id"`
	Name     string   `json:"name"`
	Type     string   `json:"type"`   // "vm" or "lxc"
	Status   string   `json:"status"` // "running", "stopped", "paused", …
	Template bool     `json:"template,omitempty"`
	CPUs     int      `json:"cpus,omitempty"`
	MaxMem   uint64   `json:"max_mem,omitempty"` // bytes
	Mem      uint64   `json:"mem,omitempty"`     // bytes in use
	Uptime   int64    `json:"uptime,omitempty"`  // seconds, at sending
	MACs     []string `json:"macs,omitempty"`    // lower case
	IPs      []string `json:"ips,omitempty"`     // as far as Proxmox knows them
}

// Metrics: every 60 s the agent reads its filesystems, memory and load;
// the readings not yet delivered go with the next poll.
type Metrics struct {
	Disks   []DiskInfo     `json:"disks"`             // the filesystems now (local ones; no tmpfs, overlay, squashfs)
	Samples []MetricSample `json:"samples,omitempty"` // oldest first
}

type DiskInfo struct {
	Mount string `json:"mount"`
	FS    string `json:"fs"`
	Size  uint64 `json:"size"` // bytes
}

type MetricSample struct {
	AgoMs    int64     `json:"ago_ms"` // how long before sending it was read
	Load1    float64   `json:"load1"`
	Load5    float64   `json:"load5"`
	Load15   float64   `json:"load15"`
	CPUs     int       `json:"cpus"`
	MemTotal uint64    `json:"mem_total"` // bytes
	MemAvail uint64    `json:"mem_avail"` // bytes the system can still give out without swapping
	Disks    []DiskUse `json:"disks,omitempty"`
}

type DiskUse struct {
	Mount string `json:"mount"`
	Size  uint64 `json:"size"`  // bytes
	Free  uint64 `json:"free"`  // bytes free, including those reserved for root
	Avail uint64 `json:"avail"` // bytes free for normal users
}

// Remote probe: the master gives an agent a complete check list (never only
// the changes); the agent runs the checks on its own schedule and reports
// the results with every poll, and right away when a status changes (op
// "probe", body ProbeReport). The list lives in the agent's memory only.
const (
	CmdProbeList  = "probe.list"  // params ProbeList; result data ProbeAck
	CmdProbeClear = "probe.clear" // drop the list and all pending results; result data ProbeAck
)

type ProbeCheck struct {
	ID   string `json:"id"`   // the master's id of the check
	Kind string `json:"kind"` // "ping", "tcp", "https", "dns" or "cert"
	// Address: an IP address, or a name the agent looks up before every
	// check (IPv4 first; IPv6 only with IPv6 connectivity).
	Address  string `json:"address"`
	Port     int    `json:"port,omitempty"`
	Greeting bool   `json:"greeting,omitempty"`
	Reverse  bool   `json:"reverse,omitempty"` // tcp: reachable counts as down
	// https: hostname for SNI and the Host header (not looked up), path,
	// accepted status codes, certificate checks.
	Host      string `json:"host,omitempty"`
	Path      string `json:"path,omitempty"`
	Codes     string `json:"codes,omitempty"`
	CertValid bool   `json:"cert_valid,omitempty"`
	CertDays  int    `json:"cert_days,omitempty"`
	// cert: Host is the name; certificate valid in time.
	CertTime bool `json:"cert_time,omitempty"`
	// dns: the name to resolve is Host; record type, expected value (an
	// answer must contain it) and maximum response time in ms.
	RType     string `json:"rtype,omitempty"`
	Expect    string `json:"expect,omitempty"`
	MaxMs     int    `json:"max_ms,omitempty"`
	Interval  int    `json:"interval"`             // seconds
	Timeout   int    `json:"timeout"`              // seconds
	Retries   int    `json:"retries,omitempty"`    // tcp: failed checks 30 s apart before down
	DownAfter int    `json:"down_after,omitempty"` // ping: unanswered pings before down
}

type ProbeList struct {
	Version string       `json:"version"` // "" = no checks
	Checks  []ProbeCheck `json:"checks"`
}

type ProbeResult struct {
	ID     string `json:"id"`
	AgoMs  int64  `json:"ago_ms"` // how long before sending the check finished (no clock comparison needed)
	OK     bool   `json:"ok"`     // ping answered, or TCP connected (and greeted when asked)
	RTTUs  int64  `json:"rtt_us,omitempty"`
	Banner string `json:"banner,omitempty"`
	Error  string `json:"error,omitempty"`
	Setup  bool   `json:"setup,omitempty"`  // the agent could not run the check at all (no permission)
	Failed string `json:"failed,omitempty"` // the sub-probe that failed (lookup, connect, greeting, tls, cert, cert_days, http)
	IP     string `json:"ip,omitempty"`     // the address checked (for a name: what it resolved to)
	// cert checks: the certificate the server presented (also when the check failed).
	Cert *CertInfo `json:"cert,omitempty"`
}

// CertInfo: what a TLS server presented: the connection and the chain, the
// server's own certificate first.
type CertInfo struct {
	Addr   string      `json:"addr"`   // the address connected to
	TLS    string      `json:"tls"`    // e.g. "TLS 1.3"
	Cipher string      `json:"cipher"` // e.g. "TLS_AES_128_GCM_SHA256"
	Chain  []CertEntry `json:"chain"`
}

type CertEntry struct {
	Subject   string   `json:"subject"`
	Issuer    string   `json:"issuer"`
	Names     []string `json:"names,omitempty"` // every name and IP address it is valid for
	NotBefore int64    `json:"not_before"`
	NotAfter  int64    `json:"not_after"`
	Key       string   `json:"key"`    // e.g. "RSA 2048", "ECDSA P-256"
	SigAlg    string   `json:"sigalg"` // e.g. "SHA256-RSA"
	Serial    string   `json:"serial"` // hex
	SHA256    string   `json:"sha256"` // fingerprint, hex with colons
	CA        bool     `json:"ca,omitempty"`
}

type ProbeReport struct {
	Version string        `json:"version"` // the list the agent runs
	Results []ProbeResult `json:"results,omitempty"`
}

type ProbeAck struct {
	Version string `json:"version"`
	Checks  int    `json:"checks"`
}

type PollResponse struct {
	Commands  []Command `json:"commands"`
	Heartbeat int       `json:"heartbeat,omitempty"`
}

const (
	CmdAction     = "action"
	CmdCoreUpdate = "core.update"
	CmdUninstall  = "agent.uninstall"

	CmdSetMode = "agent.mode"
)

const CmdSetPins = "agent.pins"

type PinParams struct {
	Pins [2]string `json:"pins"`
}

const CmdPing = "agent.ping"

type PingReply struct {
	TimeMs  int64     `json:"time_ms"`
	Version string    `json:"version"`
	KeyUsed string    `json:"key_used"`
	Keys    [2]string `json:"keys"`
}

type ModeParams struct {
	ReportOnly bool `json:"report_only"`
}

type Command struct {
	ID       string          `json:"id"`
	Type     string          `json:"type"`
	Feature  string          `json:"feature,omitempty"`
	Action   string          `json:"action,omitempty"`
	Params   json.RawMessage `json:"params,omitempty"`
	Artifact *Artifact       `json:"artifact,omitempty"`
	Timeout  int             `json:"timeout,omitempty"`
}

type Artifact struct {
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	Version   string `json:"version"`
	OS        string `json:"os"`
	Arch      string `json:"arch"`
	SHA256    string `json:"sha256"`
	Signature string `json:"signature"`
	URL       string `json:"url"`
}

type OutputBatch struct {
	Items []OutputItem `json:"items"`
}

type OutputItem struct {
	CommandID string `json:"command_id"`
	Data      string `json:"data"`
}

type Result struct {
	CommandID string          `json:"command_id"`
	OK        bool            `json:"ok"`
	Error     string          `json:"error,omitempty"`
	Data      json.RawMessage `json:"data,omitempty"`
}
