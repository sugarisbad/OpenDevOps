package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/sugarisbad/OpenDevOps/v2/internal/change"
)

func (c *chat) platformDialog(ctx context.Context) error {
	o := platformOptions{run: true, dialog: true}
	s := &o.spec
	s.Context = c.opts.Context
	if c.namespaceSet {
		s.Namespace = c.opts.Namespace
	}
	if _, err := fmt.Fprintln(c.prompts, "Use existing Secret names only, never values. / Указывайте только имена существующих Secret, не значения."); err != nil {
		return err
	}
	var port, replicas, maximum, dns, size string
	for _, field := range []struct {
		label    string
		value    *string
		optional bool
		requires *string
	}{
		{"Absolute kubeconfig path / Полный путь к kubeconfig", &s.Kubeconfig, false, nil},
		{"Kubernetes context / Контекст Kubernetes", &s.Context, false, nil},
		{"Existing namespace / Существующее пространство имён", &s.Namespace, false, nil},
		{"Application name / Имя приложения (1–24)", &s.Name, false, nil},
		{"Image / Образ (registry.example.com/path@sha256:HEX)", &s.Image, false, nil},
		{"TCP port / Порт TCP (1–65535)", &port, false, nil},
		{"Replicas / Число реплик (1–100)", &replicas, false, nil},
		{"Autoscaling maximum / Максимум реплик (≤100)", &maximum, true, nil},
		{"Ingress hostname / Домен для Ingress", &s.Host, true, nil},
		{"Ingress class / Класс Ingress", &s.IngressClass, false, &s.Host},
		{"TLS Secret name / Имя Secret для TLS", &s.TLSSecret, true, &s.Host},
		{"Request ExternalDNS publication / Опубликовать через ExternalDNS (yes/no, да/нет)", &dns, false, &s.Host},
		{"Registry pull Secret name / Имя Secret для реестра", &s.PullSecret, true, nil},
		{"Object storage Secret name / Имя Secret для S3", &s.ObjectSecret, true, nil},
		{"Database / База данных (postgres, mysql, redis)", &s.Database, true, nil},
		{"Database Secret name / Имя Secret для БД", &s.DBSecret, false, &s.Database},
		{"PVC size / Размер тома (1–1024 GiB)", &size, false, &s.Database},
		{"Storage class / Класс хранения", &s.StorageClass, true, &s.Database},
		{"Snapshot class for one backup / Класс снимка для разовой копии", &s.SnapshotClass, true, &s.Database},
		{"Restore from VolumeSnapshot name / Имя снимка для восстановления", &s.RestoreFrom, true, &s.Database},
	} {
		if *field.value != "" || field.requires != nil && *field.requires == "" {
			continue
		}
		var err error
		if field.optional {
			*field.value, err = c.optional(ctx, field.label+" (blank skips / Enter — пропустить)")
		} else {
			*field.value, err = c.field(ctx, field.label)
		}
		if err != nil {
			return err
		}
	}
	for _, count := range []struct {
		text string
		dst  *int
	}{{port, &s.Port}, {replicas, &s.Replicas}, {maximum, &s.MaxReplicas}, {size, &s.StorageGiB}} {
		if count.text != "" {
			if err := platformNumber(count.dst)(count.text); err != nil {
				return err
			}
		}
	}
	switch dns {
	case "yes", "да":
		s.ExternalDNS = true
	case "", "no", "нет":
	default:
		return errors.New("expected yes or no (да/нет)")
	}
	return o.execute(ctx, c, change.Platform)
}
