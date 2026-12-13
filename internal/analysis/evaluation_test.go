package analysis

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

func TestEvaluation(t *testing.T) {
	raw, err := os.ReadFile("../../evaluations/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name, Input string
		Patch       bool
		Want        []string
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("empty evaluation set")
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			var findings []Finding
			if c.Patch {
				var err error
				findings, err = Review(c.Input)
				if err != nil {
					t.Fatal(err)
				}
			} else {
				findings = Diagnose(c.Input, false)
			}
			var got []string
			for _, f := range findings {
				got = append(got, f.ID)
			}
			if !slices.Equal(got, c.Want) {
				t.Fatalf("got %v; want %v", got, c.Want)
			}
		})
	}
}
