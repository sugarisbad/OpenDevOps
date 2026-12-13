package analysis

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestParseInventoryNativeLists(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want Inventory
	}{
		{`{"InstanceStatuses":[
			{"InstanceState":{"Name":"running"},"InstanceStatus":{"Status":"ok"},"SystemStatus":{"Status":"ok"}},
			{"InstanceState":{"Name":"stopped"},"SystemStatus":{"Status":"not-applicable"}},
			{"InstanceState":{"Name":"terminated"}},
			{"InstanceState":{"Name":"shutting-down"}},
			{"InstanceState":{"Name":"future"}}],"NextToken":""}`,
			Inventory{Provider: "aws", Total: 5, Running: 1, Stopped: 2, Transitional: 1, Unknown: 1}},
		{`[{"status":"RUNNING"},{"status":"TERMINATED"},{"status":"SUSPENDED"},
			{"status":"PROVISIONING"},{"status":"REPAIRING"},{"status":"FUTURE"}]`,
			Inventory{Provider: "gcp", Total: 6, Running: 1, Stopped: 2, Transitional: 2, Unknown: 1}},
		{`[{"powerState":"VM running","provisioningState":"Succeeded"},
			{"powerState":"VM stopped","provisioningState":"Succeeded"},
			{"powerState":"VM deallocated","provisioningState":"Succeeded"},
			{"powerState":"VM deallocating","provisioningState":"Succeeded"},
			{"powerState":"VM running","provisioningState":"Updating"},
			{"powerState":"VM future","provisioningState":"Succeeded"},
			{"powerState":"VM running","provisioningState":"Future"}]`,
			Inventory{Provider: "azure", Total: 7, Running: 1, Stopped: 2, Transitional: 2, Unknown: 2}},
		{`[{"status":"RUNNING"},{"status":"STOPPED"},{"status":"RESTARTING"},
			{"status":"ERROR"},{"status":"CRASHED"},{"status":"FUTURE"}]`,
			Inventory{Provider: "yandex", Total: 6, Running: 1, Stopped: 1, Transitional: 1, Failed: 2, Unknown: 1}},
		{`[{"Status":"ACTIVE"},{"Status":"SHUTOFF"},{"Status":"SHELVED_OFFLOADED"},
			{"Status":"BUILD"},{"Status":"ERROR"},{"Status":"UNKNOWN"}]`,
			Inventory{Provider: "selectel", Total: 6, Running: 1, Stopped: 2, Transitional: 1, Failed: 1, Unknown: 1}},
		{`[{"Status":"ACTIVE"},{"Status":"SUSPENDED"},{"Status":"PAUSED"},
			{"Status":"VERIFY_RESIZE"},{"Status":"ERROR"},{"Status":"FUTURE"}]`,
			Inventory{Provider: "vk", Total: 6, Running: 1, Stopped: 2, Transitional: 1, Failed: 1, Unknown: 1}},
	} {
		t.Run(tc.want.Provider, func(t *testing.T) {
			got, err := ParseInventory(tc.want.Provider, tc.raw)
			if err != nil || got != tc.want {
				t.Fatalf("got %+v, %v; want %+v", got, err, tc.want)
			}
		})
	}
}

func TestParseInventoryHealthOverrides(t *testing.T) {
	const aws = `{"InstanceStatuses":[
		{"InstanceState":{"Name":"running"},"InstanceStatus":{"Status":"impaired"},"SystemStatus":{"Status":"ok"}},
		{"InstanceState":{"Name":"running"},"SystemStatus":{"Status":"impaired"}},
		{"InstanceState":{"Name":"running"},"InstanceStatus":{"Status":"ok"},"SystemStatus":{"Status":"ok"},"AttachedEbsStatus":{"Status":"impaired"}},
		{"InstanceState":{"Name":"pending"},"SystemStatus":{"Status":"impaired"},"InstanceStatus":{"Status":"impaired"}}
	]}`
	const azure = `[
		{"provisioningState":"Failed","powerState":"VM running"},
		{"provisioningState":"Failed","powerState":"VM deallocated"},
		{"provisioningState":"Failed","powerState":null},
		{"provisioningState":"Failed"}
	]`
	for provider, raw := range map[string]string{"aws": aws, "azure": azure} {
		got, err := ParseInventory(provider, raw)
		if err != nil || got != (Inventory{Provider: provider, Total: 4, Failed: 4}) {
			t.Errorf("%s: expected four failures, got %+v, %v", provider, got, err)
		}
	}
}

