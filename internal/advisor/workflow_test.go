package advisor

import (
	"context"
	"testing"
)

func TestWorkflowSelection(t *testing.T) {
	for _, args := range []string{
		`{"name":"provision","folder":"other"}`, `{"name":"destroy","approved":true}`,
		`{"name":"platform","image":"other"}`, `{"name":"platform","replicas":2}`,
		`{"name":"delivery","output":"/tmp"}`, `{"name":"rollout","to":"image"}`,
		`{"name":"observe","telegram_chat_id":42}`, `{"name":"ops","node":"worker"}`,
		`{"name":"infra","cloud":"aws"}`, `{"name":"infra","workers":4}`,
		`{"name":"verify-cluster","context":"prod"}`,
	} {
		var d Decision
		if err := d.parseCall("start_workflow", args, true); err == nil || d.Workflow != "" {
			t.Fatal("model supplied infrastructure parameters", args)
		}
	}
	const call = `{"type":"function_call","name":"start_workflow","arguments":"{\"name\":\"scale\"}"}`
	decode := func(items string, first bool) (Decision, error) {
		return decodeOpenAIDecision([]byte(`{"status":"completed","output":[`+items+`]}`), false, first)
	}
	if d, err := decode(call, true); err != nil || d.Workflow != "scale" {
		t.Fatal(d, err)
	}
	if _, err := decode(call, false); err == nil {
		t.Fatal("workflow after observations")
	}
	for _, items := range []string{call + "," + call, call + "," + openAIInspectCall, openAITextMessage + "," + call, call + "," + openAITextMessage} {
		if _, err := decode(items, true); err == nil {
			t.Fatal("mixed workflow", items)
		}
	}
	for _, args := range []string{`{"name":"scale","to":3}`, `{"name":"fix","name":"scale"}`, `{"name":"scale --run"}`, `{"name":"shell"}`, `{"Name":"fix"}`, `{"name":"scale"}{}`, `{"name":null}`} {
		var d Decision
		if err := d.parseCall("start_workflow", args, true); err == nil || d.Workflow != "" {
			t.Fatal(args)
		}
	}
	for _, s := range []string{`["workflow:scale"]`, `["workflow:scale","git"]`, `["workflow:fix --publish"]`, `["workflow:unknown"]`, `["workflow:scale",null]`} {
		complete := Complete(func(context.Context, string, string) (*Advice, error) { return &Advice{Text: s}, nil })
		d, err := complete.Route(t.Context(), "Restore the desired count")
		if (err == nil) != (s == `["workflow:scale"]`) || (err == nil && d.Workflow != "scale") {
			t.Fatal(s, d, err)
		}
	}
}
