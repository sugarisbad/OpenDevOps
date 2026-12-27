package taskapi

import (
	"encoding/json"
	"regexp"
	"time"

	"github.com/sugarisbad/OpenDevOps/v3/internal/analysis"
)

const probePath = "/spec/template/spec/containers/0/readinessProbe/httpGet/port"

var uidLab = regexp.MustCompile("^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$")
var rvLab = regexp.MustCompile("^[1-9][0-9]{0,19}$")
var incidentLab = regexp.MustCompile("^[a-f0-9]{32}$")

type LabChange struct {
	Adapter      string `json:"adapter,omitempty"`
	Release      string `json:"revision,omitempty"`
	Source       string `json:"source,omitempty"`
	Render       string `json:"render,omitempty"`
	Operation    string `json:"operation"`
	NamespaceUID string `json:"namespace_uid"`
	UID          string `json:"uid"`
	Revision     string `json:"resource_version"`
	Snapshot     string `json:"snapshot"`
	Incident     string `json:"incident"`
	Target       string `json:"target"`
	Path         string `json:"path"`
	Before       int    `json:"before"`
	After        int    `json:"after"`
}

func labChange(a []string) *LabChange {
	if (len(a) != 6 && len(a) != 10) || !uidLab.MatchString(a[1]) || !uidLab.MatchString(a[2]) || !rvLab.MatchString(a[3]) || !tokenPattern.MatchString(a[4]) || !incidentLab.MatchString(a[5]) {
		return nil
	}
	v := &LabChange{"", "", "", "", a[0], a[1], a[2], a[3], a[4], a[5], "od-probe/deployment/api", probePath, 8081, 8080}
	if len(a) == 10 {
		if !rvLab.MatchString(a[7]) || !tokenPattern.MatchString(a[8]) || !tokenPattern.MatchString(a[9]) {
			return nil
		}
		v.Adapter, v.Release, v.Source, v.Render = a[6], a[7], a[8], a[9]
		switch v.Adapter {
		case "ssh":
			if a[0] != "inspect" || a[3] != "1" || a[7] != "1" {
				return nil
			}
			v.Target, v.Path, v.Before, v.After = "ssh/loopback", "service,disk,pressure", 0, 0
			return v
		case "helm":
			v.Target = "od-helm/release/api"
		case "compose":
			v.Target = "odcompose/service/api"
			v.Path = "/services/api/healthcheck/test/3"
		case "terraform", "tofu", "ansible":
			if a[3] != a[7] {
				return nil
			}
			v.Target, v.Path = v.Adapter+"/local/terraform_data.probe", "/input"
			if v.Adapter == "ansible" {
				v.Target, v.Path = "ansible/localhost/probe.port", "/content"
			}
		default:
			return nil
		}
	}
	switch a[0] {
	case "repair":
	case "rollback":
		v.Before, v.After = v.After, v.Before
	default:
		return nil
	}
	return v
}

// DispatchPlan validates an exact lab tuple without executing it.
func DispatchPlan(raw []byte) *LabChange {
	var args []string
	if len(raw) > 1024 || json.Unmarshal(raw, &args) != nil {
		return nil
	}
	return labChange(args)
}

// LabAdapter projects a fixed CI evidence tuple, without executing any tool.
func LabAdapter(raw []byte) *LabChange {
	var a []string
	if len(raw) > 1024 || json.Unmarshal(raw, &a) != nil || len(a) != 10 {
		return nil
	}
	return labChange(a)
}

// LabPlan only projects an exported Deployment. No kubeconfig, network or mutation.
func LabPlan(raw []byte, operation, incident string) *LabChange {
	if len(raw) > 256<<10 || !analysis.UniqueJSON(raw) {
		return nil
	}
	d := parseObject(raw)
	m := obj(d["metadata"])
	spec := obj(d["spec"])
	tpl := obj(spec["template"])
	containers := items(obj(tpl["spec"])["containers"])
	if d["kind"] != "Deployment" || d["apiVersion"] != "apps/v1" || m["namespace"] != "od-probe" || m["name"] != "api" || m["deletionTimestamp"] != nil || num(spec["replicas"]) != 1 || len(containers) != 1 {
		return nil
	}
	c := obj(containers[0])
	probe := obj(obj(c["readinessProbe"])["httpGet"])
	if c["name"] != "app" || probe["path"] != "/healthz" || probe["scheme"] != "HTTP" || probe["host"] != nil || probe["httpHeaders"] != nil {
		return nil
	}
	status := obj(d["status"])
	if num(m["generation"]) < 1 || num(status["observedGeneration"]) != num(m["generation"]) || num(status["updatedReplicas"]) != 1 {
		return nil
	}
	v := labChange([]string{operation, field(obj(m["labels"]), "lab-namespace"), field(m, "uid"), field(m, "resourceVersion"), digest(string(raw)), incident})
	if status["readyReplicas"] == nil {
		status["readyReplicas"] = json.Number("0")
	}
	if v == nil || num(probe["port"]) != v.Before || num(status["readyReplicas"]) != map[string]int{"repair": 0, "rollback": 1}[operation] {
		return nil
	}
	return v
}

