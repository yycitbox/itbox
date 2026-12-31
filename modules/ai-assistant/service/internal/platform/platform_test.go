package platform

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func asked(cookies ...string) *http.Request {
	r := httptest.NewRequest("POST", "/api/ai/think", nil)
	for _, name := range cookies {
		r.AddCookie(&http.Cookie{Name: name, Value: name + "-value"})
	}
	return r
}

func TestSessionRole(t *testing.T) {
	for _, c := range []struct {
		cookies []string
		want    Role
	}{
		{[]string{"itp_session"}, Admin},
		{[]string{"itp_employee_session", "itp_session"}, Admin},
		{[]string{"itp_employee_session"}, Staff},
		{nil, Nobody},
	} {
		if got := NewSession(asked(c.cookies...), "http://x").Role; got != c.want {
			t.Errorf("%v: role %v, want %v", c.cookies, got, c.want)
		}
	}
}

func TestSessionSendsOnlyItsCookie(t *testing.T) {
	var method, cookies string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, cookies = r.Method, r.Header.Get("Cookie")
		w.Write([]byte(`{"a":1}`))
	}))
	defer server.Close()
	s := NewSession(asked("itp_session", "other"), server.URL)
	var got struct{ A int }
	if err := s.JSON(t.Context(), "/x", &got); err != nil || got.A != 1 {
		t.Fatalf("got %v, %v", got, err)
	}
	if method != "GET" || cookies != "itp_session=itp_session-value" {
		t.Errorf("%s with %q", method, cookies)
	}
	if text, err := s.Text(t.Context(), "/x"); err != nil || text != `{"a":1}` {
		t.Errorf("text %q, %v", text, err)
	}
}

func TestStatusIsAnError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()
	s := NewSession(asked("itp_session"), server.URL)
	var se *StatusError
	if err := s.JSON(t.Context(), "/x", &struct{}{}); !errors.As(err, &se) || se.Status != 403 {
		t.Errorf("JSON: %v", err)
	}
	if _, err := s.Text(t.Context(), "/x"); !errors.As(err, &se) || se.Status != 403 {
		t.Errorf("Text: %v", err)
	}
}

func TestCleanHidesURLPasswords(t *testing.T) {
	got := Clean("dial postgres://itbox:s3cretpw@db:5432/x failed")
	if strings.Contains(got, "s3cretpw") || !strings.Contains(got, "db:5432") {
		t.Errorf("got %q", got)
	}
}

// Ways real services write their secrets.
func TestCleanHidesWhatServicesLog(t *testing.T) {
	const secret = "S3CR3Tvalue"
	for _, line := range []string{
		"SECRET_KEY=" + secret, "GARAGE_DEFAULT_SECRET_KEY=" + secret, "NB_ENCRYPTION_KEY: " + secret,
		`encryptionKey: "` + secret + `"`, "pwd=" + secret, "passphrase=" + secret, `{\"password\":\"` + secret + `\"}`,
		"Cookie: itp_session=" + secret, "Set-Cookie: itp_session=" + secret + "; Path=/", "itp_employee_session=" + secret,
		"jwt=" + secret, "token eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiJ4In0." + secret,
		"created setup key 1A2B3C4D-0000-1111-2222-" + "333344445555", `password "` + secret + `" rejected`,
		"POST https://hooks.slack.com/services/T000/B000/" + secret, "https://discord.com/api/webhooks/1/" + secret,
		"https://chat.corp.test/hooks/" + secret,
		"postgres://u:ab/" + secret + "@db:5432/x", "redis://:" + secret + "@cache", "amqp://u:p@" + secret + "@host",
	} {
		got := Clean(line)
		if strings.Contains(got, secret) || strings.Contains(got, "333344445555") {
			t.Errorf("%q became %q", line, got)
		}
	}
	for _, line := range []string{
		"GET http://radicale:5232/sara/ answered 401", "Disk space: 75% used", "wiki module listening on :8080",
		"duplicate key value violates unique constraint", "Kamran's password is refused",
	} {
		if got := Clean(line); got != line {
			t.Errorf("%q became %q", line, got)
		}
	}
}
