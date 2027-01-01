package web

import (
	"context"
	"errors"
	"html"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"

	xhtml "golang.org/x/net/html"
)

const (
	maxPage     = 2 << 20 // bytes read of one page
	pageTimeout = 15 * time.Second
)

// Addresses that look ordinary and are not: carrier and VPN ranges, and the
// IPv6 forms that carry an IPv4 address inside.
var notPublic = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001::/32"), netip.MustParsePrefix("2002::/16"),
}

var globalV6 = netip.MustParsePrefix("2000::/3")

// Public says whether an address is on the internet: not this server, not the
// office, not a Docker or VPN network.
func Public(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || (ip.Is6() && !globalV6.Contains(ip)) {
		return false
	}
	for _, p := range notPublic {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

// allow is asked about every connection, with the address the name turned into.
func allow(_, address string, _ syscall.RawConn) error {
	at, err := netip.ParseAddrPort(address)
	if err != nil || !Public(at.Addr()) || (at.Port() != 80 && at.Port() != 443) {
		return errors.New("not a public web address")
	}
	return nil
}

// reader is the client pages are downloaded with. It uses no proxy: that would
// connect for it, unchecked.
func reader() *http.Client {
	return &http.Client{
		Timeout: pageTimeout,
		Transport: &http.Transport{
			DialContext:       (&net.Dialer{Timeout: 10 * time.Second, Control: allow}).DialContext,
			DisableKeepAlives: true,
		},
	}
}

// webAddress says whether a link is one to read and to show.
func webAddress(link string) bool {
	u, err := url.Parse(link)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil &&
		(u.Port() == "" || u.Port() == "80" || u.Port() == "443")
}

// What is inside these is not what the page says.
var unread = map[string]bool{"script": true, "style": true, "noscript": true, "svg": true, "head": true}

// pageText is the words of a page. It goes through the page once: a page must
// not be able to keep the assistant busy.
func pageText(page string) string {
	z := xhtml.NewTokenizer(strings.NewReader(page))
	inside := map[string]int{}
	depth := 0
	var text strings.Builder
	for {
		switch kind := z.Next(); kind {
		case xhtml.ErrorToken:
			return strings.Join(strings.Fields(strings.ToValidUTF8(text.String(), "")), " ")
		case xhtml.TextToken:
			if depth == 0 {
				text.Write(z.Text())
				text.WriteByte(' ')
			}
		case xhtml.StartTagToken, xhtml.EndTagToken:
			tag, _ := z.TagName()
			name := string(tag)
			switch {
			// A head is often left open; the body ends it.
			case name == "body":
				clear(inside)
				depth = 0
			case !unread[name]:
			case kind == xhtml.StartTagToken:
				inside[name]++
				depth++
			case inside[name] > 0:
				inside[name]--
				depth--
			}
		}
	}
}

func flat(s string) string {
	return strings.Join(strings.Fields(html.UnescapeString(strings.ToValidUTF8(s, ""))), " ")
}

// read is the text of one page.
func (c *Client) read(ctx context.Context, link string) (string, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return "", false
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; OfficeMarmot-assistant)")
	req.Header.Set("Accept", "text/html, text/plain")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return "", false
	}
	defer res.Body.Close()
	kind, _, _ := strings.Cut(res.Header.Get("Content-Type"), ";")
	kind = strings.ToLower(strings.TrimSpace(kind))
	if res.StatusCode != http.StatusOK || (kind != "text/html" && kind != "text/plain" && kind != "application/xhtml+xml") {
		return "", false
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxPage))
	if err != nil {
		return "", false
	}
	var text string
	if kind == "text/plain" {
		text = flat(string(data))
	} else {
		text = pageText(string(data))
	}
	return text, text != ""
}
