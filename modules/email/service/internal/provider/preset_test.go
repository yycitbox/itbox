package provider

import "testing"

func TestGmailNeedsNoServerNamesTyped(t *testing.T) {
	p, ok := ByID("gmail")
	if !ok || p.IMAP != tls("imap.gmail.com", 993) || p.SMTP != tls("smtp.gmail.com", 465) {
		t.Fatalf("%v %+v", ok, p)
	}
	// Gmail files what is sent itself; saving it again would show it twice.
	if !p.SavesSent {
		t.Fatal("sent mail would be saved twice")
	}
}
