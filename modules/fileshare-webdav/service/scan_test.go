package lib

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// The scanner's address is a package variable, so these tests run one at a time.
type fakeScanner struct {
	mu                  sync.Mutex
	bodies              []string
	path, user, source  string
}

// scanner answers "infected" for any body holding TEST-VIRUS.
func scanner(t *testing.T) *fakeScanner {
	f := &fakeScanner{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.bodies = append(f.bodies, string(b))
		f.path, f.user, f.source = r.Header.Get("X-Scan-Path"), r.Header.Get("X-Scan-User"), r.Header.Get("X-Scan-Source")
		f.mu.Unlock()
		v := map[string]any{"verdict": "clean"}
		if strings.Contains(string(b), "TEST-VIRUS") {
			v = map[string]any{"verdict": "infected", "threat": "Test.Virus\r\nX-Evil: 1", "kept": strings.Contains(string(b), "KEPT")}
		}
		json.NewEncoder(w).Encode(v)
	}))
	t.Cleanup(srv.Close)
	useScanner(t, srv.URL)
	return f
}

func useScanner(t *testing.T, url string) {
	old := scanURL
	scanURL = url
	t.Cleanup(func() { scanURL = old })
}

func share(t *testing.T) (*httptest.Server, string) {
	dir := makeTestDirectory(t, map[string][]byte{"old.txt": []byte("the old content")})
	return makeTestServer(t, "directory: "+dir+"\nusers:\n  - username: sara\n    password: pw\n    permissions: CRUD\n"), dir
}

func put(t *testing.T, srv *httptest.Server, name, body string, headers ...string) *http.Response {
	t.Helper()
	req, err := http.NewRequest("PUT", srv.URL+(&url.URL{Path: "/" + name}).EscapedPath(), strings.NewReader(body))
	require.NoError(t, err)
	req.SetBasicAuth("sara", "pw")
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	return resp
}

func read(dir, name string) string {
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return "(no file)"
	}
	return string(b)
}

func TestScanRefusesInfected(t *testing.T) {
	scanner(t)
	srv, dir := share(t)
	defer srv.Close()
	resp := put(t, srv, "new.exe", "TEST-VIRUS")
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
	require.Equal(t, "Test.VirusX-Evil: 1", resp.Header.Get("X-Itbox-Virus"))
	require.Equal(t, "(no file)", read(dir, "new.exe"))
	require.Equal(t, http.StatusForbidden, put(t, srv, "old.txt", "TEST-VIRUS").StatusCode)
	require.Equal(t, "the old content", read(dir, "old.txt"))
}

func TestScanCleanIsSavedAndDescribed(t *testing.T) {
	f := scanner(t)
	srv, dir := share(t)
	defer srv.Close()
	name := "گزارش 100% #2.txt"
	require.Equal(t, http.StatusCreated, put(t, srv, name, "hello").StatusCode)
	require.Equal(t, "hello", read(dir, name))
	require.Equal(t, []string{"hello"}, f.bodies)
	path, err := url.PathUnescape(f.path)
	require.NoError(t, err)
	require.Equal(t, "/"+name, path)
	require.Equal(t, "sara", f.user)
	require.Equal(t, "upload", f.source)
}

func TestScanFaultsStillSave(t *testing.T) {
	answers := map[string]http.HandlerFunc{
		"error":    func(w http.ResponseWriter, r *http.Request) { http.Error(w, "no", 500) },
		"nonsense": func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "<html>") },
		"unscanned": func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, `{"verdict":"unscanned"}`) },
	}
	urls := map[string]string{"no such host": "http://nowhere.invalid/scan"}
	for name, h := range answers {
		srv := httptest.NewServer(h)
		defer srv.Close()
		urls[name] = srv.URL
	}
	down := httptest.NewServer(http.NotFoundHandler())
	down.Close()
	urls["down"] = down.URL
	srv, dir := share(t)
	defer srv.Close()
	for name, u := range urls {
		useScanner(t, u)
		require.Equal(t, http.StatusCreated, put(t, srv, name, "TEST-VIRUS").StatusCode, name)
		require.Equal(t, "TEST-VIRUS", read(dir, name), name)
	}
}

func TestScanSkipsVeryLargeFiles(t *testing.T) {
	f := scanner(t)
	tmp, err := os.CreateTemp(t.TempDir(), "big")
	require.NoError(t, err)
	defer tmp.Close()
	require.NoError(t, tmp.Truncate(scanLimit+1))
	r := httptest.NewRequest("PUT", "/big", nil)
	require.Empty(t, scanUpload(r, tmp, scanLimit+1, "/big").threat)
	require.Empty(t, f.bodies)
}

func TestScanClientGivingUpPublishesNothing(t *testing.T) {
	started := make(chan struct{})
	srvScan := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.ReadAll(r.Body)
		close(started)
		<-r.Context().Done()
	}))
	defer srvScan.Close()
	useScanner(t, srvScan.URL)
	srv, dir := share(t)
	ctx, cancel := context.WithCancel(context.Background())
	go func() { <-started; cancel() }()
	req, err := http.NewRequestWithContext(ctx, "PUT", srv.URL+"/gone.txt", strings.NewReader("hello"))
	require.NoError(t, err)
	req.SetBasicAuth("sara", "pw")
	_, err = http.DefaultClient.Do(req)
	require.Error(t, err)
	time.Sleep(200 * time.Millisecond)
	srv.Close()
	require.Equal(t, "(no file)", read(dir, "gone.txt"))
}

func TestScanSeesTheWholeFileAfterARangedWrite(t *testing.T) {
	f := scanner(t)
	srv, dir := share(t)
	defer srv.Close()
	resp := put(t, srv, "old.txt", "NEW", "Content-Range", "bytes 4-6/15")
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
	require.Equal(t, "the NEW content", read(dir, "old.txt"))
	require.Equal(t, []string{"the NEW content"}, f.bodies)
}

// A name nobody here answers to may be answered by the office's DNS, by a
// stranger's machine. Files go only to a network this container is on.
func TestScanOnlySendsToItsOwnNetworks(t *testing.T) {
	for _, address := range []string{"8.8.8.8:8080", "192.0.2.1:8080", "[2001:db8::1]:8080", "junk"} {
		require.Error(t, localOnly("tcp", address, nil), address)
	}
	require.NoError(t, localOnly("tcp", "127.0.0.1:8080", nil))
}

func TestScanSaysWhetherACopyWasKept(t *testing.T) {
	scanner(t)
	srv, _ := share(t)
	defer srv.Close()
	require.Equal(t, "1", put(t, srv, "a", "TEST-VIRUS KEPT").Header.Get("X-Itbox-Virus-Kept"))
	require.Empty(t, put(t, srv, "b", "TEST-VIRUS").Header.Get("X-Itbox-Virus-Kept"))
}
