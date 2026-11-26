package gateway

import (
	"math"
	"testing"
)

func TestClassify(t *testing.T) {
	for _, c := range []struct {
		status int
		body   string
		budget bool
		cost   float64
	}{
		{400, `{"error":{"message":"Budget has been exceeded! Key=sk-x Current cost: 51.0512, Max budget: 50.0","type":"budget_exceeded"}}`, true, 51.0512},
		{429, `{"error":{"message":"Budget has been exceeded! Current cost: 0.24000000000000002, Max budget: 0.2","code":"429"}}`, true, 0.24000000000000002},
		{401, `{"detail":"Authentication Error, ExceededTokenBudget: Current spend for token: 7.2e-05; Max Budget for Token: 2e-07"}`, true, 7.2e-05},
		{400, `{"error":{"message":"ExceededBudget: User=u over budget. Spend=0.0009, Budget=0.0001"}}`, true, 0.0009},
		{429, `{"error":{"message":"Rate limit reached for rpm"}}`, false, math.NaN()},
		{503, `{"detail":{"error":"Budget enforcement unavailable: current spend could not be verified against Redis or the database, and an authoritative budget balance is required, so the request was rejected to avoid exceeding the configured budget. Retry shortly."}}`, false, math.NaN()},
		{500, `internal error`, false, math.NaN()},
	} {
		b, v := Classify(c.status, []byte(c.body))
		if b != c.budget || (!math.IsNaN(c.cost) && v != c.cost) || (math.IsNaN(c.cost) && !math.IsNaN(v)) {
			t.Errorf("Classify(%d, %s) = %v, %v; want %v, %v", c.status, c.body, b, v, c.budget, c.cost)
		}
	}
}
