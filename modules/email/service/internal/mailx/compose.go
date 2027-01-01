package mailx

import (
	"bytes"
	"io"
	"strings"
	"time"

	"github.com/emersion/go-message/mail"
)

type Outgoing struct {
	From        Address
	To, Cc, Bcc []Address
	Subject     string
	Text        string
	// HTML is the formatted form of Text, empty for a plain message.
	HTML       string
	InReplyTo  string
	References []string
	Files      []File
	// KeepBcc writes the Bcc header, for a draft that will be edited again.
	KeepBcc bool
}

func oneLine(s string) string {
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(s)
}

func list(in []Address) []*mail.Address {
	out := make([]*mail.Address, len(in))
	for i, a := range in {
		out[i] = &mail.Address{Name: oneLine(a.Name), Address: oneLine(a.Email)}
	}
	return out
}

// Compose writes a message ready to send or to file.
func Compose(o Outgoing) ([]byte, error) {
	var h mail.Header
	h.SetDate(time.Now())
	h.SetSubject(oneLine(o.Subject))
	h.SetAddressList("From", list([]Address{o.From}))
	if len(o.To) > 0 {
		h.SetAddressList("To", list(o.To))
	}
	if len(o.Cc) > 0 {
		h.SetAddressList("Cc", list(o.Cc))
	}
	if len(o.Bcc) > 0 && o.KeepBcc {
		h.SetAddressList("Bcc", list(o.Bcc))
	}
	// The domain of the Message-ID is the sender's, not this server's name.
	_, domain, _ := strings.Cut(o.From.Email, "@")
	if err := h.GenerateMessageIDWithHostname(oneLine(domain)); err != nil {
		return nil, err
	}
	if o.InReplyTo != "" {
		h.SetMsgIDList("In-Reply-To", []string{oneLine(o.InReplyTo)})
	}
	if len(o.References) > 0 {
		refs := make([]string, len(o.References))
		for i, r := range o.References {
			refs[i] = oneLine(r)
		}
		h.SetMsgIDList("References", refs)
	}

	var out bytes.Buffer
	w, err := mail.CreateWriter(&out, h)
	if err != nil {
		return nil, err
	}
	if err := writeBody(w, o); err != nil {
		return nil, err
	}
	for _, f := range o.Files {
		var ah mail.AttachmentHeader
		kind := f.Type
		if kind == "" || strings.ContainsAny(kind, "\r\n;") {
			kind = "application/octet-stream"
		}
		ah.SetContentType(kind, nil)
		ah.SetFilename(oneLine(f.Name))
		ah.Set("Content-Transfer-Encoding", "base64")
		a, err := w.CreateAttachment(ah)
		if err != nil {
			return nil, err
		}
		if err := writeAll(a, f.Data); err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// writeBody writes the words: plain, or plain and formatted as two forms of
// one text.
func writeBody(w *mail.Writer, o Outgoing) error {
	part := func(create func(mail.InlineHeader) (io.WriteCloser, error), kind, text string) error {
		var h mail.InlineHeader
		h.SetContentType(kind, map[string]string{"charset": "utf-8"})
		body, err := create(h)
		if err != nil {
			return err
		}
		return writeAll(body, []byte(text))
	}
	if o.HTML == "" {
		return part(w.CreateSingleInline, "text/plain", o.Text)
	}
	both, err := w.CreateInline()
	if err != nil {
		return err
	}
	if err := part(both.CreatePart, "text/plain", o.Text); err != nil {
		return err
	}
	if err := part(both.CreatePart, "text/html", o.HTML); err != nil {
		return err
	}
	return both.Close()
}

func writeAll(w io.WriteCloser, data []byte) error {
	if _, err := w.Write(data); err != nil {
		return err
	}
	return w.Close()
}