func (s *Server) lab(a *account, op string, args []string, now time.Time, argsAuth string) (int, []byte) {
	p := a.p
	if s.passwords != nil && !s.passwords.Lab {
		return 403, nil
	}
	if p.revoked || !p.review || p.j == nil || p.name != "demo" || p.names["operator"] == "" || p.names["approver"] == "" || p.names["runner"] == "" {
		return 403, nil
	}
	encode := func(value any) (int, []byte) { b, _ := json.Marshal(value); return 200, b }
	if op == "lab-propose" {
		if a.role != "operator" || len(p.tasks) >= 64 {
			return 403, nil
		}
		v := labChange(args)
		if v == nil || v.Adapter == "ssh" && s.passwords == nil {
			return 400, nil
		}
		var last *Task
		for i := range p.tasks {
			t := &p.tasks[i]
			if t.Lab != nil && t.Lab.NamespaceUID == v.NamespaceUID {
				if t.active() {
					return 409, nil
				}
				if t.LabAfter != "" {
					last = t
				}
			}
		}
		if v.Operation == "rollback" && (last == nil || last.Lab.Operation != "repair" || last.LabAfter != v.Snapshot || last.Lab.Adapter != v.Adapter || last.Lab.UID != v.UID || last.Lab.Incident != v.Incident) {
			return 409, nil
		}
		id := randomID()
		b, _ := json.Marshal([]any{p.name, id, a.principal, v})
		t := Task{ID: id, Actor: a.principal, Action: "lab-probe", Lab: v, Input: digest(string(b)), State: "pending", Deadline: now.Add(time.Minute).UTC()}
		if s.passwords != nil {
			t.authorizers[0] = argsAuth
			t.Reference = "lab-runner"
			t.Input = digest(string(b) + "/local/demo/test/" + t.Reference)
		}
		p.tasks = append(p.tasks, t)
		p.record(now, id, a.role, t.State)
		return encode(t)
	}
	if a.role != "runner" || len(args) < 2 {
		return 403, nil
	}
	t := p.find(args[0])
	if t == nil || t.Lab == nil {
		return 409, nil
	}
	if op == "lab-take" {
		if !s.authorizeLease(t) || s.passwords != nil && (a.principal != t.Reference || s.now().Add(12*time.Second).After(t.Deadline)) || len(args) != 3 || t.State != "queued" || args[1] != t.Input || args[2] != t.Lab.Snapshot || t.Deadline.Sub(now) < 10*time.Second {
			return 409, nil
		}
		t.State = "leased"
		t.lease = randomID()
		p.record(now, t.ID, a.role, "consumed")
		return encode(map[string]any{"lease": t.lease, "deadline": t.Deadline, "change": t.Lab})
	}
	if len(args) != 4 || t.State != "leased" || t.lease != args[1] {
		return 409, nil
	}
	switch args[2] {
	case "inspected":
		if t.Lab.Adapter != "ssh" || !tokenPattern.MatchString(args[3]) {
			return 400, nil
		}
	case "verified", "reverted":
		if t.Lab.Adapter == "ssh" {
			return 400, nil
		}
		if !tokenPattern.MatchString(args[3]) || (args[2] == "verified") != (t.Lab.Operation == "repair") {
			return 400, nil
		}
	case "uncertain":
		if args[3] != "" {
			return 400, nil
		}
	default:
		return 400, nil
	}
	t.State = args[2]
	t.LabAfter = args[3]
	t.lease = ""
	p.record(now, t.ID, a.role, t.State)
	return encode(t)
}
