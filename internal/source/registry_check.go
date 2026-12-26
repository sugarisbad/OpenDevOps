package source

import (
	"context"
	"errors"
	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
	"io"
	"net/http"
	"strings"
	"time"
)

func RegistryCheck(ctx context.Context, raw []byte, approve func(string) bool) (analysis.ImageReport, error) {
	s, err := analysis.ParseImageSample(raw)
	if err != nil {
		return analysis.ImageReport{}, err
	}
	if approve == nil {
		return analysis.CheckImage(s), nil
	}
	host, _, _ := strings.Cut(s.Repository, "/")
	if s.Manifest != "" || host != "cr.yandex" && host != "ghcr.io" && host != "registry-1.docker.io" || !approve(s.Repository+"@"+s.CI) {
		return analysis.ImageReport{}, errors.New("registry read not approved or unsupported")
	}
	return readManifest(ctx, s, nil), nil
}

func readManifest(ctx context.Context, s analysis.ImageSample, tr http.RoundTripper) analysis.ImageReport {
	r := analysis.CheckImage(s)
	host, path, _ := strings.Cut(s.Repository, "/")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+host+"/v2/"+path+"/manifests/"+s.CI, nil)
	if err != nil {
		return r
	}
	req.Header.Set("Accept", "application/vnd.oci.image.index.v1+json, application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.docker.distribution.manifest.v2+json")
	client := http.Client{Transport: tr, Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	r.Registry = "unavailable"
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			r.Registry = "timeout"
		}
		return r
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 401:
		r.Registry = "unauthorized"
	case 403:
		r.Registry = "forbidden"
	case 404:
		r.Registry = "not_found"
	case 429:
		r.Registry = "rate_limited"
	case 200:
		if h := res.Header.Get("Docker-Content-Digest"); h != "" && h != s.CI {
			r.Registry = "digest_mismatch"
			return r
		}
		b, e := io.ReadAll(io.LimitReader(res.Body, limit+1))
		if e != nil || len(b) > limit {
			return r
		}
		s.Manifest = string(b)
		return analysis.CheckImage(s)
	}
	return r
}
