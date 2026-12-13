package main

import "context"

type deliveryField struct {
	label string
	value *string
}

func (c *chat) deliveryFields(ctx context.Context, fields []deliveryField) error {
	for _, field := range fields {
		if *field.value != "" {
			continue
		}
		answer, err := c.field(ctx, field.label)
		if err != nil {
			return err
		}
		*field.value = answer
	}
	return nil
}

func (c *chat) deliveryDialog(ctx context.Context) error {
	d := newDelivery()
	d.run, d.dialog = true, true
	s := &d.spec
	if c.namespaceSet {
		s.Namespace = c.opts.Namespace
	}
	var port, replicas string
	if err := c.deliveryFields(ctx, []deliveryField{
		{"Local Git repository directory / Каталог локального репозитория Git", &s.Repo},
		{"New output directory outside the checkout / Полный путь к новому каталогу вне репозитория", &s.Output},
		{"Local branch / Локальная ветка (main)", &s.Base},
		{"Public HTTPS Git URL without credentials / Публичный URL Git без учётных данных (https://github.com/org/repo.git)", &s.Remote},
		{"Application name / Имя приложения", &s.Name},
		{"Namespace / Пространство имён", &s.Namespace},
		{"Image / Образ (registry.example.org/path@sha256:HEX)", &s.Image},
		{"TCP port / Порт TCP (1–65535)", &port},
		{"Replicas / Число реплик (1–100)", &replicas},
		{"CI provider / Система CI (github, gitlab)", &s.CI},
		{"Deployment format / Формат развёртывания (manifests, helm)", &s.Format},
		{"GitOps controller / Контроллер GitOps (argocd, flux)", &s.GitOps},
	}); err != nil {
		return err
	}
	if err := platformNumber(&s.Port)(port); err != nil {
		return err
	}
	if err := platformNumber(&s.Replicas)(replicas); err != nil {
		return err
	}
	return d.execute(ctx, c)
}

func (c *chat) rolloutDialog(ctx context.Context) error {
	d := newRollout()
	d.run, d.dialog = true, true
	s := &d.spec
	s.Context = c.opts.Context
	if c.namespaceSet {
		s.Namespace = c.opts.Namespace
	}
	if err := c.deliveryFields(ctx, []deliveryField{
		{"Absolute kubeconfig path / Полный путь к kubeconfig", &s.Kubeconfig},
		{"Kubernetes context / Контекст Kubernetes", &s.Context},
		{"Namespace / Пространство имён", &s.Namespace},
		{"Deployment name / Имя Deployment", &s.Name},
		{"Container name / Имя контейнера", &s.Container},
		{"Expected current image / Ожидаемый текущий образ (registry.example.org/path@sha256:HEX)", &s.From},
		{"Replacement image / Новый образ (registry.example.org/path@sha256:HEX)", &s.To},
	}); err != nil {
		return err
	}
	return d.execute(ctx, c)
}
