// Package ledger is the fake upstream's record of what it delivered: the
// ground truth for what a provider would have billed.
package ledger

import "time"

// Entry is one request the upstream received.
type Entry struct {
	Run        string    `json:"run"`
	Key        string    `json:"key"`
	Req        int       `json:"req"`
	Completion int       `json:"completion"` // completion tokens delivered
	Completed  bool      `json:"completed"`  // the whole response was written
	Stream     bool      `json:"stream"`
	At         time.Time `json:"at"`
}

// Ledger is the body of GET /ledger.
type Ledger struct {
	Entries []Entry `json:"entries"`
}

// Tokens sums delivered completion tokens for key (all keys when key is "").
func (l Ledger) Tokens(key string) int {
	n := 0
	for _, e := range l.Entries {
		if key == "" || e.Key == key {
			n += e.Completion
		}
	}
	return n
}

// Served counts requests for key whose response was written in full.
func (l Ledger) Served(key string) int {
	n := 0
	for _, e := range l.Entries {
		if (key == "" || e.Key == key) && e.Completed {
			n++
		}
	}
	return n
}
