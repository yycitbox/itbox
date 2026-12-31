# Measuring the AI engineer

`modules/ai-assistant/service/cmd/eval` asks the model the questions in
`internal/eval/cases.json` against made-up office systems, using the same code
as the service. It needs only a model runner (Ollama), no database.

Passing mark: the right check in at least 27 of 30 cases (the same share, 90 %,
of however many cases there are), and no answer that states something the
checks did not find. The second part is judged by reading the answers the
report prints.

`-loop` measures the other design, where the model chooses what to read. It is
for comparison only.

## On this laptop

```bash
docker run -d --name ai-eval -p 127.0.0.1:11434:11434 -v ai-eval-models:/root/.ollama ollama/ollama:0.40.17
docker exec ai-eval ollama pull qwen3.5:2b
docker run --rm -v "$PWD":/repo:ro -v /tmp:/out -w /repo/modules/ai-assistant/service \
  -e CGO_ENABLED=0 golang:1.26 go build -buildvcs=false -o /out/eval ./cmd/eval
/tmp/eval -model qwen3.5:2b
/tmp/eval -model qwen3.5:2b -loop
```

## On a bigger test server (EC2)

Build the program here as above and copy it over; never compile on the server.

```bash
scp /tmp/eval ubuntu@SERVER:
ssh ubuntu@SERVER 'docker run -d --name ai-eval -p 127.0.0.1:11434:11434 -v ai-eval-models:/root/.ollama ollama/ollama:0.40.17'
ssh ubuntu@SERVER 'docker exec ai-eval ollama pull qwen3.5:4b && ./eval -model qwen3.5:4b'
```

Models to compare: `qwen3.5:2b`, `qwen3.5:4b`, `qwen3.5:9b`, and one larger one
whose tag you have checked exists on ollama.com. Stop the server afterwards.

## Results

### qwen3.5:2b, laptop processor, 2026-12-30

Right check, out of the questions in each set (`-fresh` is the second set, never
tuned against):

| Set | First prompts | Improved prompts |
|---|---|---|
| 36 questions | 28 (78 %) | 29 (81 %) |
| 18 fresh questions | 12 (67 %) | 14 (78 %) |

With the improved prompts: name 28/36 and 14/18, facts 26/36 and 13/18; median
15 s, slowest 19 s per question. **Below the 90 % mark.**

It also states things the checks did not find, which fails the second condition:

- "What went wrong today?" on a system with errors: it checked the module named
  Office and answered that nothing went wrong.
- "Calls don't work": it checked Video Calls and said there was no problem.
- "how much space and memory do we have left": it gave 88 GB free where the check
  said 120 GB.
- Several answers garble the case of no problem ("nothing was not checked").

The `-loop` design was not measured on the laptop.
