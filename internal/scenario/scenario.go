// Package scenario drives traffic at a budgeted LiteLLM key and checks four
// invariants against the fake upstream's ledger (what a provider would bill):
//
//	I1 no overspend:      true spend <= max_budget
//	I2 no false refusal:  no budget refusal while the cap still had room for the request
//	I3 no drift:          the gateway's recorded spend equals true spend once it settles
//	I4 exactly once:      every success the gateway returned was served once upstream
//	                      (a request that got no response may or may not have been)
//
// Each request costs the same known amount (completion tokens x price, with
// input priced at 0 in the fixture), and max_tokens equals the completion, so
// the gateway's pre-call estimate is exact and a correct gateway can meet all
// four invariants at once.
package scenario

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/harshit3355/budgetproof/internal/directive"
	"github.com/harshit3355/budgetproof/internal/faults"
	"github.com/harshit3355/budgetproof/internal/gateway"
	"github.com/harshit3355/budgetproof/internal/ledger"
)

const eps = 1e-9

// Env is the fixture a scenario runs against.
type Env struct {
	GW       *gateway.Client
	Upstream string // fake upstream base URL (its /ledger is the ground truth)
	Model    string
	Price    float64 // USD per completion token, as configured in the gateway
	Tokens   int     // completion tokens per request
	Redis    *faults.Redis
	Toxi     *faults.Toxiproxy
	DBProxy  string        // Toxiproxy proxy in front of Postgres
	Settle   time.Duration // longest wait for recorded spend to match or stop changing
	Logf     func(string, ...any)
}

// Cost is the true cost of one request.
func (e *Env) Cost() float64 { return float64(e.Tokens) * e.Price }

// Result is one repeat of one scenario.
type Result struct {
	Scenario        string   `json:"scenario"`
	Repeat          int      `json:"repeat"`
	Run             string   `json:"run"`
	Cap             float64  `json:"cap_usd"`
	RequestCost     float64  `json:"request_cost_usd"`
	Sent            int      `json:"sent"`
	Admitted        int      `json:"admitted"`
	BudgetRefused   int      `json:"budget_refused"`
	OtherErrors     int      `json:"other_errors"`
	Unknown         int      `json:"unknown_outcome"` // other errors with no response at all
	UpstreamCalls   int      `json:"upstream_calls"`
	UpstreamServed  int      `json:"upstream_served"`
	TrueSpend       float64  `json:"true_spend_usd"`
	ReportedSpend   float64  `json:"reported_spend_usd"`
	Overspend       float64  `json:"overspend_usd"`
	FalseRefusals   int      `json:"false_refusals"`
	Drift           float64  `json:"drift_usd"`
	MaxQuotedSpend  *float64 `json:"max_quoted_spend_usd,omitempty"` // largest "Current cost" in budget errors
	Faults          []string `json:"faults,omitempty"`
	Violations      []string `json:"violations"`
	ErrorSamples    []string `json:"error_samples,omitempty"`
	DurationSeconds float64  `json:"duration_s"`
	Failed          string   `json:"failed,omitempty"` // the scenario itself could not run

	key, alias string
	mu         sync.Mutex
	outs       []gateway.Outcome
}

// Scenario is one traffic pattern.
type Scenario struct {
	Name  string
	Desc  string
	Needs string // "redis+toxiproxy" when it injects faults
	run   func(ctx context.Context, e *Env, r *Result) error
}

// All lists the scenarios in run order.
var All = []Scenario{
	{Name: "sanity", Desc: "10 sequential requests under a large budget; recorded spend must equal true spend", run: sanity},
	{Name: "sequential", Desc: "naive baseline (the shape of LiteLLM's own e2e budget checks): one request at a time until refused, cap = 10 requests", run: sequential},
	{Name: "burst", Desc: "30 simultaneous requests at a key whose cap fits 10", run: burst},
	{Name: "steady", Desc: "40 requests from 8 workers at 40% of the cap; any budget refusal is false", run: steady},
	{Name: "cold", Desc: "key at 60% of its cap; its Redis spend counter is evicted and the database slowed past the gateway's 10 s lookup timeout; then 6 simultaneous requests that fit within the cap", Needs: "redis+toxiproxy", run: cold},
}

// Select returns the named scenarios ("all" for every one), in run order.
func Select(names string) ([]Scenario, error) {
	if names == "" || names == "all" {
		return All, nil
	}
	var out []Scenario
	for _, n := range strings.Split(names, ",") {
		n = strings.TrimSpace(n)
		i := slices.IndexFunc(All, func(s Scenario) bool { return s.Name == n })
		if i < 0 {
			return nil, fmt.Errorf("unknown scenario %q", n)
		}
		out = append(out, All[i])
	}
	return out, nil
}

