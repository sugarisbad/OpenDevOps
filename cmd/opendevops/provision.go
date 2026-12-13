package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/change"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

const provisionUsage = `Usage: opendevops provision [--run] [--destroy] [--saved] [--json]
  --mode managed|k3s --profile NAME --folder ID --name NAME --zone ru-central1-a
  --workers 2 [--ha] --admin-cidr IPv4/32 --version VERSION
  [--public-key PATH --identity PATH --known-hosts PATH]

Offline preview by default. --saved can supply the Yandex Cloud profile and folder together.
Use --run and type yes for preflight reads, then approve PLAN_ID to authorize writes.
Repeat the same parameters to resume. Add --destroy to review removal of the recorded stack.`

type provisionOptions struct {
	spec                       source.ClusterSpec
	run, destroy, json, dialog bool
}

func runProvision(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer) int {
	var o provisionOptions
	fs := flag.NewFlagSet("provision", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprintln(stderr, provisionUsage); fs.PrintDefaults() }
	fs.BoolVar(&o.run, "run", false, "prompt before preflight reads and again before changes")
	fs.BoolVar(&o.destroy, "destroy", false, "remove the recorded stack instead of creating or resuming it")
	fs.BoolVar(&o.json, "json", false, "write a JSON report to stdout")
	saved := savedFlag(fs, false)
	s := &o.spec
	fs.StringVar(&s.Mode, "mode", "", "managed or k3s")
	fs.StringVar(&s.Profile, "profile", "", "Yandex Cloud CLI profile")
	fs.StringVar(&s.Folder, "folder", "", "Yandex Cloud folder ID")
	fs.StringVar(&s.Name, "name", "", "cluster name (up to 24 lowercase letters, digits and hyphens)")
	fs.StringVar(&s.Zone, "zone", "", "ru-central1-a, ru-central1-b or ru-central1-d")
	workers := fs.String("workers", "", "worker count (1–12, at least 3 with --ha)")
	fs.BoolVar(&s.HA, "ha", false, "use three availability zones")
	fs.StringVar(&s.AdminCIDR, "admin-cidr", "", "administrator's IPv4 address with /32 prefix")
	fs.StringVar(&s.Version, "version", "", "Kubernetes major.minor or exact k3s version such as v1.34.3+k3s1")
	fs.StringVar(&s.PublicKey, "public-key", "", "k3s: absolute SSH public key file path")
	fs.StringVar(&s.Identity, "identity", "", "k3s: absolute SSH identity file path")
	fs.StringVar(&s.KnownHosts, "known-hosts", "", "k3s: absolute trusted known_hosts file path")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	fail := func(err error) int { fmt.Fprintln(stderr, "opendevops:", printable(err.Error())); return 2 }
	if fs.NArg() != 0 {
		return fail(errors.New("unexpected positional argument; see provision --help"))
	}
	var err error
	if s.Workers, err = strconv.Atoi(*workers); err != nil {
		return fail(errors.New("supply --workers with a decimal worker count"))
	}
	var explicit bool
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "profile" || f.Name == "folder" {
			explicit = true
		}
	})
	if *saved && !explicit {
		cfg, err := settings()
		if err != nil {
			return fail(err)
		}
		s.Profile, s.Folder = cfg.Connections.Yandex.Account, cfg.Connections.Yandex.Location
	}
	// Both confirmations must consume exactly one line from the same reader.
	c := chat{reader: bufio.NewReader(in), out: out, prompts: stderr}
	if err := o.execute(ctx, &c, change.Provision); err != nil {
		return fail(err)
	}
	return 0
}

type provisionReport struct {
	Command     string               `json:"command"`
	Cloud       string               `json:"cloud"`
	Destroy     bool                 `json:"destroy"`
	Spec        source.ClusterSpec   `json:"spec"`
	WorkerSize  string               `json:"worker_size"`
	Zones       []string             `json:"zones"`
	PublicIPs   string               `json:"public_ips"`
	IAM         string               `json:"iam"`
	Assumptions string               `json:"assumptions"`
	Steps       []source.ClusterStep `json:"steps"`
	Finish      string               `json:"finish"`
	Estimate    string               `json:"estimate"`
	change.ProvisionResult
}

func (o provisionOptions) preview() provisionReport {
	s := o.spec
	r := provisionReport{
		Command: "provision", Cloud: "Yandex Cloud", Destroy: o.destroy, Spec: s,
		WorkerSize:  "2 vCPU, 4 GiB RAM, 40 GiB SSD",
		PublicIPs:   fmt.Sprintf("%d IPv4 (1 API, %d workers); admin TCP 22, 443, 6443", s.Workers+1, s.Workers),
		IAM:         "folder bindings: cluster-sa → k8s.clusters.agent, vpc.publicAdmin; node-sa → container-registry.images.puller",
		Assumptions: "authenticated yc profile, dedicated folder, VPC and public IP permissions, available quota, supported version, stable admin IPv4",
		Steps:       s.Steps(), Estimate: s.Estimate(),
		Finish:          "Save a private kubeconfig and check node readiness.",
		ProvisionResult: change.ProvisionResult{Status: "preview"},
	}
	r.Spec.PublicKey, r.Spec.Identity, r.Spec.KnownHosts = "", "", ""
	for _, step := range r.Steps {
		if step.Kind == "subnet" {
			r.Zones = append(r.Zones, step.Zone)
		}
	}
	if s.Mode == "k3s" {
		r.PublicIPs = fmt.Sprintf("%d IPv4 (one per server and worker VM); admin TCP 22, 6443", s.Workers+len(r.Zones))
		r.IAM = "operator manages Compute VMs and disks; no new service accounts or role bindings"
		r.Assumptions += ", matching SSH keys and independently verified host keys"
		r.Finish = "Install K3s over SSH. " + r.Finish
	} else {
		r.Assumptions += ", managed Kubernetes, service account, folder IAM and Kubernetes API permissions"
	}
	if o.destroy {
		slices.Reverse(r.Steps)
		r.Finish = "Remove the stack's local kubeconfig and state."
	}
	return r
}

