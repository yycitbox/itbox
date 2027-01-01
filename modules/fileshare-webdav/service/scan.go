package lib

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"syscall"
	"time"
	"unicode"
)

// OfficeMarmot's Antivirus module answers at this address when it is
// installed. Without it, or when it fails, uploads are saved as before: the
// module's own sweep picks up what was not checked here.
var scanURL = "http://itbox-antivirus:8080/scan"

const scanLimit = 200 << 20 // larger files are not scanned

var scanClient = &http.Client{
	Timeout:   60 * time.Second,
	Transport: &http.Transport{DialContext: (&net.Dialer{Timeout: 2 * time.Second, Control: localOnly}).DialContext},
}

var errElsewhere = errors.New("the scanner's name leads outside this server's own networks")

// localOnly refuses to connect outside the networks this container is on.
// Without the module nothing here answers to the scanner's name, and Docker then
// asks the office's DNS, which may answer with a stranger's address: uploads
// must never follow it there.
func localOnly(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return errElsewhere
	}
	ip := net.ParseIP(host)
	nets, err := net.InterfaceAddrs()
	if err != nil || ip == nil {
		return errElsewhere
	}
	for _, a := range nets {
		if n, ok := a.(*net.IPNet); ok && n.Contains(ip) {
			return nil
		}
	}
	return errElsewhere
}

// infected is an upload the scanner refused; kept says it has a copy in
// quarantine. The zero value is an upload that was not refused.
type infected struct {
	threat string
	kept   bool
}

func (e infected) Error() string { return "Blocked: this file contains a virus (" + e.threat + ")." }

// scanUpload returns what was found in the staged file, if anything.
func scanUpload(r *http.Request, f *os.File, size int64, name string) (found infected) {
	if size == 0 || size > scanLimit {
		return found
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, scanURL, io.NewSectionReader(f, 0, size))
	if err != nil {
		return found
	}
	req.ContentLength = size
	user, _, _ := r.BasicAuth()
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("X-Scan-Source", "upload")
	req.Header.Set("X-Scan-Path", url.PathEscape(path.Clean("/"+name)))
	req.Header.Set("X-Scan-User", url.PathEscape(user))
	resp, err := scanClient.Do(req)
	if err != nil {
		// No such host just means the module isn't installed.
		var dns *net.DNSError
		if !errors.As(err, &dns) && !errors.Is(err, errElsewhere) {
			log.Printf("antivirus: %v", err)
		}
		return found
	}
	defer resp.Body.Close()
	var v struct {
		Verdict, Threat string
		Kept            bool
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&v) != nil || v.Verdict != "infected" {
		return found
	}
	// The name goes into a header and a message.
	threat := strings.Map(func(c rune) rune {
		if c < unicode.MaxASCII && unicode.IsPrint(c) {
			return c
		}
		return -1
	}, v.Threat)
	if threat == "" {
		threat = "unnamed"
	}
	return infected{threat: threat, kept: v.Kept}
}
