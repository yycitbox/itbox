package sweep

import (
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"it-platform/antivirus/internal/clamd"
	"it-platform/antivirus/internal/dbtest"
	"it-platform/antivirus/internal/scan"
	"it-platform/antivirus/internal/store"
)

var ctx = context.Background()

type fixture struct {
	t   *testing.T
	dir string
	s   *Sweeper
}

func setup(t *testing.T) *fixture {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	st := &store.Store{DB: dbtest.New(t), Dir: t.TempDir()}
	sc := &scan.Scanner{Engine: clamd.New(clamd.Fake(t)), Store: st, Spool: st.Dir, Limit: 1 << 20}
	return &fixture{t: t, dir: dir, s: &Sweeper{Share: root, Scanner: sc, Store: st}}
}

func (f *fixture) write(name, body string) {
	f.t.Helper()
	p := filepath.Join(f.dir, name)
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) exists(name string) bool {
	_, err := os.Lstat(filepath.Join(f.dir, name))
	return err == nil
}

func (f *fixture) once() {
	f.t.Helper()
	if err := f.s.Once(ctx); err != nil {
		f.t.Fatal(err)
	}
}

// start sets the first mark, then makes the next sweep see everything after it.
func (f *fixture) start() {
	f.once()
	f.setMark("2000-01-01T00:00:00Z")
}

func (f *fixture) setMark(v string) {
	if _, err := f.s.Store.DB.Exec(ctx, `UPDATE av_settings SET value = $1 WHERE key = 'sweep_mark'`, v); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) mark() (v string) {
	f.s.Store.DB.QueryRow(ctx, `SELECT value FROM av_settings WHERE key = 'sweep_mark'`).Scan(&v)
	return v
}

func (f *fixture) events(kind string) (n int) {
	f.s.Store.DB.QueryRow(ctx, `SELECT count(*) FROM av_events WHERE kind = $1`, kind).Scan(&n)
	return n
}

func TestFirstRunOnlySetsTheMark(t *testing.T) {
	f := setup(t)
	f.write("old.exe", "TEST-VIRUS")
	f.once()
	if f.mark() == "" || !f.exists("old.exe") {
		t.Errorf("mark %q, file there %v", f.mark(), f.exists("old.exe"))
	}
}

func TestFindsNewFiles(t *testing.T) {
	f := setup(t)
	f.once()
	f.write("alice/a.exe", "TEST-VIRUS")
	f.write(".trash/alice/1/b.exe", "TEST-VIRUS too")
	f.write("alice/fine.txt", "hello")
	f.once()
	if f.exists("alice/a.exe") || f.exists(".trash/alice/1/b.exe") || !f.exists("alice/fine.txt") {
		t.Error("wrong files removed")
	}
	items, _ := f.s.Store.List(ctx)
	if len(items) != 2 || items[0].Source != "sweep" || !strings.HasPrefix(items[0].Path, "/") {
		t.Errorf("items: %+v", items)
	}
}

func TestEngineDownKeepsTheMark(t *testing.T) {
	f := setup(t)
	f.start()
	f.write("a.txt", "TEST-VIRUS")
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := l.Addr().String()
	l.Close()
	f.s.Scanner.Engine = clamd.New(addr)
	before := f.mark()
	if err := f.s.Once(ctx); err == nil {
		t.Error("no error")
	}
	if f.mark() != before || !f.exists("a.txt") {
		t.Errorf("mark %q, file there %v", f.mark(), f.exists("a.txt"))
	}
}

func TestOneRefusedFileDoesNotStopTheSweep(t *testing.T) {
	f := setup(t)
	f.start()
	f.write("a.zip", "TEST-REJECT")
	f.write("b.exe", "TEST-VIRUS")
	f.once()
	if f.exists("b.exe") || !f.exists("a.zip") || f.events("skipped") != 1 {
		t.Errorf("skipped events: %d", f.events("skipped"))
	}
	if f.mark() == "2000-01-01T00:00:00Z" {
		t.Error("mark did not move")
	}
}

func TestTooBigIsReportedOnce(t *testing.T) {
	f := setup(t)
	f.start()
	f.write("big.iso", strings.Repeat("x", 1<<20+1))
	f.once()
	f.setMark("2000-01-01T00:00:00Z")
	f.once()
	if f.events("skipped") != 1 || !f.exists("big.iso") {
		t.Errorf("skipped events: %d", f.events("skipped"))
	}
}

func TestLinksAndTemporaryFilesAreLeftAlone(t *testing.T) {
	f := setup(t)
	f.start()
	outside := filepath.Join(t.TempDir(), "out")
	os.WriteFile(outside, []byte("TEST-VIRUS"), 0o644)
	os.Symlink(outside, filepath.Join(f.dir, "link"))
	os.Symlink(filepath.Dir(outside), filepath.Join(f.dir, "dirlink"))
	f.write(".itbox-abc", "TEST-VIRUS")
	f.once()
	if items, _ := f.s.Store.List(ctx); len(items) != 0 {
		t.Errorf("items: %+v", items)
	}
	if !f.exists("link") || !f.exists(".itbox-abc") {
		t.Error("removed")
	}
}

