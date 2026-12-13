package main

import (
	"bufio"
	"context"
	"strings"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/advisor"
	"github.com/sugarisbad/OpenDevOps/v2/internal/planner"
)

func TestChatTerraformDestroyGuidance(t *testing.T) {
	for _, tc := range []struct {
		request string
		agent   bool
	}{
		{"Удали кластер в Selectel", false},
		{"Destroy a cluster in AWS", false},
		{"Remove the Azure cluster named untrusted-target", true},
		{"/agent Delete a cluster in GCP", false},
	} {
		var out, prompts strings.Builder
		c := chat{reader: bufio.NewReader(strings.NewReader("\n")), out: &out, prompts: &prompts, agent: tc.agent}
		c.complete = func(context.Context, string, string) (*advisor.Advice, error) {
			t.Fatal("sent teardown request to model")
			return nil, nil
		}
		c.decide = func(context.Context, string, []planner.Kind, bool) (advisor.Decision, error) {
			t.Fatal("sent teardown request to agent")
			return advisor.Decision{}, nil
		}
		if err := c.turn(t.Context(), tc.request); err != nil || prompts.Len() != 0 {
			t.Fatal(tc.request, err, prompts.String())
		}
		text := out.String()
		if !strings.Contains(text, "separate Terraform destroy plan") || !strings.Contains(text, "terraform plan -destroy -out=destroy.tfplan") ||
			!strings.Contains(text, "terraform show destroy.tfplan") || strings.Contains(text, "untrusted-target") || strings.Contains(text, "terraform apply") {
			t.Fatal(tc.request, text)
		}
	}
}
