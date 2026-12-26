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

	Platform *Platform  `json:"platform,omitempty"`
	NIC      *NIC       `json:"nic,omitempty"`
	Addrs    []AddrInfo `json:"addrs,omitempty"`

	Health *Health `json:"health,omitempty"`
}

type Platform struct {
	ID      string `json:"id"`   // "pve" (Proxmox VE) or "pbs" (Proxmox Backup Server)
	Name    string `json:"name"` // e.g. "Proxmox VE"
	Version string `json:"version"`
}

type NIC struct {
	Iface   string `json:"iface"`          // the interface of the default route, e.g. "vmbr0"
	Phys    string `json:"phys,omitempty"` // the physical card below it, e.g. "enp3s0"
	MAC     string `json:"mac"`
	Virtual bool   `json:"virtual,omitempty"` // a virtual card (VM, container)
}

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
	Protocol        int           `json:"protocol"`
	CoreVersion     string        `json:"core_version"`
	Facts           Facts         `json:"facts"`
	Features        []FeatureInfo `json:"features"`
	Running         []string      `json:"running"`
	ReportOnly      bool          `json:"report_only"`
	ReportLocked    bool          `json:"report_locked,omitempty"`
	ConsoleDisabled bool          `json:"console_disabled,omitempty"`
	RebootDisabled  bool          `json:"reboot_disabled,omitempty"`
	Pins            [2]string     `json:"pins"`
	Probe           *ProbeReport  `json:"probe,omitempty"`
	Metrics         *Metrics      `json:"metrics,omitempty"`
	Guests          *GuestReport  `json:"guests,omitempty"`
	Health          *HealthPoll   `json:"health,omitempty"`
	LLDP            *LLDPReport   `json:"lldp_heard,omitempty"`
}

type LLDPReport struct {
	On        bool       `json:"on"`              // as the master last said; off: it does not listen
	Guest     bool       `json:"guest,omitempty"` // a guest or container: it does not listen
	Cards     []LLDPCard `json:"cards,omitempty"`
	Neighbors []Neighbor `json:"neighbors,omitempty"`
}

const (
	CardListens = "listens"
	CardNoLink  = "nolink" // no cable, or nothing at the other end
	CardOff     = "off"
	CardError   = "error"
)

type LLDPCard struct {
	Name  string `json:"name"`
	State string `json:"state"`
	Error string `json:"error,omitempty"`
	SecS  int64  `json:"sec,omitempty"`   // how long it has been listening
	Count int64  `json:"count,omitempty"` // messages received
}

// Neighbor is a device that announces itself with LLDP on a network card.
type Neighbor struct {
	Iface    string   `json:"iface"`
	Chassis  string   `json:"chassis"` // its ID, mostly a MAC address
	Name     string   `json:"name,omitempty"`
	Port     string   `json:"port"`
	PortDesc string   `json:"port_desc,omitempty"`
	IPs      []string `json:"ips,omitempty"`
	Other    bool     `json:"other,omitempty"` // it says it is no switch, router or access point
	Types    []string `json:"types,omitempty"` // what it says it is
	Desc     string   `json:"desc,omitempty"`
	VLAN     int      `json:"vlan,omitempty"`
	Maker    string   `json:"maker,omitempty"`
	Model    string   `json:"model,omitempty"`
	Serial   string   `json:"serial,omitempty"`
	Firmware string   `json:"firmware,omitempty"`
	AgoS     int64    `json:"ago_s,omitempty"` // last received
	Gone     bool     `json:"gone,omitempty"`  // it went quiet or said goodbye
}

// Disks, pools and backups are read only when the master asks for them.
const (
	HealthDisks   = "disks"
	HealthPools   = "pools"
	HealthBackups = "backups"
)

type HealthPoll struct {
	Disks   int              `json:"disks"` // physical disks on this device
	Smart   bool             `json:"smart"` // smartctl is installed
	Pools   int              `json:"pools"` // ZFS pools and software RAID arrays
	Asked   map[string]int64 `json:"asked,omitempty"`
	Reports []HealthReport   `json:"reports,omitempty"`
}