func TestParseInventoryEC2InconclusiveChecks(t *testing.T) {
	const raw = `{"InstanceStatuses":[
		{"InstanceState":{"Name":"running"}},
		{"InstanceState":{"Name":"running"},"InstanceStatus":{"Status":"ok"}},
		{"InstanceState":{"Name":"running"},"SystemStatus":{"Status":"ok"}},
		{"InstanceState":{"Name":"running"},"InstanceStatus":{"Status":"insufficient-data"},"SystemStatus":{"Status":"ok"}},
		{"InstanceState":{"Name":"running"},"InstanceStatus":{"Status":"ok"},"SystemStatus":{"Status":"initializing"}},
		{"InstanceState":{"Name":"running"},"InstanceStatus":{"Status":"ok"},"SystemStatus":{"Status":"ok"},"AttachedEbsStatus":{"Status":"insufficient-data"}}
	]}`
	got, err := ParseInventory("aws", raw)
	if err != nil || got != (Inventory{Provider: "aws", Total: 6, Unknown: 6}) {
		t.Fatalf("unexpected EC2 check result: %+v, %v", got, err)
	}
}

func TestParseInventoryRejectsIncompleteResponses(t *testing.T) {
	for _, tc := range []struct{ provider, raw string }{
		{"AWS", `{"InstanceStatuses":[]}`},
		{"gcloud", `[]`},
		{"private", `[]`},
		{"aws", `[]`},
		{"aws", `{}`},
		{"aws", `{"InstanceStatuses":null}`},
		{"aws", `{"InstanceStatuses":[]} {}`},
		{"aws", `{"InstanceStatuses":[{"InstanceState":{"Name":"running"}}],"NextToken":"private"}`},
		{"aws", `{"NextToken":"private","NextToken":"","InstanceStatuses":[]}`},
		{"aws", `{"InstanceStatuses":[{"InstanceState":{"Name":"stopped"}}],"InstanceStatuses":[]}`},
		{"aws", `{"InstanceStatuses":[],"NextToken":true}`},
		{"aws", `{"InstanceStatuses":[],"Truncated":true}`},
		{"aws", `{"InstanceStatuses":[{"InstanceStatus":{"Status":"impaired"}}]}`},
		{"aws", `{"InstanceStatuses":[{"InstanceState":{"Name":"  "}}]}`},
		{"aws", `{"InstanceStatuses":[{"InstanceState":{"Name":"running"},"SystemStatus":{"Status":1}}]}`},
		{"gcp", ``},
		{"gcp", `null`},
		{"gcp", `{"items":[{"status":"RUNNING"}],"nextPageToken":"private"}`},
		{"gcp", `[{"status":"RUNNING"},null]`},
		{"gcp", `[{"status":"RUNNING"}] []`},
		{"gcp", `[{"status":"RUNNING"}`},
		{"gcp", `[{"status":false}]`},
		{"gcp", `[{"Status":"ACTIVE"}]`},
		{"azure", `[{"provisioningState":"Succeeded"}]`},
		{"azure", `[{"powerState":"VM running"}]`},
		{"azure", `[{"provisioningState":"Failed","powerState":{}}]`},
		{"yandex", `[{"status":null}]`},
		{"yandex", `[{"status":"\t "}]`},
		{"selectel", `[{"status":"RUNNING"}]`},
		{"selectel", `[{"Status":[]}]`},
		{"vk", `[{"Status":"ACTIVE"},{}]`},
		{"vk", `[{"Status":""}]`},
	} {
		got, err := ParseInventory(tc.provider, tc.raw)
		if err == nil || got != (Inventory{}) || strings.Contains(err.Error(), "private") {
			t.Errorf("unsafe result for %s %s: %+v, %v", tc.provider, tc.raw, got, err)
		}
	}
}

func TestParseInventoryRowLimit(t *testing.T) {
	for provider, row := range map[string]string{
		"aws": `{"InstanceState":{"Name":"pending"}}`,
		"gcp": `{"status":"STAGING"}`,
	} {
		for _, n := range []int{0, 100, 101} {
			raw := "[" + strings.TrimSuffix(strings.Repeat(row+",", n), ",") + "]"
			if provider == "aws" {
				raw = `{"InstanceStatuses":` + raw + `}`
			}
			got, err := ParseInventory(provider, raw)
			if n > 100 {
				if err == nil || got != (Inventory{}) {
					t.Errorf("%s accepted an oversized list: %+v, %v", provider, got, err)
				}
			} else if err != nil || got != (Inventory{Provider: provider, Total: n, Transitional: n}) {
				t.Errorf("%s, %d rows: %+v, %v", provider, n, got, err)
			}
		}
	}
}

func TestParseInventoryExcludesSensitiveData(t *testing.T) {
	const raw = `{"InstanceStatuses":[{"InstanceId":"private-id","AvailabilityZone":"private-zone",
		"InstanceState":{"Name":"private-state"},"SystemStatus":{"Status":"private-check"},
		"Events":[{"Description":"private-message"}]}]}`
	got, err := ParseInventory("aws", raw)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(got)
	if err != nil || string(data) != `{"provider":"aws","total":1,"running":0,"stopped":0,"transitional":0,"failed":0,"unknown":1}` {
		t.Fatalf("unexpected report: %s, %v", data, err)
	}
}
