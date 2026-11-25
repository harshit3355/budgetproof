// Command budgetproof checks that an LLM gateway's spend caps hold. It drives
// scenarios at budgeted LiteLLM keys, compares the gateway's view with the
// fake upstream's ledger of what was actually served, and writes a JSON report
// and a Markdown matrix. It exits 1 when any invariant broke.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/harshit3355/budgetproof/internal/faults"
	"github.com/harshit3355/budgetproof/internal/gateway"
	"github.com/harshit3355/budgetproof/internal/report"
	"github.com/harshit3355/budgetproof/internal/scenario"
)

func env(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

func usage() {
	fmt.Fprintf(os.Stderr, "usage: budgetproof run [flags]   (budgetproof run -h for flags)\n\nscenarios:\n")
	for _, s := range scenario.All {
		fmt.Fprintf(os.Stderr, "  %-10s %s\n", s.Name, s.Desc)
	}
}

func main() {
	if len(os.Args) < 2 || os.Args[1] != "run" {
		usage()
		os.Exit(2)
	}
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	gw := fs.String("gateway", env("BP_GATEWAY", "http://litellm:4000"), "LiteLLM proxy base URL")
	master := fs.String("master", env("BP_MASTER_KEY", ""), "LiteLLM master key (or BP_MASTER_KEY)")
	upstream := fs.String("upstream", env("BP_UPSTREAM", "http://fake:8080"), "fake upstream base URL")
	model := fs.String("model", "bp-model", "model name configured in the gateway")
	price := fs.Float64("price", 0.00001, "USD per completion token, as configured in the gateway")
	tokens := fs.Int("tokens", 1000, "completion tokens per request")
	redis := fs.String("redis", env("BP_REDIS", ""), "Redis address the gateway uses (host:port); empty skips scenarios that need it")
	toxi := fs.String("toxiproxy", env("BP_TOXIPROXY", ""), "Toxiproxy API URL; empty skips scenarios that need it")
	dbProxy := fs.String("db-proxy", "postgres", "Toxiproxy proxy name in front of Postgres")
	names := fs.String("scenarios", "all", "comma-separated scenarios, or all")
	repeats := fs.Int("repeats", 5, "repeats per scenario")
	label := fs.String("label", env("BP_LABEL", "unlabelled"), "name for this run, e.g. litellm-v1.111.0")
	out := fs.String("out", "", "output prefix; writes <out>.json and <out>.md (default reports/<label>)")
	settle := fs.Duration("settle", 90*time.Second, "longest wait for recorded spend to settle")
	ready := fs.Duration("ready-timeout", 10*time.Minute, "longest wait for the gateway to come up")
	_ = fs.Parse(os.Args[2:])
	if *master == "" {
		fmt.Fprintln(os.Stderr, "error: -master or BP_MASTER_KEY is required")
		os.Exit(2)
	}
	if *out == "" {
		*out = filepath.Join("reports", *label)
	}
	scs, err := scenario.Select(*names)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	logf := func(format string, a ...any) {
		fmt.Fprintf(os.Stderr, time.Now().Format("15:04:05")+" "+format+"\n", a...)
	}
	e := &scenario.Env{GW: gateway.New(*gw, *master), Upstream: *upstream, Model: *model, Price: *price, Tokens: *tokens,
		DBProxy: *dbProxy, Settle: *settle, Logf: logf}
	if *redis != "" {
		e.Redis = &faults.Redis{Addr: *redis}
	}
	if *toxi != "" {
		e.Toxi = faults.NewToxiproxy(*toxi)
	}
	rctx, cancel := context.WithTimeout(ctx, *ready)
	err = e.GW.Ready(rctx)
	cancel()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	rep := report.Report{Meta: report.Meta{Label: *label, Image: env("BP_LITELLM_IMAGE", "unknown"), Config: env("BP_LITELLM_CONFIG", "unknown"),
		Started: time.Now().UTC(), Harness: version(), GoVersion: runtime.Version(), Price: *price, Tokens: *tokens, Repeats: *repeats}}
	broke := false
	for _, s := range scs {
		for i := 1; i <= *repeats; i++ {
			if ctx.Err() != nil {
				break
			}
			r := scenario.Execute(ctx, e, s, i)
			rep.Results = append(rep.Results, r)
			status := "ok"
			switch {
			case r.Failed != "":
				status = "could not run: " + r.Failed
			case len(r.Violations) > 0:
				status = strings.Join(r.Violations, "; ")
				broke = true
			}
			logf("%s #%d: admitted %d, refused %d, true $%.4f, recorded $%.4f, cap $%.4f: %s",
				s.Name, i, r.Admitted, r.BudgetRefused, r.TrueSpend, r.ReportedSpend, r.Cap, status)
		}
	}
	rep.Meta.Finished = time.Now().UTC()
	rep.Summary = report.Summarize(rep.Results)
	if dir := filepath.Dir(*out); dir != "." {
		_ = os.MkdirAll(dir, 0o755)
	}
	if err := report.WriteFiles(*out, rep); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	logf("wrote %s.json and %s.md", *out, *out)
	if broke {
		os.Exit(1)
	}
}

func version() string {
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, s := range bi.Settings {
			if s.Key == "vcs.revision" && len(s.Value) >= 7 {
				return s.Value[:7]
			}
		}
		return bi.Main.Version
	}
	return "unknown"
}
