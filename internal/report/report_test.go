package report

import (
	"bytes"
	"strings"
	"testing"

	"github.com/harshit3355/budgetproof/internal/scenario"
)

func TestSummarizeAndMarkdown(t *testing.T) {
	q := 0.24
	rs := []*scenario.Result{
		{Scenario: "burst", Repeat: 1, Cap: 0.1, TrueSpend: 0.12, Overspend: 0.02, Admitted: 12, BudgetRefused: 18, Violations: []string{"I1 overspend: x"}},
		{Scenario: "burst", Repeat: 2, Cap: 0.1, TrueSpend: 0.1, Admitted: 10, BudgetRefused: 20, Violations: []string{}},
		{Scenario: "cold", Repeat: 1, Cap: 0.2, TrueSpend: 0.13, FalseRefusals: 6, MaxQuotedSpend: &q, Violations: []string{"I2 false refusal: y"}},
		{Scenario: "cold", Repeat: 2, Failed: "needs redis+toxiproxy"},
	}
	s := Summarize(rs)
	if len(s) != 2 || s[0].Scenario != "burst" || s[0].I1 != 1 || s[0].MeanAdmitted != 11 || s[0].MaxOverspendPct < 19.9 {
		t.Fatalf("burst summary %+v", s[0])
	}
	if s[1].Failed != 1 || s[1].I2 != 1 || s[1].FalseRefusals != 6 || s[1].MaxQuotedRatio < 1.84 {
		t.Fatalf("cold summary %+v", s[1])
	}
	var b bytes.Buffer
	Markdown(&b, Report{Meta: Meta{Label: "test", Repeats: 2, Tokens: 1000, Price: 0.00001}, Summary: s, Results: rs})
	out := b.String()
	for _, want := range []string{"| burst | 2 |", "**FAIL 1**", "1.85x", "could not run: needs redis+toxiproxy"} {
		if !strings.Contains(out, want) {
			t.Errorf("markdown lacks %q:\n%s", want, out)
		}
	}
}
