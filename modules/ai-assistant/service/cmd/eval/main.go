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
	flag.Parse()
	set, err := eval.Load()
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
