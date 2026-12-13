package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/sugarisbad/OpenDevOps/v2/internal/change"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

const infraUsage = `Usage: opendevops infra --cloud aws|gcp|azure|selectel|vk --account ID --region REGION_OR_GCP_ZONE
  --name NAME --mode managed|k3s --workers N --admin-cidr IPv4/32 --version VERSION
  --node-hourly-cents N [--control-hourly-cents N] --output ABS [--run] [--json]
  Selectel and VK Cloud: optionally set --availability-zone ZONE and all
  applicable inputs (--volume-type, --node-flavor, --master-flavor, --ubuntu-image).

Offline preview by default. Use --json to inspect the generated files.
With --run, type yes to check the local output directory, then approve PLAN_ID
to create the local project only. The operator runs Terraform apply and, for
k3s, Ansible separately.`

type infraOptions struct {
	spec              source.InfraSpec
	run, json, dialog bool
}

func (o *infraOptions) controlRate(value string) error {
	n, err := strconv.ParseUint(value, 10, 31)
	if err != nil {
		return errors.New("expected a nonnegative decimal control plane rate")
	}
	o.spec.ControlHourlyCents = int(n)
	return nil
}

func runInfra(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer) int {
	var o infraOptions
	fs := flag.NewFlagSet("infra", flag.ContinueOnError)
	s := &o.spec
	fs.StringVar(&s.Cloud, "cloud", "", "aws, gcp, azure, selectel or vk")
	fs.StringVar(&s.Account, "account", "", "AWS account number, Azure subscription UUID or cloud project ID")
	fs.StringVar(&s.Region, "region", "", "cloud region or GCP zone")
	fs.StringVar(&s.AvailabilityZone, "availability-zone", "", "Selectel segment or VK Cloud zone")
	fs.StringVar(&s.VolumeType, "volume-type", "", "Selectel managed worker disk type")
	fs.StringVar(&s.NodeFlavor, "node-flavor", "", "Selectel K3s or VK Cloud node flavor ID")
	fs.StringVar(&s.MasterFlavor, "master-flavor", "", "VK Cloud managed control plane flavor ID")
	fs.StringVar(&s.UbuntuImage, "ubuntu-image", "", "Selectel or VK Cloud Ubuntu amd64 image ID for K3s")
	fs.StringVar(&s.Name, "name", "", "cluster name (3–24 lowercase letters, digits and hyphens)")
	fs.StringVar(&s.Mode, "mode", "", "managed or k3s")
	fs.Func("workers", "worker count (1–12)", platformNumber(&s.Workers))
	fs.StringVar(&s.AdminCIDR, "admin-cidr", "", "single public administrator address (IPv4/32)")
	fs.StringVar(&s.Version, "version", "", "managed Kubernetes minor (1.34) or pinned k3s release (v1.34.3+k3s1)")
	fs.Func("node-hourly-cents", "USD cents per node-hour (1–1000000)", platformNumber(&s.NodeHourlyCents))
	fs.Func("control-hourly-cents", "USD cents per managed control plane-hour (0–1000000)", o.controlRate)
	fs.StringVar(&s.Output, "output", "", "absolute path to a new local project directory")
	fs.BoolVar(&o.run, "run", false, "prompt before checking the output path and again before writing files")
	fs.BoolVar(&o.json, "json", false, "write the JSON report and generated files to stdout")
	return runKubeCLI(fs, infraUsage, args, in, out, stderr, func(c *chat) error {
		return o.execute(ctx, c)
	})
}

func (o infraOptions) execute(ctx context.Context, c *chat) error {
	files, err := o.spec.Files()
	if err != nil {
		return err
	}
	// Unlike a Git delivery, the complete bundle is available before any reads.
	if !o.run && o.json {
		return json.NewEncoder(c.out).Encode(deliveryReport[source.InfraSpec]{
			Command: "infra", Spec: o.spec, DeliveryResult: change.DeliveryResult{Status: "preview", Files: files},
		})
	}
	d := deliveryCommand[source.InfraSpec]{
		name: "infra", spec: o.spec, run: o.run, json: o.json, dialog: o.dialog, apply: change.Infra,
		describe: func(s source.InfraSpec, dialog bool) string {
			return describeInfra(s, dialog, slices.Sorted(maps.Keys(files)))
		},
	}
	if err := d.execute(ctx, c); err != nil || !o.run || o.json {
		return err
	}
	_, err = fmt.Fprintf(c.out, `Project / Проект: %s
Review / Проверьте: terraform init, terraform validate, terraform plan -out=create.tfplan, terraform show create.tfplan
Guide: https://github.com/sugarisbad/OpenDevOps/blob/main/docs/infra.md
Инструкция: https://github.com/sugarisbad/OpenDevOps/blob/main/docs/infra.ru.md
`, o.spec.Output)
	return err
}

func describeInfra(s source.InfraSpec, dialog bool, names []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Offline preview | Cloud infrastructure\nCloud: %s | account: %s | region/zone: %s\n", s.Cloud, s.Account, s.Region)
	fmt.Fprintf(&b, "Cluster: %s | mode: %s | version: %s | workers: %d | admin CIDR: %s\n", s.Name, s.Mode, s.Version, s.Workers, s.AdminCIDR)
	fmt.Fprintf(&b, "Cost estimate: %s\nNew output directory: %s\nFiles: %s\n", s.Estimate(), s.Output, strings.Join(names, ", "))
	if s.Mode == "k3s" {
		fmt.Fprintln(&b, "Terraform input: ssh_public_key (public key only / только открытый ключ).")
	}
	if s.Cloud == "selectel" && s.Mode == "managed" {
		fmt.Fprintln(&b, "Private Kubernetes API: separate VPN required / Для доступа к приватному API нужен отдельный VPN.")
	}
	fmt.Fprintln(&b, "Check the output path, then create a local project only. No cloud resources are created.")
	fmt.Fprintln(&b, "The operator runs Terraform apply and, for k3s, Ansible separately.")
	if dialog {
		fmt.Fprintln(&b, "Введите yes для проверки пути. Запись локального проекта требует отдельного подтверждения. Ресурсы в облаке не создаются. Оператор запускает Terraform apply и, для k3s, Ansible отдельно.")
	}
	return b.String()
}
