package app

import (
	"strings"
	"testing"
)

func (f *fixture) signature(who string, id int64) string {
	f.t.Helper()
	var out struct{ Accounts []account }
	f.ok(who, "GET", "/api/portal/email/setup", "", &out)
	for _, a := range out.Accounts {
		if a.ID == id {
			return a.Signature
		}
	}
	return ""
}

func TestSignatureIsKeptPerPersonAndMailbox(t *testing.T) {
	f, ann := connected(t)
	url := "/api/portal/email/accounts/" + itoa(ann) + "/signature"
	f.ok("ann", "PUT", url, `{"signature":"Ann Lee\r\nSales, +1 555 0100\n\n"}`, nil)
	if got := f.signature("ann", ann); got != "Ann Lee\nSales, +1 555 0100" {
		t.Fatalf("signature = %q", got)
	}
	f.ok("ann", "PUT", url, `{"signature":"Ann"}`, nil)
	if got := f.signature("ann", ann); got != "Ann" {
		t.Fatalf("changed signature = %q", got)
	}
	if code, _ := f.call("ben", "PUT", url, `{"signature":"hijacked"}`); code != 404 {
		t.Fatalf("ben changed ann's signature: %d", code)
	}
	if code, _ := f.call("ann", "PUT", url, `{"signature":"`+strings.Repeat("x", 2001)+`"}`); code != 400 {
		t.Fatalf("too long a signature: %d", code)
	}
	f.ok("ann", "PUT", url, `{"signature":"  "}`, nil)
	if got := f.signature("ann", ann); got != "" {
		t.Fatalf("removed signature = %q", got)
	}
}
