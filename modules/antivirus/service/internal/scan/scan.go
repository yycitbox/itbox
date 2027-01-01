// Package scan answers POST /scan: one file in, one verdict out.
package scan

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"hash"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"

	"it-platform/antivirus/internal/clamd"
	"it-platform/antivirus/internal/store"
)

// At most this many files are in the engine at once.
var slots = make(chan struct{}, 4)

type Verdict struct {
	Verdict string `json:"verdict"` // clean, infected or unscanned
	Threat  string `json:"threat,omitempty"`
	Reason  string `json:"reason,omitempty"` // why unscanned: unavailable, rejected, too_big or error
	Kept    bool   `json:"-"`                // an infected file has a copy in quarantine
}

type Source struct{ Kind, Path, User string }

type Scanner struct {
	Engine clamd.Engine
	Store  *store.Store
	Spool  string // where a copy is written while scanning
	Limit  int64
}

// spool keeps what the engine reads, in case it turns out to be infected.
// A failed write (a full disk) stops the copy, never the scan: a known virus
// must still be refused.
type spool struct {
	file *os.File
	hash hash.Hash
	size int64
	err  error
}

func (s *spool) Write(p []byte) (int, error) {
	s.hash.Write(p)
	s.size += int64(len(p))
	if s.file != nil && s.err == nil {
		_, s.err = s.file.Write(p)
	}
	return len(p), nil
}

func unscanned(reason string) Verdict { return Verdict{Verdict: "unscanned", Reason: reason} }

func (s *Scanner) Check(ctx context.Context, src Source, r io.Reader) Verdict {
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	case <-ctx.Done():
		return unscanned("unavailable")
	}
	copied := &spool{hash: sha256.New()}
	if f, err := os.CreateTemp(s.Spool, "spool-*"); err == nil {
		copied.file = f
		defer func() { f.Close(); os.Remove(f.Name()) }() // gone already if kept
	} else {
		log.Printf("scan: no copy can be kept: %v", err)
		copied.err = err
	}
	body := io.TeeReader(io.LimitReader(r, s.Limit+1), copied)
	threat, err := s.Engine.Scan(ctx, body)
	switch {
	case copied.size > s.Limit:
		return unscanned("too_big")
	case errors.Is(err, clamd.ErrUnavailable):
		return unscanned("unavailable")
	case errors.Is(err, clamd.ErrRejected):
		return unscanned("rejected")
	case err != nil:
		log.Printf("scan %s: %v", src.Path, err)
		return unscanned("error")
	case threat == "":
		return Verdict{Verdict: "clean"}
	}
	sum := hex.EncodeToString(copied.hash.Sum(nil))
	// From here the caller may have given up; what was found is still recorded.
	ctx = context.WithoutCancel(ctx)
	if ok, err := s.Store.Allowed(ctx, sum); err != nil {
		log.Printf("scan: allowed list: %v", err)
	} else if ok {
		return Verdict{Verdict: "clean"}
	}
	found := Verdict{Verdict: "infected", Threat: threat}
	it := store.Item{SHA256: sum, Threat: threat, Source: src.Kind, Path: src.Path, User: src.User, Size: copied.size}
	if copied.err == nil {
		err = s.Store.Keep(ctx, it, copied.file.Name())
		if err == nil {
			found.Kept = true
			return found
		}
	} else {
		err = copied.err
	}
	log.Printf("scan: couldn't keep %s: %v", src.Path, err)
	if err := s.Store.Record(ctx, store.Event{Kind: "infected", Path: src.Path, User: src.User, Threat: threat, Detail: "no copy kept"}); err != nil {
		log.Printf("scan: record: %v", err)
	}
	s.Store.Announce(it)
	return found
}

func (s *Scanner) Handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		header := func(name string) string {
			v, err := url.PathUnescape(r.Header.Get(name))
			if err != nil {
				return r.Header.Get(name)
			}
			return v
		}
		src := Source{Kind: "upload", Path: header("X-Scan-Path"), User: header("X-Scan-User")}
		v := s.Check(r.Context(), src, r.Body)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
}