// rewrite changes the file once the engine has read all of it.
type rewrite struct {
	clamd.Engine
	do func()
}

func (r rewrite) Scan(ctx context.Context, body io.Reader) (string, error) {
	threat, err := r.Engine.Scan(ctx, body)
	r.do()
	return threat, err
}

func TestAFileChangedDuringItsScanStays(t *testing.T) {
	f := setup(t)
	f.start()
	f.write("a.txt", "TEST-VIRUS")
	f.s.Scanner.Engine = rewrite{f.s.Scanner.Engine, func() { f.write("a.txt", "a new, longer and innocent version") }}
	f.once()
	if !f.exists("a.txt") {
		t.Error("the new content was deleted")
	}
}

// chokes loses the connection on one file, while the engine itself is fine —
// what a file that takes longer than the time limit looks like.
type chokes struct{ clamd.Engine }

func (c chokes) Scan(ctx context.Context, body io.Reader) (string, error) {
	all, err := io.ReadAll(body)
	if err != nil {
		return "", err
	}
	if strings.Contains(string(all), "SLOW") {
		return "", clamd.ErrUnavailable
	}
	return c.Engine.Scan(ctx, strings.NewReader(string(all)))
}

func TestAFileTheEngineNeverFinishesDoesNotStallTheSweep(t *testing.T) {
	f := setup(t)
	f.start()
	f.write("a.bin", "SLOW")
	f.write("b.exe", "TEST-VIRUS")
	f.s.Scanner.Engine = chokes{f.s.Scanner.Engine}
	f.once()
	if f.exists("b.exe") || !f.exists("a.bin") || f.events("skipped") != 1 {
		t.Errorf("b there %v, skipped %d", f.exists("b.exe"), f.events("skipped"))
	}
	if f.mark() == "2000-01-01T00:00:00Z" {
		t.Error("mark did not move")
	}
}

// Old programs, and anyone on purpose, can make names that are not text.
func TestNamesThatAreNotTextDoNotStopTheSweep(t *testing.T) {
	f := setup(t)
	f.start()
	f.write("a\xffb/in.exe", "TEST-VIRUS one")
	f.write("x\xff.exe", "TEST-VIRUS two")
	f.write("z.exe", "TEST-VIRUS three")
	f.once()
	if items, _ := f.s.Store.List(ctx); len(items) != 3 {
		t.Errorf("items: %+v", items)
	}
	if f.mark() == "2000-01-01T00:00:00Z" {
		t.Error("mark did not move")
	}
}

// kills takes the engine down when given one particular file.
type kills struct {
	clamd.Engine
	dead *bool
}

func (k kills) Scan(ctx context.Context, body io.Reader) (string, error) {
	all, err := io.ReadAll(body)
	if err != nil {
		return "", err
	}
	if *k.dead || strings.Contains(string(all), "BOMB") {
		*k.dead = true
		return "", clamd.ErrUnavailable
	}
	return k.Engine.Scan(ctx, strings.NewReader(string(all)))
}

func (k kills) Version(ctx context.Context) (clamd.Version, error) {
	if *k.dead {
		return clamd.Version{}, clamd.ErrUnavailable
	}
	return k.Engine.Version(ctx)
}

func TestAFileThatKillsTheEngineIsGivenUpAfterTwice(t *testing.T) {
	f := setup(t)
	f.start()
	f.write("a.zip", "BOMB")
	f.write("b.exe", "TEST-VIRUS")
	dead := false
	f.s.Scanner.Engine = kills{f.s.Scanner.Engine, &dead}
	for range 2 {
		if err := f.s.Once(ctx); err == nil {
			t.Fatal("the engine died: no error")
		}
		dead = false // restarted
	}
	f.once()
	if f.exists("b.exe") || !f.exists("a.zip") || f.events("skipped") != 1 {
		t.Errorf("b there %v, skipped %d", f.exists("b.exe"), f.events("skipped"))
	}
}

func TestAnEngineThatIsJustDownBlamesNoFile(t *testing.T) {
	f := setup(t)
	f.start()
	f.write("a.exe", "TEST-VIRUS")
	dead := true
	f.s.Scanner.Engine = kills{f.s.Scanner.Engine, &dead}
	for range 3 {
		f.s.Once(ctx)
	}
	dead = false
	f.once()
	if f.exists("a.exe") || f.events("skipped") != 0 {
		t.Errorf("a there %v, skipped %d", f.exists("a.exe"), f.events("skipped"))
	}
}
