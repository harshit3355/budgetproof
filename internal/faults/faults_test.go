package faults

import (
	"bufio"
	"strings"
	"testing"
)

func TestReadReply(t *testing.T) {
	in := "*2\r\n$1\r\n0\r\n*2\r\n$12\r\nspend:key:ab\r\n$3\r\nfoo\r\n"
	v, err := readReply(bufio.NewReader(strings.NewReader(in)))
	if err != nil {
		t.Fatal(err)
	}
	a := v.([]any)
	if a[0] != "0" || a[1].([]any)[0] != "spend:key:ab" || a[1].([]any)[1] != "foo" {
		t.Fatalf("got %#v", v)
	}
	if _, err := readReply(bufio.NewReader(strings.NewReader("-ERR wrong\r\n"))); err == nil {
		t.Fatal("error reply not returned as error")
	}
	if n, err := readReply(bufio.NewReader(strings.NewReader(":3\r\n"))); err != nil || n.(int64) != 3 {
		t.Fatalf("integer reply: %v %v", n, err)
	}
}

func TestHashToken(t *testing.T) {
	// sha256("sk-1234")
	if got := HashToken("sk-1234"); got != "88dc28d0f030c55ed4ab77ed8faf098196cb1c05df778539800c9f1243fe6b4b" {
		t.Fatalf("HashToken = %s", got)
	}
}
