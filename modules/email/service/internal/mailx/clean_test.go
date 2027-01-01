package mailx

import (
	"bytes"
	"testing"
)

func TestCleanKeepsOnlyPlainFormatting(t *testing.T) {
	for in, want := range map[string]string{
		`<p>Hi <strong>Sara</strong>, <em>soon</em></p><p></p>`:                          `<p style="margin:0">Hi <strong>Sara</strong>, <em>soon</em></p><p style="margin:0"><br></p>`,
		`<ul><li><p>one</p></li></ul><ol><li>two</li></ol>`:                              `<ul><li><p style="margin:0">one</p></li></ul><ol><li>two</li></ol>`,
		`<a href="https://x.test/a?b=1&amp;c=2" onclick="x()">link</a>`:                  `<a href="https://x.test/a?b=1&amp;c=2">link</a>`,
		`<a href="javascript:alert(1)">no</a><a href=" JaVaScRiPt:1">no</a>`:             `<a>no</a><a>no</a>`,
		`<script>alert(1)</script><style>p{}</style>ok`:                                  `ok`,
		`<img src=x onerror=alert(1)><iframe src=//x></iframe><div style="x">text</div>`: `text`,
		`<p style="color:red" class="a">a &lt;b&gt;</p>`:                                 `<p style="margin:0">a &lt;b&gt;</p>`,
		`<!-- c --><svg><script>1</script></svg><blockquote>q<br/></blockquote>`:         `<blockquote>q<br></blockquote>`,
	} {
		if got := Clean(in); got != want {
			t.Errorf("Clean(%q)\n got %q\nwant %q", in, got, want)
		}
	}
}

func TestAFormattedMessageCarriesBothForms(t *testing.T) {
	raw, err := Compose(Outgoing{From: Address{Email: "ann@acme.test"}, Subject: "s", Text: "- one", HTML: "<ul><li>one</li></ul>",
		Files: []File{{Name: "a.txt", Type: "text/plain", Data: []byte("file")}}})
	if err != nil {
		t.Fatal(err)
	}
	m, err := Parse(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if m.Text != "- one" || m.HTML != "<ul><li>one</li></ul>" || len(m.Files) != 1 {
		t.Fatalf("text %q html %q files %d", m.Text, m.HTML, len(m.Files))
	}
	if !bytes.Contains(raw, []byte("multipart/alternative")) {
		t.Fatalf("not an alternative:\n%s", raw)
	}
}
