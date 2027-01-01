package web

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type pages map[string]struct{ kind, body string }

// RoundTrip stands for the internet.
func (p pages) RoundTrip(r *http.Request) (*http.Response, error) {
	page, ok := p[r.URL.String()]
	if !ok {
		return nil, errors.New("no such page")
	}
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {page.kind}}, Body: io.NopCloser(strings.NewReader(page.body)), Request: r}, nil
}

func searx(t *testing.T, urls ...string) (*Client, *[]string) {
	var mu sync.Mutex
	asked := []string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.URL.Query().Get("q"))
		mu.Unlock()
		var results []map[string]string
		for _, u := range urls {
			results = append(results, map[string]string{"url": u, "title": "T " + u, "content": "snippet " + u})
		}
		json.NewEncoder(w).Encode(map[string]any{"results": results})
	}))
	t.Cleanup(srv.Close)
	return New(srv.URL), &asked
}

func TestFindReadsThePages(t *testing.T) {
	c, asked := searx(t, "https://a.example/", "javascript:alert(1)", "https://a.example/", "https://a.example:8443/x", "https://b.example/file.pdf", "https://c.example/")
	c.HTTP.Transport = pages{
		"https://a.example/":         {"text/html; charset=utf-8", "<html><head><style>p{}</style><script>bad()</script></head><body><h1>Desks</h1><!-- hidden --><p>Oak &amp; pine</p></body></html>"},
		"https://b.example/file.pdf": {"application/pdf", "%PDF"},
	}
	found, err := c.Find(t.Context(), "desks")
	if err != nil || len(*asked) != 1 || (*asked)[0] != "desks" {
		t.Fatal(err, *asked)
	}
	var got []string
	for _, r := range found {
		got = append(got, r.URL+"|"+r.Text)
	}
	want := []string{"https://a.example/|Desks Oak & pine", "https://b.example/file.pdf|snippet https://b.example/file.pdf", "https://c.example/|snippet https://c.example/"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got\n%s", strings.Join(got, "\n"))
	}
}

func TestFindTakesFiveAndAtMostTwoMegabytes(t *testing.T) {
	var urls []string
	all := pages{}
	for _, n := range []string{"1", "2", "3", "4", "5", "6", "7"} {
		u := "https://" + n + ".example/"
		urls = append(urls, u)
		all[u] = struct{ kind, body string }{"text/plain", strings.Repeat("a", maxPage) + "END"}
	}
	c, _ := searx(t, urls...)
	c.HTTP.Transport = all
	found, err := c.Find(t.Context(), "x")
	if err != nil || len(found) != 5 || len(found[0].Text) != maxPage {
		t.Fatal(err, len(found))
	}
}

func TestFindSaysWhenTheSearchServiceIsDown(t *testing.T) {
	c := New("http://127.0.0.1:1")
	if _, err := c.Find(t.Context(), "x"); !errors.Is(err, ErrDown) {
		t.Fatal(err)
	}
}

// The search service knows "!!name" as "go to that site"; it is not followed.
func TestFindFollowsNoRedirectOfTheSearchService(t *testing.T) {
	reached := false
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	defer other.Close()
	srv := httptest.NewServer(http.RedirectHandler(other.URL, 302))
	defer srv.Close()
	if _, err := New(srv.URL).Find(t.Context(), "x"); !errors.Is(err, ErrDown) || reached {
		t.Fatal(err, reached)
	}
}
