package planner

import (
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"strconv"
)

const (
	Service  Kind = "service"
	Disk     Kind = "disk"
	Pressure Kind = "pressure"
)

var (
	linuxTerms    = words(`linux|ssh|линукс(а|е)?`)
	hostTerms     = words(`hosts?|servers?|сервер(а|е|ов)?|хост(а|е|ов)?`)
	serviceTerms  = words(`systemd|services?|служб(а|у|ы|е)?|сервис(а|ы|ов|е)?`)
	diskTerms     = words(`disks?|filesystems?|disk space|диск(а|е|и|ов)?|место на диске|файлов(ая система|ую систему)`)
	pressureTerms = words(`pressure|psi|cpu|memory|i/o|нагрузк(а|у|и)|памят(ь|и)|процессор(а)?`)
)

func (o Options) matchLinux(request string, wanted map[Kind]bool) {
	linux := linuxTerms.MatchString(request)
	attached := o.SSH.Host != "" || o.LinuxSnapshots != ""
	// Generic terms like "service" and "memory" also occur in cloud and
	// Kubernetes requests. Only claim them with a Linux target or keyword.
	if !attached && (!linux || len(wanted) > 0) {
		return
	}
	service, disk, pressure := serviceTerms.MatchString(request), diskTerms.MatchString(request), pressureTerms.MatchString(request)
	if !service && !disk && !pressure && (linux || hostTerms.MatchString(request)) {
		service, disk, pressure = o.SSH.Service != "" || o.LinuxSnapshots != "", true, true
	}
	if service {
		wanted[Service] = true
	}
	if disk {
		wanted[Disk] = true
	}
	if pressure {
		wanted[Pressure] = true
	}
}

func (o Options) linuxScope(k Kind) error {
	s := o.SSH
	if o.LinuxSnapshots != "" {
		if s.Host != "" || s.User != "" || s.Identity != "" || s.KnownHosts != "" || s.Service != "" || (s.Port != 0 && s.Port != 22) {
			return errors.New("choose --linux-snapshots or live SSH flags")
		}
		return nil
	}
	if o.Snapshots != "" || o.CloudSnapshots != "" {
		return errors.New("use --linux-snapshots DIR for Linux checks alongside other snapshots")
	}
	if s.Host == "" || s.User == "" || s.Identity == "" || s.KnownHosts == "" {
		return errors.New("supply --ssh-host, --ssh-user, --known-hosts and --identity or --linux-snapshots DIR")
	}
	if k == Service && s.Service == "" {
		return errors.New("supply --service NAME.service for the systemd check")
	}
	return s.Validate(string(k))
}

func (o Options) HasLinux(k Kind) bool { return o.linuxScope(k) == nil }

func (o Options) linuxTarget(k Kind) string {
	if o.LinuxSnapshots != "" {
		return filepath.Join(o.LinuxSnapshots, string(k)+".txt")
	}
	s := o.SSH
	detail := "root filesystem /"
	switch k {
	case Service:
		detail = "systemd " + s.Service
	case Pressure:
		detail = "CPU, memory and I/O PSI (avg60)"
	}
	return fmt.Sprintf("%s@%s (%s; strict host key: %s)", s.User, net.JoinHostPort(s.Host, strconv.Itoa(s.Port)), detail, s.KnownHosts)
}
