package taskapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestCompletePages(t *testing.T) {
	for _, mode := range []string{"ok", "duplicate", "gone", "rv", "loop", "truncated", "cap", "rate"} {
		count := 0
		rows := pages(func(path, kind string) (object, int) {
			count++
			if count == 2 && !strings.HasSuffix(path, "&continue=a%2Bb%26") {
				t.Error("unsafe continuation")
			}
			uid := strconv.Itoa(count)
			next, rv := "a+b&", "1"
			if count > 1 {
				next = ""
				switch mode {
				case "duplicate":
					uid = "1"
				case "gone":
					return nil, 410
				case "rate":
					return nil, 429
				case "rv":
					rv = "2"
				case "loop":
					next = "a+b&"
				case "cap":
					next = uid
				}
			}
			m := object{"resourceVersion": rv, "continue": next}
			if mode == "truncated" {
				m["remainingItemCount"] = json.Number("5")
			}
			return object{"metadata": m, "kind": "PodList", "items": []any{object{"metadata": object{"uid": uid}}}}, 200
		}, "/pods?limit=200", "Pod")
		if mode == "ok" && len(rows) != 2 || mode != "ok" && rows != nil || count > 8 {
			t.Fatal(mode, count)
		}
	}
}

func TestNodeIndex(t *testing.T) {
	child := "sha256:" + digest("child")
	entry := `{"mediaType":"application/vnd.oci.image.manifest.v1+json","platform":{"os":"linux","architecture":"amd64"},"digest":"` + child + `","size":5}`
	for _, entries := range []string{entry, entry + "," + entry, strings.Replace(entry, "amd64", "arm64", 1)} {
		raw := []byte(`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.index.v1+json","manifests":[` + entries + `]}`)
		pin := "sha256:" + digest(string(raw))
		if artifactKind(raw, pin) != "index" || artifactKind(raw, child) != "" {
			t.Fatal("wrong index")
		}
		if got := platformMatch(raw, "reg/app", pin, child, platform{"linux", "amd64"}); (got == "matched") != (entries == entry) {
			t.Fatal(got)
		}
		if platformMatch(raw, "reg/app", pin, child, platform{}) != "unknown" {
			t.Fatal("missing node")
		}
	}
	fake := func(path, kind string) (object, int) {
		return parseObject([]byte(`{"kind":"Node","metadata":{"name":"node","uid":"x","labels":{"kubernetes.io/os":"linux","kubernetes.io/arch":"arm64"}},"status":{"nodeInfo":{"operatingSystem":"linux","architecture":"amd64"}}}`)), 200
	}
	if nodePlatform(fake, "node", map[string]platform{}) != (platform{}) {
		t.Fatal("contradictory platform")
	}
}

func TestPrometheusWindows(t *testing.T) {
	w := Workload{Namespace: "demo", Name: "api"}
	mid := time.Unix(1000, 0).UTC()
	limit := 0.05
	for _, mode := range []string{"ok", "stale", "gap", "degraded", "reset", "wrong", "duplicate", "nan", "rate"} {
		srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			name, tail, _ := strings.Cut(q.Get("query"), "{")
			if r.Method != "GET" || r.URL.Path != "/api/v1/query" || q.Get("time") != "1006" || tail != `namespace="demo",deployment="api"}[12s]` {
				t.Error("scope")
			}
			if mode == "rate" {
				rw.WriteHeader(429)
				return
			}
			values := []any{}
			for i := 995; i <= 1006; i++ {
				if mode == "gap" && i >= 1000 && i < 1004 {
					continue
				}
				val := "0.01"
				if mode == "degraded" && i > 1000 {
					val = "0.3"
				}
				if name == "restarts" {
					val = strconv.Itoa(i)
					if mode == "reset" && i == 1002 {
						val = "1"
					}
				}
				if mode == "nan" {
					val = "NaN"
				}
				values = append(values, []any{i, val})
			}
			label := "demo"
			if mode == "wrong" {
				label = "other"
			}
			row := object{"metric": object{"__name__": name, "namespace": label, "deployment": "api"}, "values": values}
			series := []object{row}
			if mode == "duplicate" {
				series = append(series, row)
			}
			json.NewEncoder(rw).Encode(object{"status": "success", "data": object{"resultType": "matrix", "result": series}})
		}))
		port, _ := strconv.Atoi(strings.TrimPrefix(srv.URL, "http://127.0.0.1:"))
		policy := TrendPolicy{Port: port, Rollout: mid, WindowSeconds: 6, MaxGapSeconds: 2, ErrorRatio: "errors", LatencySeconds: "latency", RestartCounter: "restarts", MaxErrorIncrease: &limit}
		now := mid.Add(7 * time.Second)
		if mode == "stale" {
			now = mid.Add(time.Hour)
		}
		data, reason := trend(t.Context(), srv.Client(), w, policy, now)
		srv.Close()
		switch mode {
		case "ok":
			if reason != "" || data.Restarts.Delta != 6 {
				t.Fatal(mode, reason)
			}
		case "degraded":
			if reason != "trend_degraded" {
				t.Fatal(mode, reason)
			}
		default:
			if reason == "" || data != nil {
				t.Fatal(fmt.Sprint("accepted ", mode))
			}
		}
	}
}