type HealthReport struct {
	Kind    string        `json:"kind"`
	AgoMs   int64         `json:"ago_ms"`
	Error   string        `json:"error,omitempty"`
	Disks   []DiskHealth  `json:"disks,omitempty"`
	Pools   []PoolHealth  `json:"pools,omitempty"`
	Backups []GuestBackup `json:"backups,omitempty"`
	Stores  []BackupStore `json:"stores,omitempty"`
}

type DiskHealth struct {
	Name     string `json:"name"`
	Model    string `json:"model,omitempty"`
	Serial   string `json:"serial,omitempty"`
	Size     uint64 `json:"size,omitempty"`
	Asleep   bool   `json:"asleep,omitempty"` // not read, to let it sleep
	Error    string `json:"error,omitempty"`
	Passed   *bool  `json:"passed,omitempty"`   // the disk's own verdict; nil: it gives none
	Critical int    `json:"critical,omitempty"` // NVMe: the critical warning bits
	Pending  int64  `json:"pending,omitempty"`  // unreadable sectors
	Lost     int64  `json:"lost,omitempty"`     // uncorrectable sectors
	Replaced int64  `json:"replaced,omitempty"`
	Worn     *int   `json:"worn,omitempty"` // percent of its life used
	Temp     int    `json:"temp,omitempty"`
	Hours    int64  `json:"hours,omitempty"`
}

type PoolHealth struct {
	Name     string   `json:"name"`
	Kind     string   `json:"kind"` // "zfs" or "raid"
	State    string   `json:"state"`
	Problems []string `json:"problems,omitempty"`
	Note     string   `json:"note,omitempty"` // the last scrub, or a rebuild that runs
}

type GuestBackup struct {
	ID    int    `json:"id"`
	At    int64  `json:"at"`
	Store string `json:"store"`
}

type BackupStore struct {
	Name  string `json:"name"`
	Error string `json:"error,omitempty"`
}

const CmdGuests = "pve.guests"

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

const UnitLogLines = 75

const (
	CmdConsole     = "console.run"
	CmdConsoleStop = "console.stop"
)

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

type Metrics struct {
	Disks   []DiskInfo     `json:"disks"`             // the filesystems now (local ones; no tmpfs, overlay, squashfs)
	Samples []MetricSample `json:"samples,omitempty"` // oldest first
}

type DiskInfo struct {
	Mount string `json:"mount"`
	Dev   string `json:"dev"` // the device, or the ZFS dataset
	FS    string `json:"fs"`
	Size  uint64 `json:"size"` // bytes
}

type MetricSample struct {
	AgoMs    int64     `json:"ago_ms"` // how long before sending it was read
	Load1    float64   `json:"load1"`
	Load5    float64   `json:"load5"`
	Load15   float64   `json:"load15"`
	CPUs     int       `json:"cpus"`
	CPUPct   *float64  `json:"cpu_pct,omitempty"` // containers only, where the load is that of the whole host: own CPU use since the last reading, 100 = all cores busy
	MemTotal uint64    `json:"mem_total"`         // bytes
	MemAvail uint64    `json:"mem_avail"`         // bytes the system can still give out without swapping
	Disks    []DiskUse `json:"disks,omitempty"`
}

type DiskUse struct {
	Mount string `json:"mount"`
	Size  uint64 `json:"size"`  // bytes
	Free  uint64 `json:"free"`  // bytes free, including those reserved for root
	Avail uint64 `json:"avail"` // bytes free for normal users
}

const (
	CmdProbeList  = "probe.list"  // params ProbeList; result data ProbeAck
	CmdProbeClear = "probe.clear" // drop the list and all pending results; result data ProbeAck
)

