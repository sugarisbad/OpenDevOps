package main

import (
	"context"
	"errors"
	"strconv"

	"github.com/sugarisbad/OpenDevOps/v2/internal/change"
)

func (c *chat) clusterDialog(ctx context.Context, destroy bool) error {
	o := provisionOptions{run: true, destroy: destroy, dialog: true}
	s := &o.spec
	s.Profile, s.Folder = c.opts.Yandex.Account, c.opts.Yandex.Location
	// A saved Linux connection is scoped to its original host.
	if c.opts.SSH.Host == "" {
		s.Identity, s.KnownHosts = c.opts.SSH.Identity, c.opts.SSH.KnownHosts
	}
	var count, ha string
	for _, field := range []struct {
		label string
		value *string
		k3s   bool
	}{
		{"Yandex Cloud Kubernetes: managed (managed service / облачный сервис) or k3s (your VMs / свои ВМ)", &s.Mode, false},
		{"Yandex Cloud CLI profile name / Имя профиля yc", &s.Profile, false},
		{"Folder ID / ID каталога (20 characters / 20 символов)", &s.Folder, false},
		{"Cluster name / Имя кластера (1–24: a-z, 0-9, -)", &s.Name, false},
		{"Availability zone / Зона доступности (ru-central1-a, ru-central1-b, ru-central1-d)", &s.Zone, false},
		{"Worker count / Число рабочих узлов (1–12, HA: 3–12)", &count, false},
		{"High availability across 3 zones / Отказоустойчивость в трёх зонах (yes/no, да/нет)", &ha, false},
		{"Admin CIDR / Публичный адрес администратора (IPv4/32)", &s.AdminCIDR, false},
		{"Version / Версия (managed: 1.34, k3s: v1.34.3+k3s1)", &s.Version, false},
		{"SSH public key path / Полный путь к открытому ключу SSH", &s.PublicKey, true},
		{"SSH identity path only / Только полный путь к файлу закрытого ключа SSH", &s.Identity, true},
		{"Trusted known_hosts path / Полный путь к проверенному файлу known_hosts", &s.KnownHosts, true},
	} {
		if field.k3s && s.Mode != "k3s" {
			*field.value = ""
			continue
		}
		if *field.value == "" {
			answer, err := c.field(ctx, field.label)
			if err != nil {
				return err
			}
			*field.value = answer
		}
	}
	var err error
	if s.Workers, err = strconv.Atoi(count); err != nil {
		return errors.New("enter a decimal worker count / укажите число рабочих узлов цифрами")
	}
	switch ha {
	case "yes", "да":
		s.HA = true
	case "no", "нет":
	default:
		return errors.New("expected yes or no (да/нет)")
	}
	return o.execute(ctx, c, change.Provision)
}
