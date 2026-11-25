// Package report turns scenario results into a JSON file and a Markdown matrix.
package report

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/harshit3355/budgetproof/internal/scenario"
)

// Meta records what was tested and how.
type Meta struct {
	Label     string    `json:"label"`
	Image     string    `json:"litellm_image"`
	Config    string    `json:"litellm_config"`
	Started   time.Time `json:"started"`
	Finished  time.Time `json:"finished"`
	Harness   string    `json:"harness_version"`
	GoVersion string    `json:"go_version"`
	Price     float64   `json:"price_per_completion_token_usd"`
	Tokens    int       `json:"completion_tokens_per_request"`
	Repeats   int       `json:"repeats"`
}

// Summary aggregates the repeats of one scenario.
type Summary struct {
	Scenario        string  `json:"scenario"`
	Desc            string  `json:"description"`
	Repeats         int     `json:"repeats"`
	Failed          int     `json:"failed"`
	WithViolation   int     `json:"repeats_with_violation"`
	MeanAdmitted    float64 `json:"mean_admitted"`
	MeanRefused     float64 `json:"mean_budget_refused"`
	OtherErrors     int     `json:"other_errors"`
	MaxOverspend    float64 `json:"max_overspend_usd"`
	MaxOverspendPct float64 `json:"max_overspend_pct_of_cap"`
	FalseRefusals   int     `json:"false_refusals"`
	MaxAbsDrift     float64 `json:"max_abs_drift_usd"`
	MaxQuotedRatio  float64 `json:"max_quoted_to_true_ratio,omitempty"`
	I1              int     `json:"i1_overspend"`
	I2              int     `json:"i2_false_refusal"`
	I3              int     `json:"i3_drift"`
	I4              int     `json:"i4_exactly_once"`
}

// Report is the whole output.
type Report struct {
	Meta    Meta               `json:"meta"`
	Summary []Summary          `json:"summary"`
	Results []*scenario.Result `json:"results"`
}

// Summarize aggregates results by scenario, in scenario.All order.
func Summarize(results []*scenario.Result) []Summary {
	by := map[string][]*scenario.Result{}
	for _, r := range results {
		by[r.Scenario] = append(by[r.Scenario], r)
	}
	var out []Summary
	for _, s := range scenario.All {
		rs := by[s.Name]
		if len(rs) == 0 {
			continue
		}
		sm := Summary{Scenario: s.Name, Desc: s.Desc, Repeats: len(rs)}
		ok := 0
		for _, r := range rs {
			if r.Failed != "" {
				sm.Failed++
				continue
			}
			ok++
			sm.MeanAdmitted += float64(r.Admitted)
			sm.MeanRefused += float64(r.BudgetRefused)
			sm.OtherErrors += r.OtherErrors
			sm.FalseRefusals += r.FalseRefusals
			if r.Overspend > sm.MaxOverspend {
				sm.MaxOverspend = r.Overspend
				sm.MaxOverspendPct = 100 * r.Overspend / r.Cap
			}
			sm.MaxAbsDrift = math.Max(sm.MaxAbsDrift, math.Abs(r.Drift))
			if r.MaxQuotedSpend != nil && r.TrueSpend > 0 {
				sm.MaxQuotedRatio = math.Max(sm.MaxQuotedRatio, *r.MaxQuotedSpend/r.TrueSpend)
			}
			if len(r.Violations) > 0 {
				sm.WithViolation++
			}
			for _, v := range r.Violations {
				switch {
				case strings.HasPrefix(v, "I1"):
					sm.I1++
				case strings.HasPrefix(v, "I2"):
					sm.I2++
				case strings.HasPrefix(v, "I3"):
					sm.I3++
				case strings.HasPrefix(v, "I4"):
					sm.I4++
				}
			}
		}
		if ok > 0 {
			sm.MeanAdmitted /= float64(ok)
			sm.MeanRefused /= float64(ok)
		}
		out = append(out, sm)
	}
	return out
}