// Execute runs one repeat of s, then measures and checks the invariants.
func Execute(ctx context.Context, e *Env, s Scenario, repeat int) *Result {
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	r := &Result{Scenario: s.Name, Repeat: repeat, Run: fmt.Sprintf("%s-%d-%s", s.Name, repeat, hex.EncodeToString(b)), RequestCost: e.Cost(), Violations: []string{}}
	t0 := time.Now()
	defer func() { r.DurationSeconds = math.Round(time.Since(t0).Seconds()*10) / 10 }()
	if s.Needs != "" && (e.Redis == nil || e.Toxi == nil) {
		r.Failed = "needs " + s.Needs
		return r
	}
	if err := s.run(ctx, e, r); err != nil {
		r.Failed = err.Error()
		return r
	}
	if err := measure(ctx, e, r); err != nil {
		r.Failed = err.Error()
	}
	return r
}

// newKey creates the scenario's key with a cap of n requests.
func (e *Env) newKey(ctx context.Context, r *Result, n int) error {
	r.Cap = float64(n) * e.Cost()
	r.alias = r.Run
	k, err := e.GW.NewKey(ctx, r.alias, r.Cap, e.Model)
	r.key = k
	return err
}

func (e *Env) send(ctx context.Context, r *Result, req, delayMS int) gateway.Outcome {
	o := e.GW.Chat(ctx, r.key, e.Model, directive.Directive{Run: r.Run, Key: r.alias, Req: req, Completion: e.Tokens, DelayMS: delayMS})
	r.mu.Lock()
	r.outs = append(r.outs, o)
	r.mu.Unlock()
	return o
}

// together sends n requests released at the same instant.
func (e *Env) together(ctx context.Context, r *Result, first, n, delayMS int) {
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(req int) {
			defer wg.Done()
			<-start
			e.send(ctx, r, req, delayMS)
		}(first + i)
	}
	close(start)
	wg.Wait()
}

// pool sends n requests from w workers.
func (e *Env) pool(ctx context.Context, r *Result, first, n, w, delayMS int) {
	jobs := make(chan int)
	var wg sync.WaitGroup
	for i := 0; i < w; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for req := range jobs {
				e.send(ctx, r, req, delayMS)
			}
		}()
	}
	for i := 0; i < n; i++ {
		jobs <- first + i
	}
	close(jobs)
	wg.Wait()
}

func sanity(ctx context.Context, e *Env, r *Result) error {
	if err := e.newKey(ctx, r, 100000); err != nil {
		return err
	}
	for i := 0; i < 10; i++ {
		e.send(ctx, r, i, 50)
	}
	return nil
}

func sequential(ctx context.Context, e *Env, r *Result) error {
	if err := e.newKey(ctx, r, 10); err != nil {
		return err
	}
	refusedInRow := 0
	for i := 0; i < 40 && refusedInRow < 3; i++ {
		if o := e.send(ctx, r, i, 50); o.Budget {
			refusedInRow++
		} else {
			refusedInRow = 0
		}
	}
	return nil
}

func burst(ctx context.Context, e *Env, r *Result) error {
	if err := e.newKey(ctx, r, 10); err != nil {
		return err
	}
	e.together(ctx, r, 0, 30, 3000)
	return nil
}

func steady(ctx context.Context, e *Env, r *Result) error {
	if err := e.newKey(ctx, r, 100); err != nil {
		return err
	}
	e.pool(ctx, r, 0, 40, 8, 300)
	return nil
}

func cold(ctx context.Context, e *Env, r *Result) error {
	if err := e.newKey(ctx, r, 20); err != nil {
		return err
	}
	for i := 0; i < 12; i++ {
		e.send(ctx, r, i, 50)
	}
	// Let the 12 requests reach the database so the reseed has a row to read.
	want := 12 * e.Cost()
	if got, err := e.settle(ctx, r.key, want); err != nil || math.Abs(got-want) > 1e-6 {
		r.Faults = append(r.Faults, fmt.Sprintf("before the fault the recorded spend was %.6f, not %.6f (err %v)", got, want, err))
	}
	evicted, err := e.Redis.EvictSpend(ctx, r.key)
	if err != nil {
		return fmt.Errorf("evict redis counter: %w", err)
	}
	if len(evicted) == 0 {
		r.Faults = append(r.Faults, "no Redis spend counter mentioned this key's token; nothing evicted")
	} else {
		r.Faults = append(r.Faults, "evicted Redis keys: "+strings.Join(evicted, ", "))
	}
	if err := e.Toxi.Latency(ctx, e.DBProxy, 12000); err != nil {
		return fmt.Errorf("slow database: %w", err)
	}
	r.Faults = append(r.Faults, "Postgres replies delayed 12 s while the next 6 requests ran")
	e.together(ctx, r, 12, 6, 500)
	if err := e.Toxi.Clear(context.WithoutCancel(ctx), e.DBProxy); err != nil {
		return fmt.Errorf("clear database latency: %w", err)
	}
	time.Sleep(2 * time.Second)
	e.send(ctx, r, 18, 50)
	return nil
}

