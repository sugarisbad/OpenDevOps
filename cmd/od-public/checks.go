package main

import (
	"context"
	"errors"
	"github.com/sugarisbad/OpenDevOps/v3/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/v3/internal/source"
	"strings"
	"time"
)

var invalid = errors.New("unsupported snapshot")

func analyze(ctx context.Context, kind, raw, follow string) (any, error) {
	if strings.TrimSpace(raw) == "" || len(raw)+len(follow) > 16384 {
		return nil, invalid
	}
	if kind == "" || kind == "logs" {
		return analysis.Investigate(ctx, raw, follow, analysis.IncidentPolicy{Budget: 5}, nil), nil
	}
	if follow != "" {
		return nil, invalid
	}
	b := []byte(raw)
	switch kind {
	case "disk", "service", "pressure", "memory":
		return source.HostEvidence(kind, raw, time.Now())
	case "review":
		fs, e := analysis.Review(raw)
		if e != nil {
			return nil, e
		}
		counts := map[string]int{"findings": len(fs)}
		for _, f := range fs {
			counts[f.ID]++
		}
		return counts, nil
	}
	if !analysis.UniqueJSON(b) {
		return nil, invalid
	}
	switch kind {
	case "release":
		return source.ReviewRelease(b)
	case "oci":
		s, e := analysis.ParseImageSample(b)
		if e != nil {
			return nil, e
		}
		return analysis.CheckImage(s), nil
	case "compose":
		return source.ComposeEvidence(raw, nil)
	case "terraform":
		return analysis.Terraform(raw)
	case "opentofu":
		return analysis.OpenTofu(raw)
	case "ci":
		s, e := analysis.CI(raw)
		if e != nil {
			return nil, e
		}
		s.Problems = nil
		return s, nil
	case "ansible":
		s, e := analysis.Ansible(raw)
		if e != nil {
			return nil, e
		}
		s.Issues = nil
		return s, nil
	case "yandex", "selectel", "vk":
		s, e := analysis.ParseInventory(kind, raw)
		if e != nil {
			return nil, e
		}
		return map[string]int{"total": s.Total, "running": s.Running, "failed": s.Failed, "unknown": s.Unknown, "stopped": s.Stopped, "transitional": s.Transitional}, nil
	case "sre":
		frames, e := analysis.ReplayAlerts(b)
		if e != nil || len(frames) == 0 {
			return nil, invalid
		}
		last := frames[len(frames)-1]
		return map[string]any{"frames": len(frames), "incidents": len(last.Incidents), "duplicates": last.Duplicates, "suppressed": last.Suppressed, "uncertain": last.Uncertain, "expired": last.Expired, "at_limit": last.AtLimit}, nil
	}
	return nil, invalid
}
