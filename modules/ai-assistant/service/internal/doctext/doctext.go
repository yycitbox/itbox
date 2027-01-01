// Package doctext reads the words of a PDF, Word or text file.
package doctext

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Budget is how much of one file a model is given.
const Budget = 5000

const (
	MaxFileBytes = 20 << 20
	maxTextBytes = 4 << 20
	blockMax     = 900 // longer paragraphs are cut, so picking stays precise
	headingMax   = 80  // a shorter line is taken with what follows it
)

var (
	ErrNoText     = errors.New("no text in the file") // usually a scan
	ErrUnreadable = errors.New("the file can't be read")
	ErrKind       = errors.New("not a kind of file that can be read")
)

// Block is one paragraph of a file. Page is 0 where the format has no pages.
type Block struct {
	Page int    `json:"page,omitempty"`
	Text string `json:"text"`
}

// Readable says whether a file is of a kind that can be read.
func Readable(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".pdf", ".docx", ".txt", ".md":
		return true
	}
	return false
}

// Extract turns a file into paragraphs.
func Extract(ctx context.Context, name string, data []byte) ([]Block, error) {
	var pages []string
	var err error
	switch strings.ToLower(path.Ext(name)) {
	case ".pdf":
		pages, err = pdfPages(ctx, data)
	case ".docx":
		var text string
		text, err = docxText(data)
		pages = []string{text}
	case ".txt", ".md":
		pages = []string{strings.ToValidUTF8(string(data[:min(len(data), maxTextBytes)]), "")}
	default:
		return nil, ErrKind
	}
	if err != nil {
		return nil, err
	}
	blocks := BlocksOf(pages, strings.EqualFold(path.Ext(name), ".pdf"))
	if len(blocks) == 0 {
		return nil, ErrNoText
	}
	return blocks, nil
}

// pdfPages runs pdftotext, which puts a form feed after each page. The file
// comes from a person, so the reader gets a time limit.
func pdfPages(ctx context.Context, data []byte) ([]string, error) {
	f, err := os.CreateTemp("", "doc-*.pdf")
	if err != nil {
		return nil, err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if _, err := f.Write(data); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "pdftotext", "-enc", "UTF-8", f.Name(), "-")
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("pdftotext: %w", err)
	}
	text, readErr := io.ReadAll(io.LimitReader(out, maxTextBytes))
	if len(text) == maxTextBytes {
		cancel() // enough; don't wait for the rest
		cmd.Wait()
		return strings.Split(string(text), "\f"), nil
	}
	if err := cmd.Wait(); err != nil || readErr != nil {
		return nil, ErrUnreadable // damaged, or locked with a password
	}
	return strings.Split(string(text), "\f"), nil
}

// docxText reads the body of a Word file, one paragraph to a line with a blank
// line after it.
func docxText(data []byte) (string, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", ErrUnreadable
	}
	f, err := z.Open("word/document.xml")
	if err != nil {
		return "", ErrUnreadable
	}
	defer f.Close()
	// Limited, so a tiny file can't unpack into gigabytes.
	d := xml.NewDecoder(io.LimitReader(f, 32<<20))
	var b strings.Builder
	inText := false
	for b.Len() < maxTextBytes {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			if b.Len() > 0 {
				break
			}
			return "", ErrUnreadable
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "t":
				inText = true
			case "tab", "br":
				b.WriteByte(' ')
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inText = false
			case "p":
				b.WriteString("\n\n")
			}
		case xml.CharData:
			if inText {
				b.Write(t)
			}
		}
	}
	return b.String(), nil
}

// paragraphs splits pages at blank lines. A sentence that runs over a page
// break comes out of a PDF as two paragraphs; they are put back together, or
// the second half ("times in one month.") is left behind when picking.
func paragraphs(pages []string, numbered bool) []Block {
	var out []Block
	for n, page := range pages {
		number := 0
		if numbered {
			number = n + 1
		}
		for _, para := range strings.Split(strings.ReplaceAll(page, "\r", ""), "\n\n") {
			para = strings.Join(strings.Fields(para), " ")
			if para == "" {
				continue
			}
			if i := len(out) - 1; i >= 0 && unfinished(out[i].Text, para) {
				out[i].Text += " " + para
				continue
			}
			out = append(out, Block{number, para})
		}
	}
	return out
}

// unfinished reports whether next carries on the sentence text stopped in.
func unfinished(text, next string) bool {
	first, _ := utf8.DecodeRuneInString(next)
	last, _ := utf8.DecodeLastRuneInString(text)
	return unicode.IsLower(first) && (unicode.IsLetter(last) || unicode.IsDigit(last) || last == ',')
}

// BlocksOf makes the paragraphs the right size. A heading stays with its
// paragraph.
func BlocksOf(pages []string, numbered bool) []Block {
	var out []Block
	heading, number := "", 0
	add := func(text string) {
		for text != "" {
			r := []rune(text)
			if len(r) <= blockMax {
				out = append(out, Block{number, text})
				return
			}
			// Cut after a sentence, or else between words.
			cut := string(r[:blockMax])
			at := strings.LastIndex(cut, ". ")
			if at < len(cut)/2 {
				at = strings.LastIndex(cut, " ")
			}
			if at <= 0 {
				at = len(cut) - 1
			}
			out = append(out, Block{number, strings.TrimSpace(cut[:at+1])})
			text = strings.TrimSpace(text[at+1:])
		}
	}
	for _, p := range paragraphs(pages, numbered) {
		if p.Page != number && heading != "" { // a heading alone at a page's end
			add(heading)
			heading = ""
		}
		number = p.Page
		switch para := p.Text; {
		case len([]rune(para)) < headingMax && !strings.HasSuffix(para, "."):
			heading = strings.TrimSpace(heading + " " + para)
			if len([]rune(heading)) >= headingMax*2 { // a list, not a heading
				add(heading)
				heading = ""
			}
		default:
			add(strings.TrimSpace(heading + " " + para))
			heading = ""
		}
	}
	if heading != "" {
		add(heading)
	}
	return out
}