type ProbeCheck struct {
	ID        string `json:"id"`   // the master's id of the check
	Kind      string `json:"kind"` // "ping", "tcp", "https", "dns", "cert" or "nut"
	Address   string `json:"address"`
	Port      int    `json:"port,omitempty"`
	Greeting  bool   `json:"greeting,omitempty"`
	Reverse   bool   `json:"reverse,omitempty"` // tcp: reachable counts as down
	Host      string `json:"host,omitempty"`
	Path      string `json:"path,omitempty"`
	Codes     string `json:"codes,omitempty"`
	CertValid bool   `json:"cert_valid,omitempty"`
	CertDays  int    `json:"cert_days,omitempty"`
	CertTime  bool   `json:"cert_time,omitempty"`
	RType     string `json:"rtype,omitempty"`
	Expect    string `json:"expect,omitempty"`
	MaxMs     int    `json:"max_ms,omitempty"`
	UPS       string `json:"ups,omitempty"`        // nut: the name of the UPS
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
	ID     string    `json:"id"`
	AgoMs  int64     `json:"ago_ms"` // how long before sending the check finished (no clock comparison needed)
	OK     bool      `json:"ok"`     // ping answered, or TCP connected (and greeted when asked)
	RTTUs  int64     `json:"rtt_us,omitempty"`
	Banner string    `json:"banner,omitempty"`
	Error  string    `json:"error,omitempty"`
	Setup  bool      `json:"setup,omitempty"`  // the agent could not run the check at all (no permission)
	Failed string    `json:"failed,omitempty"` // the sub-probe that failed (lookup, connect, greeting, tls, cert, cert_days, http)
	IP     string    `json:"ip,omitempty"`     // the address checked (for a name: what it resolved to)
	Cert   *CertInfo `json:"cert,omitempty"`
	UPS    *UPSInfo  `json:"ups,omitempty"`
}

// UPSInfo is what a NUT server reports about a UPS; nil values are not reported.
type UPSInfo struct {
	Status  string   `json:"status"`            // the flags, e.g. "OL CHRG"
	Charge  *float64 `json:"charge,omitempty"`  // percent
	Runtime *float64 `json:"runtime,omitempty"` // seconds
	Load    *float64 `json:"load,omitempty"`    // percent
}

// CmdUPSList asks this agent which UPSes the NUT server on a device it
// checks has; result data UPSList.
const CmdUPSList = "nut.list"

type UPSListParams struct {
	Address string `json:"address"`
	Port    int    `json:"port"`
}

type UPSList struct {
	List []UPSItem `json:"list"`
}

type UPSItem struct {
	Name  string   `json:"name"`
	Desc  string   `json:"desc,omitempty"`
	Info  *UPSInfo `json:"info,omitempty"`
	Error string   `json:"error,omitempty"`
}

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

// Detailed scan of an agentless device checked by this agent: which of the
// given TCP ports accept a connection. The master sends the port list each
// time, so the agent keeps none.
const CmdPortScan = "net.ports"

type PortScanParams struct {
	Targets   []PortTarget `json:"targets"`
	Ports     []int        `json:"ports"`
	TimeoutMs int          `json:"timeout_ms"` // per connection
	AtOnce    int          `json:"at_once"`    // connections at the same time
}

type PortTarget struct {
	ID      string `json:"id"` // the master's device id
	Address string `json:"address"`
}

type PortScanResult struct {
	Hosts []PortHost `json:"hosts"`
}

type PortHost struct {
	ID    string `json:"id"`
	IP    string `json:"ip,omitempty"` // the address scanned (for a name: what it resolved to)
	Open  []int  `json:"open"`
	Error string `json:"error,omitempty"`
}

type ProbeAck struct {
	Version string `json:"version"`
	Checks  int    `json:"checks"`
}

type PollResponse struct {
	Commands  []Command        `json:"commands"`
	Heartbeat int              `json:"heartbeat,omitempty"`
	Health    map[string]int64 `json:"health,omitempty"` // what to read; a new number means now
	LLDP      bool             `json:"lldp,omitempty"`   // listen for LLDP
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

// CmdNetPing: one ICMP ping to an address or host name, from a chosen own
// address (Network → Reachabilitizer); params NetPingParams, result data NetPingResult.
const CmdNetPing = "net.ping"

type NetPingParams struct {
	Target    string `json:"target"`           // an IP address or a host name (resolved here)
	Source    string `json:"source,omitempty"` // one of the device's own addresses; "" lets the system choose
	TimeoutMs int    `json:"timeout_ms"`
}

type NetPingResult struct {
	Addr  string  `json:"addr"` // the address pinged
	Reply bool    `json:"reply"`
	Ms    float64 `json:"ms,omitempty"`
	Error string  `json:"error,omitempty"` // why there was no reply, when known
}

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
