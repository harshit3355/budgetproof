package directive

import "testing"

func TestRoundTrip(t *testing.T) {
	d := Directive{Run: "burst-1-ab12cd", Key: "burst-1-ab12cd", Req: 7, Completion: 1000, DelayMS: 3000}
	got, ok := Parse("please ignore " + d.String())
	if !ok || got != d {
		t.Fatalf("Parse(%q) = %+v, %v", d.String(), got, ok)
	}
}

func TestNoDirective(t *testing.T) {
	if _, ok := Parse("hey, how are you?"); ok {
		t.Fatal("plain text parsed as a directive")
	}
}
