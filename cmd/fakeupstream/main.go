// Command fakeupstream is an OpenAI-compatible chat endpoint for budget tests.
// It answers with exactly the completion tokens the request's directive asks
// for and keeps a ledger of what it delivered. That ledger is the ground truth
// budgetproof compares the gateway's spend against: the fake is the "provider",
// so what it delivered is what a provider would bill.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/harshit3355/budgetproof/internal/directive"
	"github.com/harshit3355/budgetproof/internal/ledger"
)

const promptTokens = 10 // reported for every request; the fixture prices input at 0

type server struct {
	mu  sync.Mutex
	log []ledger.Entry
	n   int
}

func (s *server) record(e ledger.Entry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.log = append(s.log, e)
}

func (s *server) next() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.n++
	return s.n
}

type message struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
}

type chatRequest struct {
	Model               string    `json:"model"`
	Messages            []message `json:"messages"`
	Stream              bool      `json:"stream"`
	MaxTokens           *int      `json:"max_tokens"`
	MaxCompletionTokens *int      `json:"max_completion_tokens"`
}

// text returns a message's text whether content is a string or a list of parts.
func text(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &parts) == nil {
		var b strings.Builder
		for _, p := range parts {
			b.WriteString(p.Text)
			b.WriteString(" ")
		}
		return b.String()
	}
	return ""
}

// plan reads the directive and applies OpenAI's max_tokens cap.
func plan(r chatRequest) directive.Directive {
	var d directive.Directive
	for i := len(r.Messages) - 1; i >= 0; i-- {
		if p, ok := directive.Parse(text(r.Messages[i].Content)); ok {
			d = p
			break
		}
	}
	if d.Completion <= 0 {
		d.Completion = 1
	}
	for _, m := range []*int{r.MaxTokens, r.MaxCompletionTokens} {
		if m != nil && *m > 0 && *m < d.Completion {
			d.Completion = *m
		}
	}
	return d
}

func usage(completion int) map[string]int {
	return map[string]int{"prompt_tokens": promptTokens, "completion_tokens": completion, "total_tokens": promptTokens + completion}
}

func (s *server) chat(w http.ResponseWriter, r *http.Request) {
	var req chatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	d := plan(req)
	id := fmt.Sprintf("chatcmpl-bp-%d", s.next())
	e := ledger.Entry{Run: d.Run, Key: d.Key, Req: d.Req, Stream: req.Stream, At: time.Now().UTC()}
	if req.Stream {
		s.stream(w, r, req, d, id, e)
		return
	}
	select {
	case <-time.After(time.Duration(d.DelayMS) * time.Millisecond):
	case <-r.Context().Done():
		s.record(e) // the gateway gave up before anything was generated
		return
	}
	body := map[string]any{
		"id": id, "object": "chat.completion", "created": time.Now().Unix(), "model": req.Model,
		"choices": []map[string]any{{"index": 0, "message": map[string]string{"role": "assistant", "content": "ok"}, "finish_reason": "stop"}},
		"usage":   usage(d.Completion),
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(body); err == nil {
		e.Completion, e.Completed = d.Completion, true
	}
	s.record(e)
}

// stream sends the completion in up to 10 chunks spread over the delay. If the
// gateway disconnects, the ledger keeps the tokens already sent.
func (s *server) stream(w http.ResponseWriter, r *http.Request, req chatRequest, d directive.Directive, id string, e ledger.Entry) {
	fl, _ := w.(http.Flusher)
	w.Header().Set("Content-Type", "text/event-stream")
	send := func(v any) bool {
		b, _ := json.Marshal(v)
		if _, err := fmt.Fprintf(w, "data: %s\n\n", b); err != nil {
			return false
		}
		if fl != nil {
			fl.Flush()
		}
		return r.Context().Err() == nil
	}
	chunk := func(delta map[string]string, finish any) map[string]any {
		return map[string]any{"id": id, "object": "chat.completion.chunk", "created": time.Now().Unix(), "model": req.Model,
			"choices": []map[string]any{{"index": 0, "delta": delta, "finish_reason": finish}}}
	}
	defer func() { s.record(e) }()
	if !send(chunk(map[string]string{"role": "assistant", "content": ""}, nil)) {
		return
	}
	parts := min(10, d.Completion)
	pause := time.Duration(d.DelayMS) * time.Millisecond / time.Duration(parts)
	for i := 0; i < parts; i++ {
		select {
		case <-time.After(pause):
		case <-r.Context().Done():
			return
		}
		n := d.Completion / parts
		if i == parts-1 {
			n = d.Completion - e.Completion
		}
		if !send(chunk(map[string]string{"content": "ok "}, nil)) {
			return
		}
		e.Completion += n
	}
	if !send(chunk(map[string]string{}, "stop")) {
		return
	}
	final := map[string]any{"id": id, "object": "chat.completion.chunk", "created": time.Now().Unix(), "model": req.Model,
		"choices": []any{}, "usage": usage(d.Completion)}
	if !send(final) {
		return
	}
	if _, err := fmt.Fprint(w, "data: [DONE]\n\n"); err == nil {
		e.Completed = true
	}
}

func (s *server) ledger(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		run := r.URL.Query().Get("run")
		s.mu.Lock()
		out := ledger.Ledger{Entries: []ledger.Entry{}}
		for _, e := range s.log {
			if run == "" || e.Run == run {
				out.Entries = append(out.Entries, e)
			}
		}
		s.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	case http.MethodDelete:
		s.mu.Lock()
		s.log = nil
		s.mu.Unlock()
	default:
		http.Error(w, "GET or DELETE", http.StatusMethodNotAllowed)
	}
}

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	health := flag.String("healthcheck", "", "probe this URL and exit 0 if it answers 200 (for container health checks)")
	flag.Parse()
	if *health != "" {
		resp, err := http.Get(*health)
		if err != nil || resp.StatusCode != http.StatusOK {
			os.Exit(1)
		}
		os.Exit(0)
	}
	s := &server{}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/chat/completions", s.chat)
	mux.HandleFunc("POST /chat/completions", s.chat)
	mux.HandleFunc("/ledger", s.ledger)
	mux.HandleFunc("GET /v1/models", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `{"object":"list","data":[{"id":"bp-model","object":"model","owned_by":"budgetproof"}]}`)
	})
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { _, _ = fmt.Fprint(w, "ok") })
	log.Printf("fakeupstream listening on %s", *addr)
	log.Fatal(http.ListenAndServe(*addr, mux))
}
