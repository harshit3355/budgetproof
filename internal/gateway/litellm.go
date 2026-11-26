// Package gateway talks to the LiteLLM proxy under test: it creates budgeted
// virtual keys, reads their recorded spend and sends chat requests.
package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/harshit3355/budgetproof/internal/directive"
)

// Client is a LiteLLM proxy endpoint plus its master key.
type Client struct {
	Base   string
	Master string
	HTTP   *http.Client
}

// New returns a client with a 2-minute per-request timeout.
func New(base, master string) *Client {
	return &Client{Base: strings.TrimRight(base, "/"), Master: master, HTTP: &http.Client{Timeout: 2 * time.Minute}}
}

// Outcome is what one chat request got back.
type Outcome struct {
	Status      int       `json:"status"`
	Budget      bool      `json:"budget"`       // refused for budget
	CurrentCost float64   `json:"current_cost"` // spend the gateway quoted in a budget error; NaN when absent
	Body        string    `json:"body,omitempty"`
	Err         string    `json:"err,omitempty"` // transport error
	Start       time.Time `json:"start"`
	End         time.Time `json:"end"`
}

// OK reports a 2xx answer.
func (o Outcome) OK() bool { return o.Err == "" && o.Status >= 200 && o.Status < 300 }

func (c *Client) call(ctx context.Context, method, path, bearer string, in any) (int, []byte, error) {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return 0, nil, err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.Base+path, body)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+bearer)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	return resp.StatusCode, b, err
}

// Ready waits until the proxy answers its liveness probe and the master key works.
func (c *Client) Ready(ctx context.Context) error {
	for {
		st, _, err := c.call(ctx, http.MethodGet, "/health/liveliness", c.Master, nil)
		if err == nil && st == http.StatusOK {
			st, _, err = c.call(ctx, http.MethodGet, "/key/list", c.Master, nil)
			if err == nil && st == http.StatusOK {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("gateway not ready: %w (last status %d, err %v)", ctx.Err(), st, err)
		case <-time.After(2 * time.Second):
		}
	}
}

// NewKey creates a virtual key limited to model with the given max_budget in USD.
func (c *Client) NewKey(ctx context.Context, alias string, maxBudget float64, model string) (string, error) {
	st, b, err := c.call(ctx, http.MethodPost, "/key/generate", c.Master,
		map[string]any{"key_alias": alias, "max_budget": maxBudget, "models": []string{model}})
	if err != nil {
		return "", err
	}
	var out struct {
		Key string `json:"key"`
	}
	if st != http.StatusOK || json.Unmarshal(b, &out) != nil || out.Key == "" {
		return "", fmt.Errorf("key/generate: status %d: %s", st, trim(b))
	}
	return out.Key, nil
}

// Spend is the key's spend as /key/info reports it.
func (c *Client) Spend(ctx context.Context, key string) (float64, error) {
	st, b, err := c.call(ctx, http.MethodGet, "/key/info?key="+key, c.Master, nil)
	if err != nil {
		return 0, err
	}
	var out struct {
		Info struct {
			Spend *float64 `json:"spend"`
		} `json:"info"`
	}
	if st != http.StatusOK || json.Unmarshal(b, &out) != nil || out.Info.Spend == nil {
		return 0, fmt.Errorf("key/info: status %d: %s", st, trim(b))
	}
	return *out.Info.Spend, nil
}

// Chat sends one chat request carrying d, with max_tokens set to d.Completion
// so the gateway's pre-call estimate equals the request's real cost.
func (c *Client) Chat(ctx context.Context, key, model string, d directive.Directive) Outcome {
	o := Outcome{Start: time.Now(), CurrentCost: math.NaN()}
	st, b, err := c.call(ctx, http.MethodPost, "/chat/completions", key, map[string]any{
		"model":      model,
		"messages":   []map[string]string{{"role": "user", "content": d.String()}},
		"max_tokens": d.Completion,
	})
	o.End = time.Now()
	if err != nil {
		o.Err = err.Error()
		return o
	}
	o.Status = st
	if !o.OK() {
		o.Body = trim(b)
		o.Budget, o.CurrentCost = Classify(st, b)
	}
	return o
}

var costRes = []*regexp.Regexp{
	regexp.MustCompile(`(?i)current cost:\s*([0-9][0-9.eE+-]*)`),
	regexp.MustCompile(`(?i)current spend for token:\s*([0-9][0-9.eE+-]*)`),
	regexp.MustCompile(`(?i)spend[= ]+([0-9][0-9.eE+-]*)`),
}

// Classify reports whether an error answer is a budget refusal and, when the
// message quotes it, the spend the gateway believed the key had.
func Classify(status int, body []byte) (bool, float64) {
	s := string(body)
	l := strings.ToLower(s)
	// 4xx only: with fail_closed_budget_enforcement LiteLLM answers 503 "Budget
	// enforcement unavailable ... to avoid exceeding the configured budget" when it
	// can't read spend. That is an availability error, not a budget refusal.
	budget := status >= 400 && status < 500 && strings.Contains(l, "budget") && (strings.Contains(l, "exceed") || strings.Contains(l, "crossed"))
	if !budget {
		return false, math.NaN()
	}
	for _, re := range costRes {
		if m := re.FindStringSubmatch(s); m != nil {
			if v, err := strconv.ParseFloat(strings.TrimRight(m[1], ".,;"), 64); err == nil {
				return true, v
			}
		}
	}
	return true, math.NaN()
}

func trim(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 400 {
		s = s[:400] + "..."
	}
	return s
}