// WriteFiles writes prefix.json and prefix.md.
func WriteFiles(prefix string, rep Report) error {
	b, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(prefix+".json", append(b, '\n'), 0o644); err != nil {
		return err
	}
	f, err := os.Create(prefix + ".md")
	if err != nil {
		return err
	}
	Markdown(f, rep)
	return f.Close()
}

func mark(n int) string {
	if n == 0 {
		return "pass"
	}
	return fmt.Sprintf("**FAIL %d**", n)
}

// Markdown writes the human-readable matrix.
func Markdown(w io.Writer, rep Report) {
	m := rep.Meta
	fmt.Fprintf(w, "# budgetproof: %s\n\n", m.Label)
	fmt.Fprintf(w, "- LiteLLM image: `%s`\n- config: `%s`\n- %d repeats per scenario; each request costs $%.4f (%d completion tokens x $%g)\n- run %s to %s, harness %s, %s\n\n",
		m.Image, m.Config, m.Repeats, float64(m.Tokens)*m.Price, m.Tokens, m.Price,
		m.Started.Format(time.RFC3339), m.Finished.Format(time.RFC3339), m.Harness, m.GoVersion)
	fmt.Fprintln(w, "Invariants: I1 no overspend, I2 no false budget refusal, I3 recorded spend equals true spend after settling, I4 every success served exactly once upstream. A cell counts the repeats that broke it.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "| scenario | repeats | admitted (mean) | budget refusals (mean) | false refusals (total) | max overspend | max drift | max quoted / true spend | I1 | I2 | I3 | I4 |")
	fmt.Fprintln(w, "|---|---:|---:|---:|---:|---:|---:|---:|---|---|---|---|")
	for _, s := range rep.Summary {
		quoted := "-"
		if s.MaxQuotedRatio > 0 {
			quoted = fmt.Sprintf("%.2fx", s.MaxQuotedRatio)
		}
		reps := fmt.Sprint(s.Repeats)
		if s.Failed > 0 {
			reps = fmt.Sprintf("%d (%d could not run)", s.Repeats, s.Failed)
		}
		fmt.Fprintf(w, "| %s | %s | %.1f | %.1f | %d | $%.4f (%.0f%% of cap) | $%.6f | %s | %s | %s | %s | %s |\n",
			s.Scenario, reps, s.MeanAdmitted, s.MeanRefused, s.FalseRefusals, s.MaxOverspend, s.MaxOverspendPct,
			s.MaxAbsDrift, quoted, mark(s.I1), mark(s.I2), mark(s.I3), mark(s.I4))
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "## Scenarios")
	fmt.Fprintln(w)
	for _, s := range rep.Summary {
		fmt.Fprintf(w, "- **%s**: %s\n", s.Scenario, s.Desc)
	}
	seen := map[string]int{}
	var notes []string
	for _, r := range rep.Results {
		for _, v := range r.Violations {
			seen[r.Scenario+": "+v]++
		}
		if r.Failed != "" {
			notes = append(notes, fmt.Sprintf("%s repeat %d could not run: %s", r.Scenario, r.Repeat, r.Failed))
		}
		for _, f := range r.Faults {
			notes = append(notes, fmt.Sprintf("%s repeat %d fault: %s", r.Scenario, r.Repeat, f))
		}
		for _, e := range r.ErrorSamples {
			notes = append(notes, fmt.Sprintf("%s repeat %d non-budget error: %s", r.Scenario, r.Repeat, e))
		}
	}
	if len(seen) > 0 {
		keys := make([]string, 0, len(seen))
		for k := range seen {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		fmt.Fprint(w, "\n## Violations\n\n")
		for _, k := range keys {
			fmt.Fprintf(w, "- %s (x%d)\n", k, seen[k])
		}
	}
	if len(notes) > 0 {
		fmt.Fprint(w, "\n## Faults, failures and other errors\n\n")
		for _, n := range notes {
			fmt.Fprintf(w, "- %s\n", n)
		}
	}
}
