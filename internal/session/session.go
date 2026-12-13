// Package session stores bounded, redacted investigation history. It never
// serializes a chat, a plan, a provider configuration or raw finding objects.
package session

import (
	"errors"
	"regexp"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/v2/internal/planner"
)

const (
	Version    = 1
	MaxHistory = 20
	DefaultTTL = 7 * 24 * time.Hour
)

type Snapshot struct {
	Version int       `json:"version"`
	ID      string    `json:"id"`
	Created time.Time `json:"created"`
	Expires time.Time `json:"expires"`
	History []Entry   `json:"history"`
}

type Entry struct {
	At     time.Time      `json:"at"`
	Checks []planner.Kind `json:"checks"`
	Counts map[string]int `json:"counts"`
}

func Record(kinds []planner.Kind, findings []analysis.Finding) Entry {
	e := Entry{At: time.Now().UTC(), Checks: kinds, Counts: map[string]int{}}
	for _, f := range findings {
		e.Counts[f.ID]++
	}
	return e
}

var idPattern = regexp.MustCompile(`^[0-9a-f]{16}$`)

func ValidID(id string) bool { return idPattern.MatchString(id) }

func ValidateTTL(ttl time.Duration) error {
	if ttl < time.Hour || ttl > 30*24*time.Hour {
		return errors.New("session lifetime must be between 1h and 720h")
	}
	return nil
}

func (s Snapshot) Validate() error {
	if s.Version != Version {
		return errors.New("unsupported session format version")
	}
	invalid := errors.New("invalid session data")
	if !ValidID(s.ID) || s.Created.IsZero() || len(s.History) < 1 || len(s.History) > MaxHistory {
		return invalid
	}
	if err := ValidateTTL(s.Expires.Sub(s.Created)); err != nil {
		return err
	}
	var last time.Time
	for _, entry := range s.History {
		if entry.At.IsZero() || entry.At.Before(last) || entry.At.After(s.Created) ||
			entry.Counts == nil || planner.ValidateKinds(entry.Checks) != nil {
			return invalid
		}
		last = entry.At
		seen := map[planner.Kind]bool{}
		for _, k := range entry.Checks {
			if seen[k] {
				return invalid
			}
			seen[k] = true
		}
		for id, count := range entry.Counts {
			if analysis.RuleTitle(id) == "" || count < 1 || count > 10_000_000 {
				return invalid
			}
		}
	}
	return nil
}
