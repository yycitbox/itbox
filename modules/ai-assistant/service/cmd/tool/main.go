// Command tool runs one of the assistant's tools against a real OfficeMarmot, with an
// administrator's session, and prints what the model would be told.
//
//	go run ./cmd/tool -platform http://itbox.local -session VALUE find_person name=sara
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"strings"

	"it-platform/ai/internal/platform"
	"it-platform/ai/internal/tools"
)

func main() {
	base := flag.String("platform", "http://localhost", "the OfficeMarmot address")
	session := flag.String("session", "", "the value of the administrator's itp_session cookie")
	flag.Parse()
	if flag.NArg() == 0 {
		for _, t := range tools.For(platform.Admin) {
			fmt.Println(t.Name, "-", t.About)
		}
		return
	}
	args := map[string]string{}
	for _, pair := range flag.Args()[1:] {
		k, v, _ := strings.Cut(pair, "=")
		args[k] = v
	}
	r, err := http.NewRequest("GET", *base, nil)
	if err != nil {
		log.Fatal(err)
	}
	r.AddCookie(&http.Cookie{Name: "itp_session", Value: *session})
	found, err := tools.Run(context.Background(), platform.NewSession(r, strings.TrimRight(*base, "/")), flag.Arg(0), args)
	if err != nil {
		log.Fatal(err)
	}
	for _, f := range found {
		fmt.Println("["+f.Status+"]", tools.English(f))
	}
}
