package web

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"sync"
	"time"
)

const maxResults = 5

// service is the client for the search service: no proxy, and no redirect, so
// that the words go there and nowhere else.
var service = &http.Client{
	Transport:     &http.Transport{DisableKeepAlives: true},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// ErrDown means the search service gave no answer.
var ErrDown = errors.New("web search is not answering")

// Result is one page found. Text is what the page says, or, when it couldn't be
// read, what the search engine said of it.
type Result struct{ URL, Title, Snippet, Text string }

type Client struct {
	Search string       // the search service
	HTTP   *http.Client // reads the pages
}

func New(search string) *Client { return &Client{Search: search, HTTP: reader()} }

// Find searches for words and reads the first pages.
func (c *Client) Find(ctx context.Context, words string) ([]Result, error) {
	found, err := c.results(ctx, words)
	if err != nil {
		return nil, err
	}
	var wait sync.WaitGroup
	for i := range found {
		wait.Go(func() {
			if text, ok := c.read(ctx, found[i].URL); ok {
				found[i].Text = text
			} else {
				found[i].Text = found[i].Snippet
			}
		})
	}
	wait.Wait()
	return found, ctx.Err()
}

func (c *Client) results(ctx context.Context, words string) ([]Result, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Search+"/search?"+url.Values{"q": {words}, "format": {"json"}}.Encode(), nil)
	if err != nil {
		return nil, err
	}
	// Without it the service writes an error to its log for every search.
	req.Header.Set("X-Real-IP", "127.0.0.1")
	res, err := service.Do(req)
	if err != nil {
		log.Print("web: the search service can't be reached") // the error holds the words
		return nil, ErrDown
	}
	defer res.Body.Close()
	var out struct {
		Results []struct{ URL, Title, Content string }
	}
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, maxPage)).Decode(&out) != nil {
		return nil, ErrDown
	}
	var found []Result
	seen := map[string]bool{}
	for _, r := range out.Results {
		if len(found) == maxResults {
			break
		}
		if !webAddress(r.URL) || seen[r.URL] {
			continue
		}
		seen[r.URL] = true
		found = append(found, Result{URL: r.URL, Title: flat(r.Title), Snippet: flat(r.Content)})
	}
	return found, nil
}
