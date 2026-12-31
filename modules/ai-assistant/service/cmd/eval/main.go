// Command eval measures a model on the admin checks. See docs/AI-EVAL.md.
package main

import (
	"context"
	"flag"
	"log"
	"os"

	"it-platform/ai/internal/eval"
)

func main() {
	engine := flag.String("engine", "http://127.0.0.1:11434", "address of the model runner")
	model := flag.String("model", "qwen3.5:2b", "model to measure")
	loop := flag.Bool("loop", false, "measure the model choosing what to read, for comparison")
	fresh := flag.Bool("fresh", false, "use the second set of questions")
	persian := flag.Bool("persian", false, "use the Persian questions")
	flag.Parse()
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
