package analysis

// Infrastructure groups the summaries shared by direct commands and plans.
// Only static rule IDs and titles are eligible for the advisor's finding counts.
type Infrastructure struct {
	Terraform  *TerraformSummary `json:"terraform,omitempty"`
	OpenTofu   *TerraformSummary `json:"opentofu,omitempty"`
	Comparison *PlanComparison   `json:"comparison,omitempty"`
	Ansible    *AnsibleSummary   `json:"ansible,omitempty"`
	GitOps     []*GitOpsSummary  `json:"gitops,omitempty"`
}

func (s Infrastructure) Findings() []Finding {
	out := []Finding{}
	if s.Comparison != nil && s.Comparison.Different() {
		out = append(out, Finding{ID: "IAC001", Resource: "plan comparison", Issue: summaryTitles["IAC001"], Action: "Compare the selected workspace, state, inputs and provider versions before applying either plan."})
	}
	if a := s.Ansible; a != nil {
		if a.Failed > 0 {
			out = append(out, Finding{ID: "ANS001", Resource: "Ansible", Issue: summaryTitles["ANS001"], Action: "Inspect the failed tasks in the original check-mode report and verify module support for check mode."})
		}
		if a.Unreachable > 0 {
			out = append(out, Finding{ID: "ANS002", Resource: "Ansible", Issue: summaryTitles["ANS002"], Action: "Check the selected inventory and connectivity before relying on this report."})
		}
	}
	for _, workload := range s.GitOps {
		if !workload.Healthy {
			out = append(out, Finding{ID: "GITOPS001", Resource: workload.Kind + " " + workload.Namespace + "/" + workload.Name, Issue: summaryTitles["GITOPS001"], Action: "Check the controller's current conditions, observed generation and desired revision."})
		}
	}
	return out
}
