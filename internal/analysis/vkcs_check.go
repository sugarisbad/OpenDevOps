package analysis

import (
	"encoding/json"
	"net/netip"
)

type VKReview struct {
	Plan         PlanRisk `json:"plan"`
	Clusters     int      `json:"clusters"`
	Public       int      `json:"public"`
	Unrestricted int      `json:"unrestricted"`
	Unknown      int      `json:"unknown"`
	Blocked      bool     `json:"blocked"`
}

func CheckVKPlan(b []byte) (VKReview, error) {
	plan, err := ReviewSavedPlan(b)
	var doc struct {
		Changes []struct {
			Type     string
			Provider string `json:"provider_name"`
			Change   struct {
				Actions []string
				After   *struct {
					Public *bool    `json:"public_ip"`
					CIDRs  []string `json:"loadbalancer_allowed_cidrs"`
				}
				Unknown map[string]json.RawMessage `json:"after_unknown"`
			}
		} `json:"resource_changes"`
	}
	if err != nil || json.Unmarshal(b, &doc) != nil {
		return VKReview{}, invalidEvidence
	}
	r := VKReview{Plan: plan}
	for _, v := range doc.Changes {
		if v.Type != "vkcs_kubernetes_cluster_v2" {
			continue
		}
		if v.Provider != "registry.terraform.io/vk-cs/vkcs" && v.Provider != "registry.opentofu.org/vk-cs/vkcs" {
			return VKReview{}, invalidEvidence
		}
		r.Clusters++
		a := v.Change.After
		u := v.Change.Unknown
		if a == nil || a.Public == nil || string(u["public_ip"]) == "true" {
			r.Unknown++
			continue
		}
		if !*a.Public {
			continue
		}
		r.Public++
		if value := string(u["loadbalancer_allowed_cidrs"]); value != "" && value != "false" && value != "[]" {
			r.Unknown++
			continue
		}
		if len(a.CIDRs) == 0 {
			r.Unrestricted++
			continue
		}
		for _, s := range a.CIDRs {
			p, e := netip.ParsePrefix(s)
			if e != nil {
				r.Unknown++
				break
			}
			if p.Bits() == 0 {
				r.Unrestricted++
				break
			}
		}
	}
	if r.Clusters == 0 {
		return VKReview{}, invalidEvidence
	}
	r.Blocked = r.Plan.Blocked || r.Unrestricted > 0 || r.Unknown > 0
	return r, nil
}
