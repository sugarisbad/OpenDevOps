package analysis

import "testing"

func TestClusterIgnoresUnrelatedWarningsAndReleases(t *testing.T) {
	var c Cluster
	for kind, data := range map[string]string{
		"pods": `{"items":[{"metadata":{"namespace":"dev","uid":"new","name":"api","labels":{"app.kubernetes.io/instance":"web"}}}]}`,
		"events": `{"items":[
			{"type":"Warning","reason":"BackOff","involvedObject":{"kind":"Pod","namespace":"dev","name":"api","uid":"old"}},
			{"type":"Warning","reason":"FailedScheduling","involvedObject":{"kind":"Pod","namespace":"dev","name":"api","uid":"new"}}
		]}`,
		"releases": `[{"name":"web","namespace":"prod","revision":2,"status":"failed"}]`,
	} {
		if err := c.Add(kind, data); err != nil {
			t.Fatal(err)
		}
	}
	e, f := c.Correlate("dev")
	if len(e) != 1 || len(e[0].Warnings) != 1 || e[0].Release != "" || len(f) != 1 || f[0].ID != "POD004" {
		t.Fatalf("%+v %+v", e, f)
	}
}

func TestTerraformActions(t *testing.T) {
	s, err := Terraform(`{"format_version":"1.0","resource_changes":[
		{"change":{"actions":["delete","create"]}},
		{"change":{"actions":["create","delete"]}},
		{"change":{"actions":["read"]}}
	]}`)
	if err != nil || *s != (TerraformSummary{Replace: 2, Read: 1}) {
		t.Fatalf("%+v %v", s, err)
	}
	for _, input := range []string{`{}`, `{"format_version":"1.0","resource_changes":[{}]}`, `{"format_version":"1.0","resource_changes":[{"change":{"actions":["unsupported"]}}]}`} {
		if _, err := Terraform(input); err == nil {
			t.Fatal("accepted invalid plan")
		}
	}
}
