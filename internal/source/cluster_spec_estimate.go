package source

import "fmt"

// Estimate uses a fixed snapshot of the Russia list prices in RUB including VAT.
// The linked Yandex documentation publishes the rate tables in its Markdown view.
func (s ClusterSpec) Estimate() string {
	if s.Validate() != nil {
		return "Estimate unavailable: invalid cluster specification"
	}
	const (
		hours     = 730
		cpu       = 1.24
		ram       = 0.33
		ssd       = 0.0199
		ip        = 0.26352
		masterCPU = 1.76
		masterRAM = 0.46
		vmHourly  = 2*cpu + 4*ram + 40*ssd + ip
	)
	hosts := len(s.zones())
	vms := s.Workers
	var topology string
	var extraHourly float64
	sources := "https://docs.yandex.cloud/ru/ru/compute/pricing.md https://docs.yandex.cloud/ru/ru/vpc/pricing.md"
	if s.Mode == "managed" {
		// The public API endpoint has one address shared by the master hosts.
		extraHourly = float64(hosts)*(2*masterCPU+8*masterRAM) + ip
		topology = fmt.Sprintf("Managed workers: %d; master hosts: %d (2 vCPU at %g/vCPU and 8 GiB RAM at %g/GiB per host) + 1 API public IPv4",
			s.Workers, hosts, masterCPU, masterRAM)
		sources += " https://docs.yandex.cloud/ru/ru/managed-kubernetes/pricing.md https://docs.yandex.cloud/ru/ru/managed-kubernetes/concepts/index.md#master-resources"
	} else {
		vms += hosts
		topology = fmt.Sprintf("K3s servers: %d; agents: %d", hosts, s.Workers)
	}
	monthly := hours * (float64(vms)*vmHourly + extraHourly)
	return fmt.Sprintf("%.2f RUB/month estimate (%dh, Russia list prices checked 2026-12-13, VAT included).\n"+
		"Hourly rates in RUB. %s.\n"+
		"Linux VMs: %d. Per VM: 2 Intel Ice Lake 100%% vCPU at %g each, 4 GiB RAM at %g/GiB, 40 GiB network SSD at %g/GiB, 1 public IPv4 at %g.\n"+
		"Excludes autoscaling, traffic, load balancers, extra storage, backups, logging and discounts.\nSources: %s",
		monthly, hours, topology, vms, cpu, ram, ssd, ip, sources)
}
