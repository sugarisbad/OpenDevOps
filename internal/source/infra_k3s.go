package source

import (
	_ "embed"
	"strconv"
	"strings"
)

//go:embed infra_k3s.yml
var infraK3sTemplate string

// Only the release and fleet size enter the playbook. Addresses are validated
// together on the controller, after Terraform has allocated the VMs.
func infraK3s(s InfraSpec) string {
	if !k3sVersion.MatchString(s.Version) || s.Workers < 1 || s.Workers > 12 {
		return ""
	}
	return strings.NewReplacer(
		"@VERSION@", s.Version,
		"@RELEASE@", strings.ReplaceAll(s.Version, "+", "%2B"),
		"@NODES@", strconv.Itoa(s.Workers+1),
	).Replace(infraK3sTemplate)
}
