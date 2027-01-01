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
	Transport: &http.Transport{DialContext: (&net.Dialer{Timeout: 2 * time.Second}).DialContext},
}

// infected is an upload the scanner refused.
type infected struct{ threat string }

func (e infected) Error() string { return "Blocked: this file contains a virus (" + e.threat + ")." }

// scanUpload returns the virus found in the staged file, or "".
func scanUpload(r *http.Request, f *os.File, size int64, name string) (threat string) {
	if size == 0 || size > scanLimit {
		return ""
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, scanURL, io.NewSectionReader(f, 0, size))
	if err != nil {
		return ""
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
		if !errors.As(err, &dns) {
			log.Printf("antivirus: %v", err)
		}
		return ""
	}
	defer resp.Body.Close()
	var v struct{ Verdict, Threat string }
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&v) != nil || v.Verdict != "infected" {
		return ""
	}
	// The name goes into a header and a message.
	threat = strings.Map(func(c rune) rune {
		if c < unicode.MaxASCII && unicode.IsPrint(c) {
			return c
		}
		return -1
	}, v.Threat)
	if threat == "" {
		threat = "unnamed"
	}
	return threat
}
