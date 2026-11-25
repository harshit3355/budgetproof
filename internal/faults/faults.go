// Package faults injects the conditions the LiteLLM budget bug reports
// describe: a slow database (Toxiproxy latency on the Postgres link) and a
// spend counter missing from Redis (as after eviction or TTL expiry).
package faults

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Toxiproxy is a Toxiproxy API endpoint.
type Toxiproxy struct {
	Base string
	HTTP *http.Client
}

// NewToxiproxy returns a client for the API at base (e.g. http://toxiproxy:8474).
func NewToxiproxy(base string) *Toxiproxy {
	return &Toxiproxy{Base: strings.TrimRight(base, "/"), HTTP: &http.Client{Timeout: 10 * time.Second}}
}

// Latency adds ms of latency to traffic from upstream to the client on proxy.
func (t *Toxiproxy) Latency(ctx context.Context, proxy string, ms int) error {
	body, _ := json.Marshal(map[string]any{"name": "bp_latency", "type": "latency", "stream": "downstream",
		"toxicity": 1.0, "attributes": map[string]int{"latency": ms, "jitter": 0}})
	return t.do(ctx, http.MethodPost, "/proxies/"+proxy+"/toxics", body)
}

// Clear removes the latency toxic; a missing toxic is not an error.
func (t *Toxiproxy) Clear(ctx context.Context, proxy string) error {
	err := t.do(ctx, http.MethodDelete, "/proxies/"+proxy+"/toxics/bp_latency", nil)
	if err != nil && strings.Contains(err.Error(), "404") {
		return nil
	}
	return err
}

func (t *Toxiproxy) do(ctx context.Context, method, path string, body []byte) error {
	req, err := http.NewRequestWithContext(ctx, method, t.Base+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := t.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("toxiproxy %s %s: %d %s", method, path, resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return nil
}

// HashToken is how LiteLLM stores a virtual key: the SHA-256 hex of "sk-...".
func HashToken(key string) string {
	h := sha256.Sum256([]byte(key))
	return hex.EncodeToString(h[:])
}

// Redis is a minimal RESP2 client, enough for SCAN and DEL.
type Redis struct{ Addr string }

// Do sends one command and returns the decoded reply: string, int64, []any, nil or error.
func (r *Redis) Do(ctx context.Context, args ...string) (any, error) {
	d := net.Dialer{Timeout: 5 * time.Second}
	c, err := d.DialContext(ctx, "tcp", r.Addr)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
	}
	if _, err := io.WriteString(c, b.String()); err != nil {
		return nil, err
	}
	return readReply(bufio.NewReader(c))
}

func readReply(br *bufio.Reader) (any, error) {
	line, err := br.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return nil, errors.New("redis: empty reply")
	}
	switch line[0] {
	case '+':
		return line[1:], nil
	case '-':
		return nil, errors.New("redis: " + line[1:])
	case ':':
		return strconv.ParseInt(line[1:], 10, 64)
	case '$':
		n, err := strconv.Atoi(line[1:])
		if err != nil || n < 0 {
			return nil, err
		}
		buf := make([]byte, n+2)
		if _, err := io.ReadFull(br, buf); err != nil {
			return nil, err
		}
		return string(buf[:n]), nil
	case '*':
		n, err := strconv.Atoi(line[1:])
		if err != nil || n < 0 {
			return nil, err
		}
		out := make([]any, n)
		for i := range out {
			if out[i], err = readReply(br); err != nil {
				return nil, err
			}
		}
		return out, nil
	}
	return nil, fmt.Errorf("redis: unexpected reply %q", line)
}

// Keys lists keys matching pattern with SCAN.
func (r *Redis) Keys(ctx context.Context, pattern string) ([]string, error) {
	var keys []string
	cursor := "0"
	for {
		v, err := r.Do(ctx, "SCAN", cursor, "MATCH", pattern, "COUNT", "1000")
		if err != nil {
			return nil, err
		}
		a, ok := v.([]any)
		if !ok || len(a) != 2 {
			return nil, fmt.Errorf("redis: bad SCAN reply %v", v)
		}
		cursor, _ = a[0].(string)
		items, _ := a[1].([]any)
		for _, it := range items {
			if s, ok := it.(string); ok {
				keys = append(keys, s)
			}
		}
		if cursor == "0" {
			return keys, nil
		}
	}
}

// EvictSpend deletes every Redis key that mentions the key's hashed token and
// "spend", i.e. its spend counters, and returns the names it deleted.
func (r *Redis) EvictSpend(ctx context.Context, key string) ([]string, error) {
	keys, err := r.Keys(ctx, "*"+HashToken(key)+"*")
	if err != nil {
		return nil, err
	}
	var del []string
	for _, k := range keys {
		if strings.Contains(strings.ToLower(k), "spend") {
			del = append(del, k)
		}
	}
	if len(del) == 0 {
		return nil, nil
	}
	_, err = r.Do(ctx, append([]string{"DEL"}, del...)...)
	return del, err
}
