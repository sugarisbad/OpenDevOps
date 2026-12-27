package source

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/sugarisbad/OpenDevOps/v3/internal/analysis"
)

// Fleet reports counts only. No resource identifiers or opaque states leave the collector.
type Fleet struct {
	Provider   string `json:"provider"`
	Total      int    `json:"total"`
	Ready      int    `json:"ready"`
	Failed     int    `json:"failed"`
	Processing int    `json:"processing"`
	Unknown    int    `json:"unknown"`
}

var badFleet = errors.New("invalid, incomplete or out-of-scope inventory")
var fleetKey = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_-]{0,127}$")

func FleetSnapshot(provider, project string, b []byte) (Fleet, error) {
	if provider == "vk" {
		return NovaSnapshot(project, b)
	}
	used := false
	return fleetPages(provider, project, func(string) ([]byte, error) {
		if used {
			return nil, badFleet
		}
		used = true
		return b, nil
	})
}

// ReadFleet requires explicit operator opt-in. Never accept an origin from a file or flag.
func ReadFleet(ctx context.Context, provider, project string) (Fleet, error) {
	c := regionalClient{header: "Authorization", transport: &http.Transport{DisableKeepAlives: true}}
	switch provider {
	case "mws":
		c.base = "https://mk8s.mwsapis.ru"
		c.token = os.Getenv("OPENDEVOPS_MWS_TOKEN")
	case "timeweb":
		c.base = "https://api.timeweb.cloud"
		c.token = os.Getenv("OPENDEVOPS_TIMEWEB_TOKEN")
	default:
		return Fleet{}, badFleet
	}
	return c.fleet(ctx, provider, project)
}

func (c regionalClient) fleet(ctx context.Context, provider, project string) (Fleet, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	return fleetPages(provider, project, func(path string) ([]byte, error) {
		var b json.RawMessage
		if reason := c.get(ctx, path, &b); reason != "" {
			return nil, errors.New(reason)
		}
		return b, nil
	})
}

func fleetPages(provider, project string, get func(string) ([]byte, error)) (Fleet, error) {
	p, e := strconv.ParseInt(project, 10, 32)
	if !fleetKey.MatchString(project) || provider != "mws" && (provider != "timeweb" || e != nil || p < 1 || strconv.FormatInt(p, 10) != project) {
		return Fleet{}, badFleet
	}
	r := Fleet{Provider: provider}
	ids, tokens := map[string]bool{}, map[string]bool{}
	next := ""
	total := -1
	for page := 0; page < 10; page++ {
		path := "/mk8s/v1/projects/" + project + "/clusters?pageSize=100"
		if next != "" {
			path += "&pageToken=" + url.QueryEscape(next)
		}
		if provider == "timeweb" {
			path = "/api/v1/k8s/clusters?limit=100&offset=" + strconv.Itoa(len(ids))
		}
		b, err := get(path)
		if err != nil {
			return Fleet{}, err
		}
		var envelope map[string]json.RawMessage
		if !analysis.UniqueJSON(b) || json.Unmarshal(b, &envelope) != nil {
			return Fleet{}, badFleet
		}
		for key := range envelope {
			if provider == "mws" && (key == "items" || key == "nextPageToken") || provider == "timeweb" && (key == "meta" || key == "clusters" || key == "response_id") {
				continue
			}
			return Fleet{}, badFleet
		}
		if provider == "timeweb" {
			var v struct {
				Meta     struct{ Total *int }
				Clusters []struct {
					ID      int32
					Project int32 `json:"project_id"`
					Status  string
				}
			}
			if json.Unmarshal(b, &v) != nil || v.Meta.Total == nil || v.Clusters == nil || len(v.Clusters) > 100 || *v.Meta.Total < 0 || *v.Meta.Total > 1000 || page > 0 && total != *v.Meta.Total {
				return Fleet{}, badFleet
			}
			total = *v.Meta.Total
			for _, x := range v.Clusters {
				id := strconv.Itoa(int(x.ID))
				if x.ID < 1 || x.Project < 1 || ids[id] || x.Status == "" {
					return Fleet{}, badFleet
				}
				ids[id] = true
				if int64(x.Project) == p {
					r.Total++
					r.Unknown++
				}
			}
			if len(ids) == total {
				return r, nil
			}
			if len(ids) > total || len(v.Clusters) == 0 {
				return Fleet{}, badFleet
			}
			continue
		}
		var v struct {
			Items []struct {
				Kind     string
				Metadata struct{ ID string }
				Spec     map[string]json.RawMessage
				Status   struct{ Ready struct{ State string } }
			}
			NextPageToken string
		}
		if json.Unmarshal(b, &v) != nil || v.Items == nil || len(v.Items) > 100 {
			return Fleet{}, badFleet
		}
		for _, x := range v.Items {
			id := x.Metadata.ID
			name, ok := strings.CutPrefix(id, "mk8s/projects/"+project+"/clusters/")
			if !ok || !fleetKey.MatchString(name) || ids[id] || x.Spec == nil || x.Kind != "" && x.Kind != "mk8s/v1/Cluster" {
				return Fleet{}, badFleet
			}
			ids[id] = true
			r.Total++
			switch x.Status.Ready.State {
			case "OK":
				r.Ready++
			case "FAILED":
				r.Failed++
			case "PROCESSING":
				r.Processing++
			default:
				r.Unknown++
			}
		}
		next = v.NextPageToken
		if next == "" {
			return r, nil
		}
		if tokens[next] || len(next) > 1024 {
			return Fleet{}, badFleet
		}
		tokens[next] = true
	}
	return Fleet{}, badFleet
}

// NovaSnapshot summarizes a complete project export, without inferring Kubernetes membership.
func NovaSnapshot(project string, b []byte) (Fleet, error) {
	var page struct {
		Servers []struct {
			ID, Status string
			Tenant     string `json:"tenant_id"`
		}
		Links []json.RawMessage `json:"servers_links"`
	}
	if !fleetKey.MatchString(project) || !analysis.UniqueJSON(b) || json.Unmarshal(b, &page) != nil || page.Servers == nil || len(page.Links) > 0 || len(page.Servers) > 1000 {
		return Fleet{}, badFleet
	}
	r := Fleet{Provider: "vk", Total: len(page.Servers)}
	seen := map[string]bool{}
	for _, s := range page.Servers {
		if !regionalUUID.MatchString(s.ID) || seen[strings.ToLower(s.ID)] || s.Tenant != project || s.Status == "" {
			return Fleet{}, badFleet
		}
		seen[strings.ToLower(s.ID)] = true
		switch s.Status {
		case "ACTIVE":
			r.Ready++
		case "ERROR":
			r.Failed++
		case "BUILD", "REBUILD", "REBOOT", "RESIZE":
			r.Processing++
		default:
			r.Unknown++
		}
	}
	return r, nil
}
