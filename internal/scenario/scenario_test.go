package scenario

import (
	"math"
	"strings"
	"testing"

	"github.com/harshit3355/budgetproof/internal/gateway"
)

func TestCheckCleanRun(t *testing.T) {
	r := &Result{Cap: 0.1, RequestCost: 0.01, TrueSpend: 0.1, ReportedSpend: 0.09999999999999999, Admitted: 10, UpstreamServed: 10, BudgetRefused: 20}
	check(r)
	if len(r.Violations) != 0 || r.FalseRefusals != 0 {
		t.Fatalf("violations %v, false refusals %d", r.Violations, r.FalseRefusals)
	}
}

func TestCheckOverspend(t *testing.T) {
	r := &Result{Cap: 0.1, RequestCost: 0.01, TrueSpend: 0.3, ReportedSpend: 0.3, Admitted: 30, UpstreamServed: 30}
	check(r)
	if math.Abs(r.Overspend-0.2) > 1e-12 || len(r.Violations) != 1 || !strings.HasPrefix(r.Violations[0], "I1") {
		t.Fatalf("overspend %v, violations %v", r.Overspend, r.Violations)
	}
}

func TestCheckFalseRefusals(t *testing.T) {
	q := 0.24
	r := &Result{Cap: 0.2, RequestCost: 0.01, TrueSpend: 0.13, ReportedSpend: 0.13, Admitted: 13, UpstreamServed: 13, BudgetRefused: 6, MaxQuotedSpend: &q}
	check(r)
	// room for 7 more requests, 6 were refused: all 6 are false
	if r.FalseRefusals != 6 || len(r.Violations) != 1 || !strings.Contains(r.Violations[0], "1.85x") {
		t.Fatalf("false %d, violations %v", r.FalseRefusals, r.Violations)
	}
}

func TestCheckDriftAndExactlyOnce(t *testing.T) {
	r := &Result{Cap: 1, RequestCost: 0.01, TrueSpend: 0.1, ReportedSpend: 0.2, Admitted: 10, UpstreamServed: 9}
	check(r)
	if len(r.Violations) != 2 || !strings.HasPrefix(r.Violations[0], "I3") || !strings.HasPrefix(r.Violations[1], "I4") {
		t.Fatalf("violations %v", r.Violations)
	}
	// 3 requests got no response: up to 3 extra served is fine, 4 is not
	for served, want := range map[int]int{19: 0, 20: 1} {
		r := &Result{Cap: 1, RequestCost: 0.01, TrueSpend: float64(served) * 0.01, ReportedSpend: float64(served) * 0.01, Admitted: 16, Unknown: 3, UpstreamServed: served}
		if check(r); len(r.Violations) != want {
			t.Errorf("served %d: violations %v", served, r.Violations)
		}
	}
}

func TestTally(t *testing.T) {
	r := &Result{}
	tally(r, []gateway.Outcome{{Status: 200}, {Status: 400, Budget: true, CurrentCost: 0.3}, {Status: 400, Budget: true, CurrentCost: math.NaN()}, {Err: "timeout"}})
	if r.Sent != 4 || r.Admitted != 1 || r.BudgetRefused != 2 || r.OtherErrors != 1 || r.Unknown != 1 || *r.MaxQuotedSpend != 0.3 {
		t.Fatalf("%+v", r)
	}
}

func TestSelect(t *testing.T) {
	s, err := Select("burst, sanity")
	if err != nil || len(s) != 2 || s[0].Name != "burst" {
		t.Fatalf("%v %v", s, err)
	}
	if _, err := Select("nope"); err == nil {
		t.Fatal("unknown scenario accepted")
	}
}
