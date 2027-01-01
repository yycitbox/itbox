package clamd

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"
)

func TestScan(t *testing.T) {
	e := New(Fake(t))
	for _, c := range []struct {
		body, threat string
		err          error
	}{
		{"just a letter", "", nil},
		{"", "", nil},
		{strings.Repeat("a", 200<<10) + "TEST-VIRUS", "Test.Virus", nil},
		{"TEST-REJECT", "", ErrRejected},
	} {
		threat, err := e.Scan(context.Background(), strings.NewReader(c.body))
		if threat != c.threat || !errors.Is(err, c.err) {
			t.Errorf("%.20q: got %q, %v", c.body, threat, err)
		}
	}
}

func TestNoEngine(t *testing.T) {
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := l.Addr().String()
	l.Close()
	if _, err := New(addr).Scan(context.Background(), strings.NewReader("x")); !errors.Is(err, ErrUnavailable) {
		t.Errorf("scan: %v", err)
	}
	if _, err := New(addr).Version(context.Background()); !errors.Is(err, ErrUnavailable) {
		t.Errorf("version: %v", err)
	}
}

func TestVersion(t *testing.T) {
	v, err := New(Fake(t)).Version(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if v.Engine != "1.5.5" || !v.Definitions.Equal(time.Date(2027, 1, 1, 8, 0, 0, 0, time.UTC)) {
		t.Errorf("got %+v", v)
	}
}
