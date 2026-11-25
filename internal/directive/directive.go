// Package directive is the one-line instruction the harness puts in a chat
// request's user message. LiteLLM forwards messages unchanged, so the fake
// upstream reads it to decide how many tokens to "generate" and how long to
// take, and records which run and key the request belonged to.
package directive

import (
	"fmt"
	"strconv"
	"strings"
)

// Prefix starts every directive.
const Prefix = "bp "

// Directive describes one request.
type Directive struct {
	Run        string // harness run id
	Key        string // key alias inside the run
	Req        int    // request number inside the run
	Completion int    // completion tokens the upstream reports
	DelayMS    int    // time the upstream takes before answering
}

func (d Directive) String() string {
	return fmt.Sprintf("%srun=%s key=%s req=%d completion=%d delay_ms=%d", Prefix, d.Run, d.Key, d.Req, d.Completion, d.DelayMS)
}

// Parse finds a directive in s. Unknown fields are ignored; missing numbers are 0.
func Parse(s string) (Directive, bool) {
	i := strings.Index(s, Prefix+"run=")
	if i < 0 {
		return Directive{}, false
	}
	var d Directive
	for _, f := range strings.Fields(s[i+len(Prefix):]) {
		k, v, ok := strings.Cut(f, "=")
		if !ok {
			continue
		}
		n, _ := strconv.Atoi(v)
		switch k {
		case "run":
			d.Run = v
		case "key":
			d.Key = v
		case "req":
			d.Req = n
		case "completion":
			d.Completion = n
		case "delay_ms":
			d.DelayMS = n
		}
	}
	return d, d.Run != ""
}
