package source

// ClusterSpec contains explicit local answers. No secrets or model output.
type ClusterSpec struct {
	Profile    string `json:"profile"`
	Folder     string `json:"folder"`
	Name       string `json:"name"`
	Mode       string `json:"mode"` // managed or k3s
	Zone       string `json:"zone"`
	Workers    int    `json:"workers"`
	HA         bool   `json:"ha"`
	AdminCIDR  string `json:"admin_cidr"`
	Version    string `json:"version"`
	PublicKey  string `json:"public_key,omitempty"` // path to SSH public key (k3s only)
	Identity   string `json:"identity,omitempty"`   // private key path
	KnownHosts string `json:"known_hosts,omitempty"`
}

// ClusterStep names one bounded operation. Keys are stable within a stack.
type ClusterStep struct {
	Key  string `json:"key"`
	Kind string `json:"kind"`
	Zone string `json:"zone,omitempty"`
}

type ClusterResource struct {
	ID        string `json:"id"`
	PrivateIP string `json:"private_ip,omitempty"`
	PublicIP  string `json:"public_ip,omitempty"`
}

type ClusterResources map[string]ClusterResource
