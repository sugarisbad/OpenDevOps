package source

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
)

var endpointLabel = regexp.MustCompile(`^[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)

func validEndpointHost(u *url.URL) bool {
	host := u.Hostname()
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.Is6() == strings.HasPrefix(u.Host, "[")
	}
	host = strings.TrimSuffix(host, ".")
	if len(host) > 253 || strings.Trim(host, "0123456789.") == "" || strings.HasPrefix(u.Host, "[") {
		return false
	}
	for label := range strings.SplitSeq(host, ".") {
		if !endpointLabel.MatchString(label) {
			return false
		}
	}
	return true
}

// ValidateEndpoint checks a telemetry origin without resolving its host.
func ValidateEndpoint(base string) error {
	u, err := url.Parse(base)
	// Check the original delimiters too: parsing can discard an empty fragment.
	if err != nil || strings.ContainsAny(base, "?#%") || u.User != nil ||
		(u.Path != "" && u.Path != "/") || !validEndpointHost(u) {
		return errors.New("expected a telemetry origin without credentials, path, query or fragment")
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "::1")) {
		return errors.New("telemetry requires HTTPS except on 127.0.0.1 or [::1]")
	}
	if u.Port() != "" || strings.HasSuffix(u.Host, ":") {
		if port, err := strconv.ParseUint(u.Port(), 10, 16); err != nil || port == 0 {
			return errors.New("expected a telemetry port from 1 to 65535")
		}
	}
	return nil
}

const telemetryTimeout = 10 * time.Second

// Direct RoundTrip skips redirects and environment proxies. Use a fresh
// connection for each request so a stale connection cannot trigger a retry.
var telemetryTransport = &http.Transport{
	DialContext:            (&net.Dialer{Timeout: telemetryTimeout}).DialContext,
	TLSHandshakeTimeout:    telemetryTimeout,
	DisableKeepAlives:      true,
	MaxResponseHeaderBytes: 64 << 10,
}

// Telemetry fetches one bounded, namespace-scoped response for a confirmed check.
func Telemetry(ctx context.Context, kind, base, namespace string, start, end time.Time, maxResults int) (string, error) {
	if err := ValidateEndpoint(base); err != nil {
		return "", err
	}
	if !ValidNamespace(namespace) {
		return "", errors.New("invalid Kubernetes namespace")
	}
	if d := end.Sub(start); d < time.Minute || d > time.Hour || d%time.Minute != 0 {
		return "", errors.New("telemetry window must be 1 to 60 whole minutes")
	}
	if maxResults < 1 || maxResults > 100 {
		return "", errors.New("telemetry result limit must be 1 to 100")
	}

	var path string
	q := url.Values{"limit": {strconv.Itoa(maxResults)}}
	selector := `{namespace="` + namespace + `",pod!=""}`
	switch kind {
	case "alertmanager":
		path = "/api/v2/alerts"
		q = url.Values{"filter": {`namespace="` + namespace + `"`}}
	case "prometheus":
		path = "/api/v1/query_range"
		q.Set("query", "up"+selector)
		q.Set("step", "60")
		q.Set("start", strconv.FormatInt(start.Unix(), 10))
		q.Set("end", strconv.FormatInt(end.Unix(), 10))
	case "loki":
		path = "/loki/api/v1/query_range"
		q.Set("query", selector+` |~ "(?i)error|fatal|panic"`)
		q.Set("direction", "backward")
		q.Set("start", strconv.FormatInt(start.UnixNano(), 10))
		q.Set("end", strconv.FormatInt(end.UnixNano(), 10))
	case "grafana":
		path = "/api/annotations"
		q.Set("tags", "namespace:"+namespace)
		q.Set("matchAny", "false")
		q.Set("from", strconv.FormatInt(start.UnixMilli(), 10))
		q.Set("to", strconv.FormatInt(end.UnixMilli(), 10))
	default:
		return "", errors.New("unsupported telemetry check")
	}

	ctx, cancel := context.WithTimeout(ctx, telemetryTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(base, "/")+path+"?"+q.Encode(), nil)
	if err != nil {
		return "", errors.New("invalid telemetry request")
	}
	var token string
	if kind == "alertmanager" {
		if os.Getenv("OPENDEVOPS_ALERTMANAGER_TOKEN") != "" {
			if base != os.Getenv("OPENDEVOPS_ALERTMANAGER_URL") || !strings.HasPrefix(base, "https://") {
				return "", errors.New("invalid alertmanager credential scope")
			}
			token = os.Getenv("OPENDEVOPS_ALERTMANAGER_TOKEN")
		}
	} else {
		token, err = config.ServiceToken(kind, base)
	}
	if err != nil {
		return "", err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := telemetryTransport.RoundTrip(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", errors.New("cannot reach telemetry server")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("telemetry server returned HTTP %d", res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "", errors.New("cannot read telemetry response")
	}
	if len(data) > limit {
		return "", errors.New("telemetry response exceeds 2 MiB")
	}
	return string(data), nil
}
