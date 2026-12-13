package analysis

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

func telemetryResponse(kind, rows string) string {
	if kind == "grafana" {
		return rows
	}
	result := map[string]string{"prometheus": "matrix", "loki": "streams"}[kind]
	return `{"status":"success","data":{"resultType":"` + result + `","result":` + rows + `}}`
}

func TestParseTelemetryOutage(t *testing.T) {
	start, end := time.Unix(100, 0), time.Unix(160, 0)
	for _, tc := range []struct {
		kind, rows   string
		limit, count int
		signals      map[string]int
	}{
		{"prometheus", `[
			{"metric":{"namespace":"dev","pod":"api-0","__name__":"up"},"values":[[160,"0"],[100,"1"],[161,"1"]]},
			{"metric":{"namespace":"dev","pod":"api-0"},"values":[[100,"0"]]},
			{"metric":{"namespace":"dev","pod":"db.1"},"values":[[159.000000001,"0"],[159,"1"]]},
			{"metric":{"namespace":"dev","pod":"recovered"},"values":[[150,"1"],[120,"0"]]},
			{"metric":{"namespace":"dev","pod":"stale"},"values":[[99.999,"0"],[160.001,"0"]]},
			{"metric":{"namespace":"prod","pod":"api-0"},"values":[[130,"0"]]},
			{"metric":{"namespace":"dev","pod":"invalid..pod"},"values":[[130,"0"]]},
			{"metric":{"namespace":"dev","pod":"other","__name__":"unrelated"},"values":[[130,"0"]]}
		]`, 8, 4, map[string]int{"api-0": 2, "db.1": 1}},
		{"loki", `[
			{"stream":{"namespace":"dev","pod":"api-0"},"values":[
				["99999999999","fatal"],["100000000000","ERROR: panic!"],
				["130000000000","healthy",{"level":"ERROR"}],
				["160000000000","FaTaL",{"trace":"private"}],["160000000001","panic"]]},
			{"stream":{"namespace":"dev","pod":"api-0"},"values":[["123000000000","pAnIc: crashed"]]},
			{"stream":{"namespace":"dev","pod":"-bad"},"values":[["125000000000","error"]]},
			{"stream":{"namespace":"prod","pod":"api-0"},"values":[["125000000000","fatal"]]}
		]`, 8, 3, map[string]int{"api-0": 3}},
		{"grafana", `[
			{"time":100000,"tags":["namespace:dev","pod:api-0","pod:api-0"]},
			{"time":110000,"tags":["deploy","namespace:dev"]},
			{"time":160000,"tags":["pod:api-0","namespace:dev"]},
			{"time":99999,"tags":["namespace:dev"]},
			{"time":160001,"tags":["namespace:dev"]},
			{"time":120000,"tags":["namespace:devops","pod:api-0"]},
			{"time":120000,"tags":["namespace:prod","namespace:dev"]},
			{"time":120000,"tags":["namespace:dev","pod:a","pod:b"]},
			{"time":120000,"tags":["namespace:dev","pod:bad_name"]},
			{"time":120000,"tags":["pod:api-0"]}
		]`, 10, 3, map[string]int{"api-0": 2}},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			got, err := ParseTelemetry(tc.kind, telemetryResponse(tc.kind, tc.rows), "dev", start, end, tc.limit)
			want := Telemetry{Kind: tc.kind, Count: tc.count, AffectedPods: len(tc.signals), AtLimit: true, Signals: tc.signals}
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("got %+v, %v; want %+v", got, err, want)
			}
		})
	}
}

func TestParseTelemetryEmpty(t *testing.T) {
	for _, kind := range []string{"prometheus", "loki", "grafana"} {
		got, err := ParseTelemetry(kind, telemetryResponse(kind, "[]"), "dev", time.Unix(0, 0), time.Unix(1, 0), 1)
		if err != nil || !reflect.DeepEqual(got, Telemetry{Kind: kind, Signals: map[string]int{}}) {
			t.Fatalf("%s: %+v, %v", kind, got, err)
		}
	}
}

func TestParseTelemetryRedaction(t *testing.T) {
	raw := telemetryResponse("loki", `[{"stream":{"namespace":"private","pod":"private-pod"},
		"values":[["1710000000000000001","ERROR secret",{"token":"secret"}]]}]`)
	at := time.Unix(1710000000, 1)
	got, err := ParseTelemetry("loki", raw, "private", at, at, 2)
	if err != nil || got.Signals["private-pod"] != 1 {
		t.Fatalf("%+v, %v", got, err)
	}
	encoded, err := json.Marshal(got)
	if err != nil || string(encoded) != `{"kind":"loki","count":1,"affected_pods":1,"at_limit":false}` {
		t.Fatalf("unexpected report: %s, %v", encoded, err)
	}
}

