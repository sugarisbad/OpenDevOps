package source

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"regexp"
)

type YCStatus struct {
	Access string `json:"access"`
	Status string `json:"status"`
	Health string `json:"health,omitempty"`
}

func YCMetadata(ctx context.Context, kind, folder, id string, approve func(string) bool) (YCStatus, error) {
	return ycMetadata(ctx, kind, folder, id, approve, nil)
}
func ycMetadata(ctx context.Context, kind, folder, id string, approve func(string) bool, tr http.RoundTripper) (YCStatus, error) {
	var r YCStatus
	if kind == "metric" {
		if !regionalID.MatchString(folder) || !regexp.MustCompile("^[a-zA-Z][a-zA-Z0-9_.-]{0,127}$").MatchString(id) || approve == nil || !approve("metric "+id+" in folder "+folder) {
			return r, errors.New("invalid or cancelled metric scope")
		}
		c := regionalClient{"https://monitoring.api.cloud.yandex.net/monitoring/v2", "Authorization", os.Getenv("OPENDEVOPS_YC_IAM"), tr}
		var result struct {
			Names         []string
			NextPageToken string
		}
		r.Status = "unknown"
		if state := c.get(ctx, "/metrics/names?folderId="+folder+"&nameFilter="+url.QueryEscape(id), &result); state != "" {
			r.Access = state
			return r, nil
		}
		if result.Names == nil || result.NextPageToken != "" {
			r.Access = "incomplete"
			return r, nil
		}
		r.Access = "readable"
		r.Status = "not_observed"
		for _, name := range result.Names {
			if name == id {
				r.Status = "present"
			}
		}
		return r, nil
	}
	base := map[string]string{
		"service-account": "https://iam.api.cloud.yandex.net/iam/v1/serviceAccounts",
		"lockbox":         "https://lockbox.api.cloud.yandex.net/lockbox/v1/secrets",
		"postgresql":      "https://mdb.api.cloud.yandex.net/managed-postgresql/v1/clusters",
	}[kind]
	if base == "" || !regionalID.MatchString(id) || !regionalID.MatchString(folder) || approve == nil || !approve(kind+" "+id+" in folder "+folder) {
		return r, errors.New("invalid scope or cancelled read")
	}
	c := regionalClient{base, "Authorization", os.Getenv("OPENDEVOPS_YC_IAM"), tr}
	var v struct{ ID, FolderID, Status, Health string }
	r.Status = "unknown"
	if e := c.get(ctx, "/"+id, &v); e != "" {
		r.Access = e
		return r, nil
	}
	if v.ID != id || v.FolderID != folder {
		r.Access = "scope_mismatch"
		return r, nil
	}
	r.Access = "readable"
	switch kind {
	case "service-account":
		r.Status = "present"
	case "lockbox":
		switch v.Status {
		case "ACTIVE", "INACTIVE":
			r.Status = v.Status
		}
	case "postgresql":
		r.Health = "unknown"
		switch v.Status {
		case "RUNNING", "STOPPED":
			r.Status = v.Status
		}
		switch v.Health {
		case "ALIVE", "DEAD", "DEGRADED":
			r.Health = v.Health
		}
	}
	return r, nil
}
