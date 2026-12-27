package taskapi

import (
	"context"
	"github.com/sugarisbad/OpenDevOps/v3/internal/advisor"
	"github.com/sugarisbad/OpenDevOps/v3/internal/config"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type modelProfile struct {
	Provider, Endpoint, Model, Folder, TokenFile string
	Requests                                     int
}
type reviewOption struct {
	p        *passwords
	alias    string
	profile  modelProfile
	remember bool
}

func (p *passwords) validModels() bool {
	if len(p.Models) > 8 {
		return false
	}
	for k, m := range p.Models {
		if !projectName.MatchString(k) || k == "rules" || m.Requests < 1 || m.Requests > 60 {
			return false
		}
		switch m.Provider {
		case "local", "ollama":
			if config.ValidateLocalURL(m.Endpoint) != nil || (config.Settings{Provider: "local", LocalModel: m.Model}).Validate() != nil || !regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._:/-]{0,95}$").MatchString(m.Model) || m.TokenFile+m.Folder != "" {
				return false
			}
		case "gigachat", "yandexgpt":
			if m.Endpoint+m.Model != "" || !filepath.IsAbs(m.TokenFile) || m.Provider == "gigachat" && m.Folder != "" || m.Provider == "yandexgpt" && !regexp.MustCompile("^[a-z0-9]{20}$").MatchString(m.Folder) {
				return false
			}
		default:
			return false
		}
	}
	return true
}
func (m modelProfile) hosted() bool { return m.Provider == "gigachat" || m.Provider == "yandexgpt" }
func (s *Server) choices(a *account) map[string]string {
	if s.passwords == nil || a.email == "" || a.role != "operator" {
		return nil
	}
	out := map[string]string{}
	for k, m := range s.passwords.Models {
		out[k] = strings.TrimSpace(m.Provider + " " + m.Model)
	}
	return out
}
func (s *Server) option(a *account, args []string) (o reviewOption, ok bool) {
	if len(args) != 3 || s.choices(a) == nil {
		return
	}
	o.remember = args[2] == "remember"
	if o.remember && !s.passwords.Memory || !o.remember && args[2] != "discard" {
		return
	}
	if args[0] == "rules" {
		return o, args[1] == "rules"
	}
	m, exists := s.passwords.Models[args[0]]
	if !exists || m.hosted() && args[1] != "share-ids" || !m.hosted() && args[1] != "local" {
		return
	}
	o.p, o.alias, o.profile = s.passwords, args[0], m
	return o, true
}
func modelKey(path string) string {
	st, e := os.Lstat(path)
	if e != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 {
		return ""
	}
	f, e := os.Open(path)
	if e != nil {
		return ""
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || !os.SameFile(info, st) {
		return ""
	}
	b, e := io.ReadAll(io.LimitReader(f, 8193))
	if e != nil || len(b) > 8192 {
		return ""
	}
	return strings.TrimSpace(string(b))
}
func (o reviewOption) run(ctx context.Context, env, first, follow string) advisor.Review {
	rules := func(reason string) advisor.Review {
		v := advisor.ReviewSignals(ctx, first, follow, "", "", "", 0)
		v.Model.State = reason
		return v
	}
	if o.p == nil {
		return rules("disabled")
	}
	if env != o.p.Environment {
		return rules("policy_denied")
	}
	m := o.profile
	if !o.p.limit(ctx, "inference:"+o.alias, m.Requests) {
		return rules("budget_exhausted")
	}
	if !m.hosted() {
		return m.local(ctx, first, follow)
	}
	token := modelKey(m.TokenFile)
	if token == "" {
		return rules("credential_missing")
	}
	return advisor.ReviewHosted(ctx, first, follow, m.Provider, m.Folder, token)
}
func (m modelProfile) local(ctx context.Context, first, follow string) advisor.Review {
	return advisor.ReviewSignals(ctx, first, follow, m.Provider, m.Endpoint, m.Model, 1)
}
