package api

import (
	"errors"
	"fmt"
	"mime"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"it-platform/backend/internal/filebrowser"
	"it-platform/backend/internal/webdavfs"
)

func TestFileErrorMapping(t *testing.T) {
	for _, c := range []struct {
		err  error
		want int
	}{
		{webdavfs.ErrNotAllowed, 404},
		{webdavfs.ErrMissing, 404},
		{webdavfs.ErrExists, 409},
		{filebrowser.ErrBadName, 400},
		{errFileShareDown, 503},
	} {
		got := fileError(c.err)
		se, ok := got.(huma.StatusError)
		if !ok || se.GetStatus() != c.want {
			t.Errorf("%v → %v, want status %d", c.err, got, c.want)
		}
	}
	if se := fileError(webdavfs.ErrNotAllowed).(huma.StatusError); strings.Contains(se.Error(), "bob") {
		t.Error("a refused path must not say what exists")
	}
	if se := fileError(errors.New("dial tcp 172.18.0.5:6065: connection refused")).(huma.StatusError); se.GetStatus() != 500 || strings.Contains(se.Error(), "172.18") {
		t.Errorf("internal errors must be a plain 500 without details: %v", se)
	}
	if got := fileError(webdavfs.ErrExists).Error(); got != "A file with that name is already here." {
		t.Errorf("clash text = %q", got)
	}
}

func TestContentDispositionEscapesNames(t *testing.T) {
	for _, name := range []string{`plain.txt`, `has "quotes".txt`, "line\r\nbreak.txt", `café ünï.pdf`, `semi;colon,comma.txt`, `100%.txt`, "R&D #1.txt"} {
		h := contentDisposition(name)
		if strings.ContainsAny(h, "\r\n") {
			t.Errorf("%q: header has a line break: %q", name, h)
		}
		typ, params, err := mime.ParseMediaType(h)
		if err != nil || typ != "attachment" {
			t.Errorf("%q: %q does not parse as an attachment: %v", name, h, err)
			continue
		}
		want := strings.NewReplacer("\r", "_", "\n", "_").Replace(name)
		if params["filename"] != want {
			t.Errorf("%q: filename comes back as %q", name, params["filename"])
		}
	}
}

// huma only reads cookie fields that sit directly on the input struct, not ones
// promoted from an embedded struct — found the hard way: every call was a 401.
func TestFileInputsReadTheSessionCookieDirectly(t *testing.T) {
	for _, in := range []any{
		ListFilesInput{}, SearchFilesInput{}, DownloadFileInput{}, FolderInput{},
		RenameInput{}, DeleteInput{}, TrashListInput{}, RestoreInput{},
	} {
		typ := reflect.TypeOf(in)
		f, ok := typ.FieldByName("SessionToken")
		if !ok || len(f.Index) != 1 || f.Tag.Get("cookie") != "itp_employee_session" {
			t.Errorf("%s: SessionToken must be a direct field tagged cookie:\"itp_employee_session\"", typ.Name())
		}
	}
}

func TestUploadTooBigIsAPlain413(t *testing.T) {
	w := httptest.NewRecorder()
	writeFileError(w, fmt.Errorf("put /alice/x: %w", &http.MaxBytesError{Limit: 4 << 30}))
	if w.Code != http.StatusRequestEntityTooLarge || !strings.Contains(w.Body.String(), "too big") {
		t.Errorf("got %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	writeFileError(w, webdavfs.ErrNotAllowed)
	if w.Code != http.StatusNotFound {
		t.Errorf("a refused path is a 404, got %d", w.Code)
	}
	w = httptest.NewRecorder()
	writeFileError(w, errors.New("dial tcp 172.18.0.5:6065: refused"))
	if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "172.18") {
		t.Errorf("internal details must not leak: %d %s", w.Code, w.Body.String())
	}
}

func TestRecentWithDays(t *testing.T) {
	now := time.Now()
	files := func() []filebrowser.Item {
		return []filebrowser.Item{{Name: "new", Modified: now.Add(-time.Hour)}, {Name: "old", Modified: now.Add(-50 * time.Hour)}}
	}
	if got := changedWithin(files(), 2); len(got) != 1 || got[0].Name != "new" {
		t.Fatal(got)
	}
	if got := changedWithin(files(), 0); len(got) != 2 {
		t.Fatal(got)
	}
}

func TestHowManyRecentFiles(t *testing.T) {
	for _, c := range []struct{ days, limit, want int }{{0, 0, 5}, {7, 0, 20}, {0, 500, 500}, {2, 50, 50}} {
		if got := recentCount(c.days, c.limit); got != c.want {
			t.Errorf("days %d limit %d: %d, want %d", c.days, c.limit, got, c.want)
		}
	}
}

func TestABlockedUploadSaysWhy(t *testing.T) {
	w := httptest.NewRecorder()
	writeFileError(w, &webdavfs.InfectedError{Threat: "Test.Virus"})
	if w.Code != 422 || !strings.Contains(w.Body.String(), `"detail":"Blocked: this file contains a virus (Test.Virus)."`) {
		t.Errorf("got %d %s", w.Code, w.Body)
	}
}
