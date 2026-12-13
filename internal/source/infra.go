package source

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"path/filepath"
	"regexp"
	"strings"
)

// InfraSpec selects one deterministic project. Cloud credentials and SSH
// material are resolved by the operator's tools, never supplied to this CLI.
type InfraSpec struct {
	Output             string `json:"-"`
	Cloud              string `json:"cloud"`
	Mode               string `json:"mode"`
	Account            string `json:"account"`
	Region             string `json:"region"`
	Name               string `json:"name"`
	Workers            int    `json:"workers"`
	AdminCIDR          string `json:"admin_cidr"`
	Version            string `json:"version"`
	NodeHourlyCents    int    `json:"node_hourly_cents"`
	ControlHourlyCents int    `json:"control_hourly_cents"`
	AvailabilityZone   string `json:"availability_zone,omitempty"`
	VolumeType         string `json:"volume_type,omitempty"`
	NodeFlavor         string `json:"node_flavor,omitempty"`
	MasterFlavor       string `json:"master_flavor,omitempty"`
	UbuntuImage        string `json:"ubuntu_image,omitempty"`
}

var (
	infraAWSAccount = regexp.MustCompile(`^[0-9]{12}$`)
	// The Ubuntu owner in the K3s template is specific to the commercial partition.
	infraAWSCommercial    = regexp.MustCompile(`^(af|ap|ca|eu|il|me|mx|sa|us)-[a-z]+-[1-9][0-9]?$`)
	infraProject          = regexp.MustCompile(`^[a-z][a-z0-9-]{4,28}[a-z0-9]$`)
	infraOpenStackProject = regexp.MustCompile(`^[0-9a-f]{32}$`)
	infraAzureLocation    = regexp.MustCompile(`^[a-z][a-z0-9]{2,29}$`)
	infraRegion           = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9-]{1,30}$`)
)

// Regional inputs are optional as a group. Keep secrets and SSH material
// outside the project: they are supplied directly to the provider tools.
func (s InfraSpec) regionalInputs() (map[string]string, error) {
	if s.AvailabilityZone == "" && s.VolumeType == "" && s.NodeFlavor == "" && s.MasterFlavor == "" && s.UbuntuImage == "" {
		return nil, nil
	}
	if s.Cloud != "selectel" && s.Cloud != "vk" {
		return nil, errors.New("regional catalog inputs apply only to Selectel and VK Cloud")
	}
	values := map[string]string{"availability_zone": s.AvailabilityZone}
	switch {
	case s.Cloud == "selectel" && s.Mode == "managed":
		values["volume_type"] = s.VolumeType
	case s.Cloud == "selectel":
		values["flavor_id"] = s.NodeFlavor
		values["ubuntu_image_id"] = s.UbuntuImage
	case s.Mode == "managed":
		values["node_flavor_id"] = s.NodeFlavor
		values["master_flavor_id"] = s.MasterFlavor
	default:
		values["node_flavor_id"] = s.NodeFlavor
		values["ubuntu_image_id"] = s.UbuntuImage
	}
	count := 0
	for _, v := range []string{s.AvailabilityZone, s.VolumeType, s.NodeFlavor, s.MasterFlavor, s.UbuntuImage} {
		if v != "" {
			count++
		}
	}
	for key, value := range values {
		if !openStackRegion.MatchString(value) || inventoryCredential.MatchString(value) {
			return nil, fmt.Errorf("provide a valid regional %s or omit all regional inputs", key)
		}
		if s.Cloud == "vk" && key != "availability_zone" && !azureSub.MatchString(value) {
			return nil, fmt.Errorf("VK Cloud requires a UUID for %s", key)
		}
	}
	if count != len(values) {
		return nil, errors.New("unexpected catalog input for the selected cloud and mode")
	}
	return values, nil
}

func (s InfraSpec) Validate() error {
	if !validScaleText(s.Output) || !filepath.IsAbs(s.Output) || filepath.Clean(s.Output) != s.Output ||
		filepath.Dir(s.Output) == s.Output || strings.HasPrefix(filepath.ToSlash(s.Output), "//") || !filepath.IsLocal(filepath.Base(s.Output)) {
		return errors.New("choose a new absolute local project directory")
	}
	if !clusterName.MatchString(s.Name) || len(s.Name) < 3 || inventoryCredential.MatchString(s.Name) ||
		s.Workers < 1 || s.Workers > 12 {
		return errors.New("choose a 3–24 character lowercase cluster name starting with a letter and 1–12 workers")
	}
	admin, err := netip.ParsePrefix(s.AdminCIDR)
	if err != nil || admin.Bits() != 32 || !bootstrapPublicIP(admin.Addr().String()) ||
		netip.MustParsePrefix("100.64.0.0/10").Contains(admin.Addr()) {
		return errors.New("expected a single public IPv4 admin address with /32")
	}
	if s.Mode == "managed" {
		if !managedVersion.MatchString(s.Version) {
			return errors.New("provide a managed Kubernetes minor version like 1.34")
		}
	} else if s.Mode != "k3s" || !k3sVersion.MatchString(s.Version) || s.ControlHourlyCents != 0 {
		return errors.New("choose managed or k3s; for k3s pin a release like v1.34.3+k3s1 and omit the managed control plane fee")
	}
	if s.NodeHourlyCents < 1 || s.NodeHourlyCents > 1000000 || s.ControlHourlyCents < 0 || s.ControlHourlyCents > 1000000 {
		return errors.New("provide a positive node rate and a nonnegative control plane rate up to 1000000 cents/hour")
	}
	var valid bool
	switch s.Cloud {
	case "aws":
		valid = infraAWSAccount.MatchString(s.Account) && awsRegion.MatchString(s.Region)
		if valid && s.Mode == "k3s" && !infraAWSCommercial.MatchString(s.Region) {
			return errors.New("AWS K3s requires a commercial AWS region for the Canonical Ubuntu image")
		}
	case "gcp":
		valid = infraProject.MatchString(s.Account) && gcpZone.MatchString(s.Region)
	case "azure":
		valid = azureSub.MatchString(s.Account) && infraAzureLocation.MatchString(s.Region)
	case "selectel", "vk":
		valid = infraOpenStackProject.MatchString(s.Account) && infraRegion.MatchString(s.Region)
		if s.Cloud == "vk" && s.Mode == "managed" && strings.Contains(s.Name, "--") {
			return errors.New("VK Cloud managed cluster names cannot contain consecutive hyphens")
		}
	}
	if !valid || inventoryCredential.MatchString(s.Account) || inventoryCredential.MatchString(s.Region) {
		return errors.New("provide the AWS account number and region, GCP project and zone, Azure subscription UUID and location, or Selectel/VK 32-hex project ID and region")
	}
	_, err = s.regionalInputs()
	return err
}

func (s InfraSpec) Estimate() string {
	if s.Validate() != nil {
		return ""
	}
	nodes := s.Workers
	if s.Mode == "k3s" {
		nodes++
	}
	monthly := (int64(nodes)*int64(s.NodeHourlyCents) + int64(s.ControlHourlyCents)) * 730
	return fmt.Sprintf("USD %d.%02d/month: %d nodes at %d cents/hour + %d cents/hour control plane, 730 hours. Operator rates exclude disks, IPs, egress, load balancers and taxes.", monthly/100, monthly%100, nodes, s.NodeHourlyCents, s.ControlHourlyCents)
}

// Files is a pure local render. Credentials are supplied directly to the
// provider at plan time. No user-controlled text is an executable or flag.
func (s InfraSpec) Files() (map[string]string, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	var main string
	switch s.Cloud {
	case "aws":
		main = infraAWS(s)
	case "gcp":
		main = infraGCP(s)
	case "azure":
		main = infraAzure(s)
	case "selectel":
		main = infraSelectel(s)
	case "vk":
		main = infraVK(s)
	}
	files := map[string]string{"main.tf": main, ".gitignore": infraIgnore}
	if values, err := s.regionalInputs(); err != nil {
		return nil, err
	} else if values != nil {
		data, err := json.MarshalIndent(values, "", "  ")
		if err != nil {
			return nil, err
		}
		files["terraform.tfvars.json"] = string(data) + "\n"
	}
	if s.Mode == "k3s" {
		files["bootstrap.yml"] = infraK3s(s)
	}
	for _, text := range files {
		if text == "" || len(text) > 128<<10 || strings.Contains(text, "%!") {
			return nil, errors.New("unable to render infrastructure project")
		}
	}
	return files, nil
}

const infraIgnore = `# Keep plans, state and access material private. Commit the provider lock file.
.terraform/
*.tfstate*
*.tfplan
*.tfvars
*.tfvars.json
*.plan
*.pem
*.key
*.pub
.env*
nodes.json
*kubeconfig*
*.retry
crash*.log
`
