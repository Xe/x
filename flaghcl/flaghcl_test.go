package flaghcl

import (
	"bytes"
	"flag"
	"testing"
	"time"
)

func TestRoundTrip(t *testing.T) {
	newSet := func() *flag.FlagSet {
		fs := flag.NewFlagSet("", flag.ContinueOnError)
		fs.Int("count", 0, "")
		fs.Uint("u", 0, "")
		fs.Uint64("big", 0, "")
		fs.Int64("i", 0, "")
		fs.Float64("ratio", 0, "")
		fs.Bool("active", false, "")
		fs.Duration("timeout", time.Second, "")
		fs.String("a.b", "", "")
		fs.String("unused", "secret", "")
		fs.Func("custom", "", func(s string) error { return nil })
		return fs
	}
	fs := newSet()
	src := []byte(`count = -4
u = 1
big = 18446744073709551615
i = -9
ratio = 0.5
active = true
timeout = "45s"
flags = {"a.b" = "test"}
`)
	if d := Parse("test.hcl", src, fs); d.HasErrors() {
		t.Fatal(d)
	}
	b, err := Encode(fs)
	if err != nil || bytes.Contains(b, []byte("secret")) {
		t.Fatal(err)
	}
	other := newSet()
	if d := Parse("test.hcl", b, other); d.HasErrors() {
		t.Fatal(d)
	}
	fs.Visit(func(f *flag.Flag) {
		if f.Value.String() != other.Lookup(f.Name).Value.String() {
			t.Error(f.Name)
		}
	})
	for _, s := range []string{"unknown=true", "config=1", "count=null", "count=1.2", "count=foo", "count=[]", "count=1\nflags={count=2}", "count=1\ncount=2", "flags={x=1,x=2}", "timeout=\"bad\""} {
		if d := Parse("bad.hcl", []byte(s), newSet()); !d.HasErrors() {
			t.Error(s)
		}
	}
}
