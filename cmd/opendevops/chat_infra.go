package main

import "context"

func (c *chat) infraDialog(ctx context.Context) error {
	o := infraOptions{run: true, dialog: true}
	s := &o.spec
	var workers, rate string
	if err := c.deliveryFields(ctx, []deliveryField{
		{"Cloud / Облако (aws, gcp, azure, selectel, vk)", &s.Cloud},
		{"AWS account number, Azure subscription UUID or project ID / Номер аккаунта AWS, UUID подписки Azure или ID проекта", &s.Account},
		{"Region or GCP zone / Регион или зона GCP", &s.Region},
		{"Cluster name / Имя кластера (3–24: a-z, 0-9, -)", &s.Name},
		{"Mode / Режим (managed, k3s)", &s.Mode},
		{"Worker count / Число рабочих узлов (1–12)", &workers},
		{"Admin CIDR / Публичный адрес администратора (IPv4/32)", &s.AdminCIDR},
		{"Version / Версия (managed: 1.34, k3s: v1.34.3+k3s1)", &s.Version},
		{"USD cents per node-hour / Цена узла в центах США за час", &rate},
	}); err != nil {
		return err
	}
	if err := platformNumber(&s.Workers)(workers); err != nil {
		return err
	}
	if err := platformNumber(&s.NodeHourlyCents)(rate); err != nil {
		return err
	}
	if s.Mode == "managed" {
		fee, err := c.optional(ctx, "USD cents per control plane-hour / Цена панели управления в центах США за час (blank for 0 / Enter — 0)")
		if err != nil {
			return err
		}
		if fee != "" {
			if err := o.controlRate(fee); err != nil {
				return err
			}
		}
	}
	if s.Cloud == "selectel" || s.Cloud == "vk" {
		zone, err := c.optional(ctx, "Availability zone / Зона доступности (blank to supply regional inputs in Terraform / Enter — указать параметры региона в Terraform)")
		if err != nil {
			return err
		}
		if zone != "" {
			s.AvailabilityZone = zone
			var fields []deliveryField
			if s.Cloud == "selectel" && s.Mode == "managed" {
				fields = append(fields, deliveryField{"Worker volume type / Тип диска рабочего узла", &s.VolumeType})
			} else {
				fields = append(fields, deliveryField{"Node flavor ID / ID конфигурации узла", &s.NodeFlavor})
				if s.Mode == "managed" {
					fields = append(fields, deliveryField{"Control plane flavor ID / ID конфигурации управляющего узла", &s.MasterFlavor})
				} else {
					fields = append(fields, deliveryField{"Ubuntu amd64 image ID / ID образа Ubuntu amd64", &s.UbuntuImage})
				}
			}
			if err := c.deliveryFields(ctx, fields); err != nil {
				return err
			}
		}
	}
	output, err := c.field(ctx, "Absolute path to a new local project directory / Полный путь к новому каталогу локального проекта")
	if err != nil {
		return err
	}
	s.Output = output
	return o.execute(ctx, c)
}
