// Package model holds the types shared by every other package. It has no dependencies.
package model

import "time"

type Source string

const (
	SourceCompose Source = "compose"
	SourceRuntime Source = "runtime"
)

type Exposure string

const (
	ExposureLoopback Exposure = "loopback" // 127.0.0.0/8 or ::1
	ExposureSpecific Exposure = "specific" // one other address
	ExposureAll      Exposure = "all"      // empty, 0.0.0.0 or ::
)

// Port is a published port, already normalised (short and long syntax, ranges expanded).
type Port struct {
	HostIP        string   `json:"host_ip"`
	HostPort      uint16   `json:"host_port"` // 0 = chosen by Docker
	ContainerPort uint16   `json:"container_port"`
	Proto         string   `json:"proto"`
	Exposure      Exposure `json:"exposure"`
	FromVariable  bool     `json:"-"` // read through a variable: HostPort is its default, or 0
}

type Mount struct {
	Source   string
	Target   string
	ReadOnly bool
}

// EnvVar never carries the value: only what the rules need to know about it.
type EnvVar struct {
	Key       string
	HasValue  bool
	Reference bool // the value is a ${VAR} reference
	Switch    bool // the value is in R6 ignore_values (0/1, true/false...): a setting, not a secret
}

// Service is the single view the rules run on, whether it comes from a compose file or a container.
type Service struct {
	Name           string
	Container      string // the running container's own name; empty for a compose file
	Source         Source
	Image          string
	Build          bool // has a build: section
	Ports          []Port
	Mounts         []Mount
	Env            []EnvVar // empty at runtime: container environments are never read
	Privileged     bool
	NetworkMode    string
	MemoryLimit    int64 // bytes; 0 = no limit
	HasHealthcheck bool
	RestartPolicy  string
	ComposeFile    string
	// From the compose labels, to recreate a service exactly as compose started it.
	ComposeProject string
	ComposeWorkDir string
	ComposeFiles   []string
	Unparsed       []string // port entries kage could not read (variables); shown, never guessed
	ContainerID    string
}

type Finding struct {
	RuleID   string            `json:"rule"`
	Severity string            `json:"severity"`
	Service  string            `json:"service"`
	Source   Source            `json:"source"`
	Port     *Port             `json:"port,omitempty"`
	Vars     map[string]string `json:"-"` // fills {host_port}, {image}, {key}; never secret values
	Autofix  string            `json:"autofix"`
	Allowed  bool              `json:"allowed"`
	// ComposeFile is where the service was defined; empty for a plain docker run.
	ComposeFile string `json:"-"`
	Container   string `json:"-"`
}

// UnsupportedDistro is the warning on a system that is not Debian or Ubuntu. It stays in
// English in JSON; the terminal output translates it.
const UnsupportedDistro = "kage understands UFW on Debian and Ubuntu only"

type FirewallStatus struct {
	// "ufw" | "iptables-nft" | "iptables-legacy" | "nftables" | "none" | "unknown"
	Backend       string `json:"backend"`
	UFWActive     bool   `json:"ufw_active"`
	Bypassed      []Port `json:"bypassed"` // published by Docker past a firewall that looks closed
	Unsupported   string `json:"unsupported,omitempty"`
	IPTables      string `json:"iptables,omitempty"`       // "nf_tables" | "legacy": what the iptables command drives
	DockerBackend string `json:"docker_backend,omitempty"` // Docker's FirewallBackend (Docker >= 28.1 only)
	Rules         string `json:"rules,omitempty"`          // "read" | "needs_root" | "failed"
	// Rules in DOCKER-USER that Docker did not write; only when they were read with iptables.
	// The rules themselves never leave the firewall package.
	DockerUserRules *int `json:"docker_user_rules,omitempty"`
}

// AllowEntry marks one finding as intended. It names the compose file the service comes
// from, so a service with the same name in another project never inherits it.
type AllowEntry struct {
	RuleID  string `toml:"rule"`
	Compose string `toml:"compose"` // absolute path of the compose file
	Service string `toml:"service"`
	Port    uint16 `toml:"port"` // 0 = any port
	Note    string `toml:"note"`
}

type Report struct {
	Host     string
	At       time.Time
	Services []Service
	Findings []Finding
	Score    int
	Grade    string
	Firewall *FirewallStatus // nil for static scans
}
