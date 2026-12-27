package agentwire

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/sugarisbad/OpenDevOps/v3/internal/analysis"
	"regexp"
	"strings"
)

type Snapshot struct{ kind, hash, report string }

func (s *Snapshot) Fingerprint() string { return s.hash }

var labels = map[string]string{"deployment": "desired updated ready available", "helm": "releases deployed failed other", "compose": "containers running unhealthy other", "ci": "jobs failed cancelled pending", "ansible": "tasks failed unreachable changed", "terraform": "create update delete replace forget", "opentofu": "create update delete replace forget", "systemd": "units active failed other"}
var fingerprint = regexp.MustCompile("^[a-f0-9]{64}$")

func ValidInput(kind, hash string) bool { return labels[kind] != "" && fingerprint.MatchString(hash) }

var number = regexp.MustCompile("^(0|[1-9][0-9]{0,8})$")

func ValidSummary(kind, result string) bool {
	keys := strings.Fields(labels[kind])
	parts := strings.Split(result, " ")
	if len(keys) != len(parts) {
		return false
	}
	for i, k := range keys {
		v, ok := strings.CutPrefix(parts[i], k+"=")
		if !ok || !number.MatchString(v) {
			return false
		}
	}
	return true
}
func ParseSnapshot(kind string, b []byte) (*Snapshot, error) {
	if len(b) == 0 || len(b) > 1<<20 || labels[kind] == "" || !analysis.UniqueJSON(b) {
		return nil, ErrRefused
	}
	var counts []int
	switch kind {
	case "terraform", "opentofu":
		parse := analysis.Terraform
		if kind == "opentofu" {
			parse = analysis.OpenTofu
		}
		s, e := parse(string(b))
		if e != nil {
			return nil, ErrRefused
		}
		counts = []int{s.Create, s.Update, s.Delete, s.Replace, s.Forget}
	case "ci":
		s, e := analysis.CI(string(b))
		if e != nil || s.Total == 0 {
			return nil, ErrRefused
		}
		counts = []int{s.Total, s.Failed, s.Cancelled, s.Pending}
	case "ansible":
		s, e := analysis.Ansible(string(b))
		if e != nil || s.Tasks == 0 {
			return nil, ErrRefused
		}
		counts = []int{s.Tasks, s.Failed, s.Unreachable, s.Changed}
	case "deployment":
		var d struct {
			APIVersion, Kind string
			Metadata         struct {
				Name, Namespace, UID, ResourceVersion string
				Generation                            int64
			}
			Spec   struct{ Replicas *int }
			Status struct {
				ObservedGeneration                                int64
				UpdatedReplicas, ReadyReplicas, AvailableReplicas int
			}
		}
		if json.Unmarshal(b, &d) != nil || d.APIVersion != "apps/v1" || d.Kind != "Deployment" || d.Metadata.Name == "" || d.Metadata.Namespace == "" || d.Metadata.UID == "" || d.Metadata.ResourceVersion == "" || d.Metadata.Generation < 1 || d.Status.ObservedGeneration != d.Metadata.Generation || d.Spec.Replicas == nil {
			return nil, ErrRefused
		}
		counts = []int{*d.Spec.Replicas, d.Status.UpdatedReplicas, d.Status.ReadyReplicas, d.Status.AvailableReplicas}
	case "helm", "compose", "systemd":
		var rows []struct{ Name, Namespace, Status, Service, Project, State, Health, Unit, Active string }
		if json.Unmarshal(b, &rows) != nil || len(rows) == 0 {
			return nil, ErrRefused
		}
		counts = []int{len(rows), 0, 0, 0}
		for _, r := range rows {
			i := 3
			switch kind {
			case "helm":
				if r.Name == "" || r.Namespace == "" || r.Status == "" {
					return nil, ErrRefused
				}
				if r.Status == "deployed" {
					i = 1
				} else if r.Status == "failed" {
					i = 2
				}
			case "compose":
				if r.Project == "" || r.Service == "" || r.State == "" {
					return nil, ErrRefused
				}
				if r.Health == "unhealthy" {
					i = 2
				} else if r.State == "running" {
					i = 1
				}
			case "systemd":
				if r.Unit == "" || r.Active == "" {
					return nil, ErrRefused
				}
				if r.Active == "active" {
					i = 1
				} else if r.Active == "failed" {
					i = 2
				}
			}
			counts[i]++
		}
	}
	var parts []string
	for i, k := range strings.Fields(labels[kind]) {
		parts = append(parts, fmt.Sprintf("%s=%d", k, counts[i]))
	}
	report := strings.Join(parts, " ")
	if !ValidSummary(kind, report) {
		return nil, ErrRefused
	}
	h := sha256.Sum256(b)
	return &Snapshot{kind, hex.EncodeToString(h[:]), report}, nil
}

func (s *Snapshot) Summary() string { return s.report }