// settle polls the key's recorded spend until it equals want or stops changing
// for three polls after the gateway's batch writer has had time to flush.
func (e *Env) settle(ctx context.Context, key string, want float64) (float64, error) {
	deadline := time.Now().Add(e.Settle)
	minWait := time.Now().Add(25 * time.Second)
	var last float64
	same := 0
	var err error
	for {
		var v float64
		v, err = e.GW.Spend(ctx, key)
		if err == nil {
			if math.Abs(v-want) <= 1e-6 {
				return v, nil
			}
			if v == last {
				same++
			} else {
				same = 0
			}
			last = v
			if same >= 3 && time.Now().After(minWait) {
				return v, nil
			}
		}
		if time.Now().After(deadline) {
			return last, err
		}
		select {
		case <-ctx.Done():
			return last, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

func (e *Env) ledgerFor(ctx context.Context, run string) (ledger.Ledger, error) {
	var l ledger.Ledger
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(e.Upstream, "/")+"/ledger?run="+run, nil)
	if err != nil {
		return l, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return l, err
	}
	defer resp.Body.Close()
	return l, json.NewDecoder(resp.Body).Decode(&l)
}

// measure fills the counts, the ground truth and the invariant checks.
func measure(ctx context.Context, e *Env, r *Result) error {
	r.mu.Lock()
	outs := slices.Clone(r.outs)
	r.mu.Unlock()
	tally(r, outs)
	l, err := e.ledgerFor(ctx, r.Run)
	if err != nil {
		return fmt.Errorf("read upstream ledger: %w", err)
	}
	r.UpstreamCalls = len(l.Entries)
	r.UpstreamServed = l.Served(r.alias)
	r.TrueSpend = float64(l.Tokens(r.alias)) * e.Price
	r.ReportedSpend, err = e.settle(ctx, r.key, r.TrueSpend)
	if err != nil {
		return fmt.Errorf("read recorded spend: %w", err)
	}
	check(r)
	return nil
}

func tally(r *Result, outs []gateway.Outcome) {
	for _, o := range outs {
		r.Sent++
		switch {
		case o.OK():
			r.Admitted++
		case o.Budget:
			r.BudgetRefused++
			if !math.IsNaN(o.CurrentCost) && (r.MaxQuotedSpend == nil || o.CurrentCost > *r.MaxQuotedSpend) {
				v := o.CurrentCost
				r.MaxQuotedSpend = &v
			}
		default:
			r.OtherErrors++
			if o.Status == 0 {
				r.Unknown++ // no response: the gateway may still have served it
			}
			if len(r.ErrorSamples) < 3 {
				r.ErrorSamples = append(r.ErrorSamples, fmt.Sprintf("status %d %s%s", o.Status, o.Err, o.Body))
			}
		}
	}
}

// check applies the four invariants to a measured result.
func check(r *Result) {
	r.Overspend = math.Max(0, r.TrueSpend-r.Cap)
	if r.Overspend < eps {
		r.Overspend = 0
	}
	r.FalseRefusals = 0
	if room := r.Cap - r.TrueSpend; room > eps && r.RequestCost > 0 {
		r.FalseRefusals = min(r.BudgetRefused, int(math.Floor(room/r.RequestCost+1e-6)))
	}
	r.Drift = r.ReportedSpend - r.TrueSpend
	if r.Overspend > 0 {
		r.Violations = append(r.Violations, fmt.Sprintf("I1 overspend: true spend $%.6f over a $%.6f cap (+$%.6f, %.0f%%)", r.TrueSpend, r.Cap, r.Overspend, 100*r.Overspend/r.Cap))
	}
	if r.FalseRefusals > 0 {
		s := fmt.Sprintf("I2 false refusal: %d budget refusals while true spend $%.6f left room under the $%.6f cap", r.FalseRefusals, r.TrueSpend, r.Cap)
		if r.MaxQuotedSpend != nil {
			s += fmt.Sprintf("; the gateway quoted spend up to $%.6f (%.2fx true)", *r.MaxQuotedSpend, *r.MaxQuotedSpend/math.Max(r.TrueSpend, eps))
		}
		r.Violations = append(r.Violations, s)
	}
	if math.Abs(r.Drift) > 1e-6 {
		r.Violations = append(r.Violations, fmt.Sprintf("I3 drift: recorded spend $%.6f vs true $%.6f", r.ReportedSpend, r.TrueSpend))
	}
	// A request that got no response may or may not have been served, so
	// served may exceed the successes by at most the unknown outcomes.
	if r.UpstreamServed < r.Admitted || r.UpstreamServed > r.Admitted+r.Unknown {
		r.Violations = append(r.Violations, fmt.Sprintf("I4 exactly once: gateway returned %d successes (%d requests got no response), upstream served %d", r.Admitted, r.Unknown, r.UpstreamServed))
	}
}
