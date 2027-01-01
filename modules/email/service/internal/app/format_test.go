package app

import "testing"

func TestFormattingIsCleanedOnTheWayOut(t *testing.T) {
	f, ann := connected(t)
	f.ok("ann", "POST", "/api/portal/email/send", `{"account":`+itoa(ann)+`,"to":"sara@x.test","subject":"s","text":"hi",
		"html":"<p><strong>hi</strong></p><script>alert(1)</script>","draft":true}`, nil)
	f.sync(ann)
	var out struct{ Text, HTML string }
	f.ok("ann", "GET", "/api/portal/email/messages/"+itoa(f.in(ann, "Drafts")[0].ID), "", &out)
	if out.Text != "hi" || out.HTML != `<p style="margin:0"><strong>hi</strong></p>` {
		t.Fatalf("text %q html %q", out.Text, out.HTML)
	}
}