func TestParseTelemetryInvalid(t *testing.T) {
	start, end := time.Unix(100, 0), time.Unix(160, 0)
	for _, tc := range []struct{ kind, raw string }{
		{"private", `{}`},
		{"loki", `{"status":"error","error":"private"}`},
		{"loki", `{"status":"success","complete":false,"data":{"resultType":"streams","result":[]}}`},
		{"loki", `{"status":"success","data":{"resultType":"streams"}}`},
		{"loki", telemetryResponse("loki", `null`)},
		{"loki", telemetryResponse("prometheus", `[]`)},
		{"loki", telemetryResponse("loki", `[{"stream":{},"values":null}]`)},
		{"loki", telemetryResponse("loki", `[{"values":[]}]`)},
		{"loki", telemetryResponse("loki", `[{"stream":{"namespace":"prod"},"values":[["private","error"]]}]`)},
		{"loki", telemetryResponse("loki", `[{"stream":{},"values":[[123,"error"]]}]`)},
		{"loki", telemetryResponse("loki", `[{"stream":{},"values":[["123",null]]}]`)},
		{"loki", telemetryResponse("loki", `[{"stream":{},"values":[["123","private",42]]}]`)},
		{"prometheus", `{"status":"success","warnings":["private"],"data":{"resultType":"matrix","result":[]}}`},
		{"prometheus", `{"status":"success","data":{"resultType":"matrix","result":[],"isPartial":true}}`},
		{"prometheus", telemetryResponse("prometheus", `[{"metric":{}}]`)},
		{"prometheus", telemetryResponse("prometheus", `[{"metric":{},"values":[["100","0"]]}]`)},
		{"prometheus", telemetryResponse("prometheus", `[{"metric":{},"values":[[100,"NaN"]]}]`)},
		{"prometheus", telemetryResponse("prometheus", `[{"metric":{},"values":[[100,"0",1]]}]`)},
		{"prometheus", telemetryResponse("prometheus", `[{"metric":{},"values":[[100,"0"],[100,"1"]]}]`)},
		{"prometheus", telemetryResponse("prometheus", `[{"metric":{"namespace":"dev","pod":"a"},"values":[[100,"0"]]},
			{"metric":{"namespace":"prod"},"values":[[99,0]]}]`)},
		{"grafana", `null`},
		{"grafana", `[] []`},
		{"grafana", `[{"time":100000}]`},
		{"grafana", `[{"tags":["namespace:dev"]}]`},
		{"grafana", `[{"time":"private","tags":[]}]`},
		{"grafana", `[{"time":100000,"tags":[null]}]`},
	} {
		got, err := ParseTelemetry(tc.kind, tc.raw, "dev", start, end, 3)
		if err == nil || strings.Contains(err.Error(), "private") || !reflect.DeepEqual(got, Telemetry{}) {
			t.Errorf("invalid %s input %s: %+v, %v", tc.kind, tc.raw, got, err)
		}
	}
}

func TestParseTelemetryLimits(t *testing.T) {
	start, end := time.Unix(100, 0), time.Unix(160, 0)
	for _, tc := range []struct {
		kind, rows string
		limit      int
	}{
		{"prometheus", `[{"metric":{},"values":[]},{"metric":{},"values":[]}]`, 1},
		{"loki", `[{"stream":{},"values":[]},{"stream":{},"values":[]}]`, 1},
		{"loki", `[{"stream":{"namespace":"prod","pod":"api"},"values":[["1","ok"],["2","ok"]]},
			{"stream":{},"values":[["3","ok"]]}]`, 2},
		{"grafana", `[{"time":0,"tags":[]},{"time":1,"tags":["namespace:prod"]}]`, 1},
	} {
		if _, err := ParseTelemetry(tc.kind, telemetryResponse(tc.kind, tc.rows), "dev", start, end, tc.limit); err == nil {
			t.Errorf("accepted oversized %s input %s", tc.kind, tc.rows)
		}
	}
	var samples []string
	for i := 100; i <= 161; i++ {
		samples = append(samples, fmt.Sprintf(`[%d,"0"]`, i))
	}
	for _, n := range []int{61, 62} {
		rows := `[{"metric":{"namespace":"dev","pod":"api"},"values":[` + strings.Join(samples[:n], ",") + `]}]`
		got, err := ParseTelemetry("prometheus", telemetryResponse("prometheus", rows), "dev", start, end, 2)
		if n == 61 && (err != nil || got.Count != 1 || got.AtLimit) || n == 62 && err == nil {
			t.Errorf("%d samples: %+v, %v", n, got, err)
		}
	}
}
