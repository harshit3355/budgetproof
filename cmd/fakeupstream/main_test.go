package main

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/harshit3355/budgetproof/internal/directive"
	"github.com/harshit3355/budgetproof/internal/ledger"
)

func newServer() (*server, *httptest.Server) {
	s := &server{}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/chat/completions", s.chat)
	mux.HandleFunc("/ledger", s.ledger)
	return s, httptest.NewServer(mux)
}

func body(d directive.Directive, extra string) string {
	return `{"model":"bp-model","messages":[{"role":"user","content":"` + d.String() + `"}]` + extra + `}`
}

func TestChatAndLedger(t *testing.T) {
	_, ts := newServer()
	defer ts.Close()
	d := directive.Directive{Run: "r1", Key: "k1", Req: 1, Completion: 1000}
	resp, err := http.Post(ts.URL+"/v1/chat/completions", "application/json", strings.NewReader(body(d, `,"max_tokens":1000`)))
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Usage struct {
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()
	if out.Usage.CompletionTokens != 1000 {
		t.Fatalf("completion tokens %d", out.Usage.CompletionTokens)
	}
	// max_tokens below the directive caps the completion, as a provider would
	d.Req = 2
	resp, _ = http.Post(ts.URL+"/v1/chat/completions", "application/json", strings.NewReader(body(d, `,"max_tokens":300`)))
	resp.Body.Close()
	resp, _ = http.Get(ts.URL + "/ledger?run=r1")
	var l ledger.Ledger
	_ = json.NewDecoder(resp.Body).Decode(&l)
	resp.Body.Close()
	if len(l.Entries) != 2 || l.Tokens("k1") != 1300 || l.Served("k1") != 2 {
		t.Fatalf("ledger %+v", l)
	}
}

func TestStreamCountsTokens(t *testing.T) {
	_, ts := newServer()
	defer ts.Close()
	d := directive.Directive{Run: "r2", Key: "k2", Completion: 95}
	resp, err := http.Post(ts.URL+"/v1/chat/completions", "application/json", strings.NewReader(body(d, `,"stream":true`)))
	if err != nil {
		t.Fatal(err)
	}
	sc := bufio.NewScanner(resp.Body)
	var usage int
	done := false
	for sc.Scan() {
		line := strings.TrimPrefix(sc.Text(), "data: ")
		if line == "[DONE]" {
			done = true
		}
		var c struct {
			Usage *struct {
				CompletionTokens int `json:"completion_tokens"`
			} `json:"usage"`
		}
		if json.Unmarshal([]byte(line), &c) == nil && c.Usage != nil {
			usage = c.Usage.CompletionTokens
		}
	}
	resp.Body.Close()
	resp, _ = http.Get(ts.URL + "/ledger?run=r2")
	var l ledger.Ledger
	_ = json.NewDecoder(resp.Body).Decode(&l)
	resp.Body.Close()
	if !done || usage != 95 || l.Tokens("k2") != 95 || l.Served("k2") != 1 {
		t.Fatalf("done %v usage %d ledger %+v", done, usage, l)
	}
}

func TestPlanDefaults(t *testing.T) {
	d := plan(chatRequest{})
	if d.Completion != 1 || d.Run != "" {
		t.Fatalf("%+v", d)
	}
}
