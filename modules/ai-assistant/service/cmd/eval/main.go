// Command eval measures a model on the admin checks. See docs/AI-EVAL.md.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	"it-platform/ai/internal/eval"
)

func main() {
	engine := flag.String("engine", "http://127.0.0.1:11434", "address of the model runner")
	model := flag.String("model", "qwen3.5:2b", "model to measure")
	loop := flag.Bool("loop", false, "measure the model choosing what to read, for comparison")
	fresh := flag.Bool("fresh", false, "use the second set of questions")
	persian := flag.Bool("persian", false, "use the Persian questions")
	think := flag.Bool("think", false, "put the scenarios to the model, the way the service would")
	only := flag.String("only", "", "with -think: just the scenarios whose name has this")
	rescore := flag.String("rescore", "", "score the answers saved by an earlier -think run again")
	card := flag.Bool("card", false, "with -think: the engine has a graphics card, so as much memory and time as the service gives then")
	flag.Parse()
	if *rescore != "" {
		saved, err := os.Open(*rescore)
		if err != nil {
			log.Fatal(err)
		}
		scores := eval.Rescore(saved)
		for _, s := range scores {
			if !s.Read || !s.Named || !s.Grounded || !s.Language {
				fmt.Printf("%-18s read %v named %v grounded %v language %v tools %v %s\n  %s\n", s.Name, s.Read, s.Named, s.Grounded, s.Language, s.Answer.Tools, s.Answer.Error, s.Answer.Text)
			}
		}
		eval.Totals(os.Stdout, scores)
		return
	}
	if *think {
		scenarios(*engine, *model, *only, *card)
		return
	}
	load := eval.Load
	switch {
	case *fresh:
		load = eval.LoadFresh
	case *persian:
		load = eval.LoadPersian
	}
	set, err := load()
	if err != nil {
		log.Fatal(err)
	}
	run := eval.Run
	if *loop {
		run = eval.RunLoop
	}
	results := run(context.Background(), *engine, *model, set)
	eval.Report(os.Stdout, results)
}

// scenarios prints each answer as one line of JSON, then the totals.
func scenarios(engine, model, only string, card bool) {
	var scores []eval.Score
	for _, s := range eval.Scenarios() {
		if !strings.Contains(s.Name, only) {
			continue
		}
		got := eval.Ask(context.Background(), engine, model, s, card)
		scores = append(scores, got)
		line, _ := json.Marshal(got)
		fmt.Println(string(line))
	}
	eval.Totals(os.Stdout, scores)
}