func (r provisionReport) description() string {
	var b strings.Builder
	s := r.Spec
	action := "create or resume"
	if r.Destroy {
		action = "destroy recorded resources (irreversible)"
	}
	fmt.Fprintf(&b, "Offline preview | %s | %s\nProfile %q | folder %s | cluster %s | %s %s\n",
		r.Cloud, action, s.Profile, s.Folder, s.Name, s.Mode, s.Version)
	fmt.Fprintf(&b, "Zones: %s | HA: %t | workers: %d × %s\nAdmin CIDR: %s\nPublic IPs: %s\nIAM: %s\nAssumptions: %s\n",
		strings.Join(r.Zones, ", "), s.HA, s.Workers, r.WorkerSize, s.AdminCIDR, r.PublicIPs, r.IAM, r.Assumptions)
	fmt.Fprintln(&b, "Cloud steps:", action)
	for i, step := range r.Steps {
		fmt.Fprintf(&b, "  %d. %s", i+1, step.Key)
		if step.Zone != "" {
			fmt.Fprint(&b, " | ", step.Zone)
		}
		fmt.Fprintln(&b)
	}
	fmt.Fprintln(&b, r.Finish)
	fmt.Fprintln(&b, "Estimated cost while running:", r.Estimate)
	return b.String()
}

type provisionFunc func(context.Context, source.ClusterSpec, bool, func(context.Context, string) string, func(string)) (change.ProvisionResult, error)

var provisionID = regexp.MustCompile(`^[0-9a-f]{64}$`)

type operationReview struct {
	c      *chat
	dialog bool
	err    error
}

func (r *operationReview) progress(text string) {
	if r.err == nil {
		_, r.err = fmt.Fprintln(r.c.prompts, printable(text))
	}
}

func (r *operationReview) confirm(ctx context.Context, id string) string {
	if !provisionID.MatchString(id) || ctx.Err() != nil || r.err != nil {
		return ""
	}
	if deadline, ok := ctx.Deadline(); ok {
		r.progress("Approval expires " + deadline.Format(time.RFC3339))
	}
	if r.dialog {
		r.progress("Чтобы разрешить изменения, введите approve и указанный ниже идентификатор целиком.")
	}
	if r.err != nil {
		return ""
	}
	_, r.err = fmt.Fprintf(r.c.prompts, "Type approve %s to continue: ", id)
	if r.err != nil || readApproval(ctx, r.c.input(ctx), r.c.prompts) != id {
		return ""
	}
	return id
}

func (o provisionOptions) execute(ctx context.Context, c *chat, apply provisionFunc) error {
	if err := o.spec.Validate(); err != nil {
		return err
	}
	r := o.preview()
	var runErr error
	if o.run {
		prompt := r.description()
		if o.dialog {
			action := "создать кластер " + r.Spec.Name + " или продолжить его создание"
			if o.destroy {
				action = "безвозвратно удалить ресурсы кластера " + r.Spec.Name + ", указанные в локальном состоянии"
			}
			prompt += fmt.Sprintf("План: %s в Yandex Cloud (профиль %s, каталог %s).\nВведите yes для чтения состояния и проверки облака. Изменения требуют отдельного подтверждения.\n", action, r.Spec.Profile, r.Spec.Folder)
		}
		if err := c.confirm(ctx, prompt+"Read local state and check Yandex Cloud before separate write approval?"); err != nil {
			return err
		}
		review := operationReview{c: c, dialog: o.dialog}
		r.ProvisionResult, runErr = apply(ctx, o.spec, o.destroy, review.confirm, review.progress)
		runErr = errors.Join(runErr, review.err)
	}
	if o.json {
		return errors.Join(runErr, json.NewEncoder(c.out).Encode(r))
	}
	if !o.run {
		_, err := fmt.Fprintln(c.out, r.description()+"Add --run to review live state and approve changes.")
		return err
	}
	var result strings.Builder
	fmt.Fprintf(&result, "OpenDevOps provision | %s | completed: %d\n", r.Status, r.Completed)
	if r.PlanID != "" {
		fmt.Fprintln(&result, "Plan ID:", r.PlanID)
	}
	if r.Kubeconfig != "" {
		fmt.Fprintln(&result, "Kubeconfig:", printable(r.Kubeconfig))
	}
	_, err := io.WriteString(c.out, result.String())
	return errors.Join(runErr, err)
}
