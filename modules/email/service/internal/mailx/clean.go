package mailx

import (
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// What a person can format with. Anything else is left out, keeping its words.
var allowed = map[atom.Atom]bool{
	atom.P: true, atom.Br: true, atom.Strong: true, atom.B: true, atom.Em: true, atom.I: true,
	atom.U: true, atom.Ul: true, atom.Ol: true, atom.Li: true, atom.A: true, atom.Blockquote: true,
}

// Elements whose content is not words.
var dropped = map[string]bool{"script": true, "style": true, "svg": true, "math": true, "template": true, "iframe": true, "object": true, "noscript": true, "head": true, "title": true}

// Clean rebuilds the HTML of a message being written from the allowed list.
// Whatever the browser sends, only these tags and a web or mail link go out.
func Clean(in string) string {
	nodes, err := html.ParseFragment(strings.NewReader(in), &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body})
	if err != nil {
		return ""
	}
	var out strings.Builder
	for _, n := range nodes {
		clean1(&out, n, 0)
	}
	return out.String()
}

func clean1(out *strings.Builder, n *html.Node, depth int) {
	if n.Type == html.TextNode {
		out.WriteString(html.EscapeString(n.Data))
		return
	}
	if n.Type != html.ElementNode || dropped[n.Data] || depth > 30 {
		return
	}
	keep := allowed[n.DataAtom] && n.Namespace == ""
	if keep {
		out.WriteString("<" + n.Data)
		switch n.DataAtom {
		case atom.P:
			// Mail programs put space around paragraphs; each line here is one.
			out.WriteString(` style="margin:0"`)
		case atom.A:
			for _, attr := range n.Attr {
				v := strings.ToLower(attr.Val)
				if attr.Key == "href" && (strings.HasPrefix(v, "https://") || strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "mailto:")) {
					out.WriteString(` href="` + html.EscapeString(attr.Val) + `"`)
					break
				}
			}
		}
		out.WriteString(">")
	}
	if n.DataAtom == atom.Br {
		return
	}
	if keep && n.DataAtom == atom.P && n.FirstChild == nil {
		out.WriteString("<br>")
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		clean1(out, c, depth+1)
	}
	if keep {
		out.WriteString("</" + n.Data + ">")
	}
}
