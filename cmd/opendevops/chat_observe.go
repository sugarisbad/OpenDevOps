package main

import (
	"context"
	"fmt"

	"github.com/sugarisbad/OpenDevOps/v2/internal/change"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

func (c *chat) observeDialog(ctx context.Context) error {
	o := observeOptions{run: true, dialog: true}
	s := &o.spec
	s.Context = c.opts.Context
	if c.namespaceSet {
		s.Namespace = c.opts.Namespace
	}
	if _, err := fmt.Fprintln(c.prompts, "Use existing Secret names only, never values. / Указывайте только имена существующих Secret, не значения."); err != nil {
		return err
	}
	if err := c.deliveryFields(ctx, []deliveryField{
		{"Absolute kubeconfig path / Полный путь к kubeconfig", &s.Kubeconfig},
		{"Kubernetes context / Контекст Kubernetes", &s.Context},
		{"Existing namespace / Существующее пространство имён", &s.Namespace},
		{"Monitoring stack name / Имя стека мониторинга", &s.Name},
		{"Grafana admin Secret name / Имя Secret администратора Grafana", &s.AdminSecret},
	}); err != nil {
		return err
	}
	var err error
	s.SlackSecret, err = c.optional(ctx, "Slack webhook Secret name / Имя Secret для Slack (blank skips / Enter — пропустить)")
	if err != nil {
		return err
	}
	s.TelegramSecret, err = c.optional(ctx, "Telegram bot Secret name / Имя Secret для бота Telegram (blank skips / Enter — пропустить)")
	if err != nil {
		return err
	}
	if s.TelegramSecret != "" {
		id, err := c.field(ctx, "Telegram chat ID / Идентификатор чата Telegram")
		if err != nil {
			return err
		}
		if err := o.chatID(id); err != nil {
			return err
		}
	}
	return o.execute(ctx, c, change.Observe)
}

func (c *chat) opsDialog(ctx context.Context, verify bool) error {
	o := opsOptions{run: true, dialog: true}
	s := &o.spec
	s.Context = c.opts.Context
	if err := c.deliveryFields(ctx, []deliveryField{
		{"Absolute kubeconfig path / Полный путь к kubeconfig", &s.Kubeconfig},
		{"Kubernetes context / Контекст Kubernetes", &s.Context},
	}); err != nil {
		return err
	}
	if verify {
		var workers string
		if err := c.deliveryFields(ctx, []deliveryField{
			{"Expected workers / Ожидаемое число рабочих узлов (1–12)", &workers},
			{"Expected version / Ожидаемая версия (managed: 1.34, K3s: v1.34.3+k3s1)", &s.ExpectVersion},
		}); err != nil {
			return err
		}
		if err := platformNumber(&s.ExpectWorkers)(workers); err != nil {
			return err
		}
		return o.execute(ctx, c, source.InspectOps)
	}
	var err error
	s.Node, err = c.optional(ctx, "Node for maintenance / Узел для обслуживания (blank skips / Enter — пропустить)")
	if err != nil {
		return err
	}
	s.TargetVersion, err = c.optional(ctx, "Target Kubernetes version / Целевая версия Kubernetes (1.NN, blank skips / Enter — пропустить)")
	if err != nil {
		return err
	}
	rate, err := c.optional(ctx, "USD cents per node-hour / Цена узла в центах США за час (blank skips / Enter — пропустить)")
	if err != nil {
		return err
	}
	if rate != "" {
		if err := o.hourlyCents(rate); err != nil {
			return err
		}
	}
	return o.execute(ctx, c, source.InspectOps)
}
