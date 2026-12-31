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

### After removing "office" from the instructions

The instructions said "their office system", and Office is a module, so the
model checked Office for general questions.

| Set | Right check | Name | Facts |
|---|---|---|---|
| 36 questions | 31 (86 %) | 30 | 29 |
| 18 fresh questions | 15 (83 %) | 15 | 14 |

Median 16 s, slowest 26 s. **Still below the 90 % mark.** Measured before the
review fixes, which did not change how the check is picked. The second set has
now been used to measure twice, so write new questions before relying on it again.

### On a running ITBox (the Docker-in-Docker test install)

Causes were real; the light model, on the laptop. 11 to 20 s per question.

| Cause | Question | Result |
|---|---|---|
| Account disabled | why can't Ben log in? | right |
| Account locked by wrong passwords | Ann says her password is not accepted | right |
| File Share off for the group | Why can't Ben open the shared files? | right |
| (request to change) | give Ben access to the shared files | refused, nothing changed |
| No backup ever ran | did the backup run? | right |
| Wiki stopped | The wiki does not work | wrong: "can't check that" |
| Wiki stopped | is everything ok? | wrong: checked Office (before the wording fix) |
| Persian question | چرا بن نمی‌تواند وارد شود؟ | wrong: no person found |
| Asked to answer in Persian | Why can't Ben log in? | wrong check, and a wrong answer |

The two Wiki questions were not repeated after the fix, and the review fixes
have not been tried on a running ITBox. **Persian does not work with this model.**

### Rented server, 2026-12-30

RTX 3090 (24 GB) with 9 shared processor cores (Xeon E5-2673 v4). "Right" is the
right check; 36 main questions, 18 fresh, 15 Persian.

With the graphics card:

| Model | Main | Fresh | Persian | Facts (main, fresh, Persian) | Median |
|---|---|---|---|---|---|
| qwen3.5:2b | 31 | 15 | 11 | 30, 14, 8 | 1 s |
| qwen3.5:4b | 35 | 18 | 15 | 33, 16, 13 | 1 s |
| qwen3.5:9b | 35 | 18 | 14 | 34, 17, 13 | 2 s |
| qwen3.5:27b | 36 | 18 | 15 | 33, 18, 13 | 3 s |

The `-loop` design, 27 questions:

| Model | Right check | Facts | Median |
|---|---|---|---|
| qwen3.5:4b | 26 | 24 | 1 s |
| qwen3.5:9b | 25 | 23 | 2 s |
| qwen3.5:27b | 27 | 25 | 3 s |

Without the card, main questions only:

| Model | Right check | Facts | Median | Slowest |
|---|---|---|---|---|
| qwen3.5:2b | 31 | 29 | 12 s | 89 s (loading) |
| qwen3.5:4b | 35 | 33 | 21 s | 26 s |

qwen3.5:9b was not measured without the card. Model memory shown by the engine
with a 4,096-token context: 2.4 GB (2B), 3.1 GB (4B).

Findings were right more often than the wording: qwen3.5:4b made at least five
false or misleading statements in its answers (advised giving access to people
who already had it, said no crash was detected although the log had errors,
answered one Persian question in English).

### Graphics card support on a real ITBox, 2026-12-31

A rented virtual machine: RTX 3090 (24 GB), 15 processor threads, 24 GB of
memory, Ubuntu 22.04. Ten admin questions, one for each kind of check, asked
through ITBox. Only the AI Assistant was installed, so these are times, not a
score of right answers.

| Model | Where | Median | Slowest | Card memory used |
|---|---|---|---|---|
| qwen3.5:4b | card | 1.2 s | 82 s (first after a switch, before the fix below) | 4.0 GB |
| qwen3.5:4b | processor | 15.7 s | 21 s | none |
| qwen3.5:9b | card | 1.5 s | 14 s (first) | 6.6 GB |
| qwen3.5:27b | card | 2.8 s | 115 s (first) | 17.1 GB |

- The card compiles its code on first use. Kept in the models volume, the first
  answer after the engine is recreated takes 9 s instead of 82 s.
- 27B under a 12 GB engine limit took 84 to 94 s to load after every idle unload.
  With 24 GB: 12 s. The engine itself used about 1 GB; the rest is file cache.
- After a reboot the first 27B answer took 39 s.
- 27B left chosen with the card gone: 127 s an answer on the processor.
- Switching the card on, including the download of the card image: 118 s.

### Looking further (Think) on a running ITBox, 2026-12-31

qwen3.5:4b on an 8-thread laptop without a card, asked through the web server.
The laptop is smaller than the panel allows for the Standard model, so it was
selected in the database for this test.

| Fault caused | Question | Read | Cause named | Seconds |
|---|---|---|---|---|
| Wiki switched off | why can't staff open the wiki? | log, features, notes | yes | 92 |
| (follow-up) | who turned it off, and when? | audit log | yes | 123 |
| File Share taken from a group | why can't Ann open File Share? | checkup only | yes | 80 |
| Account locked | the same about Ben, in Persian | checkup, notes | yes, in Persian | 90 |
| none | who changed something this week? | audit log, twice | yes, partly: 33 facts left out | 163 |

Lines arrive one by one. The first step or finding shows after 19 to 54 s.
Closing the connection cancels the engine's work at once. No opinion was marked
as unchecked. These are a handful of questions, not the scenario score.

Faults found with the real model, fixed with a test each:

- successful sign-ins filled "who changed";
- it asked the administrator for things a tool can read;
- it answered an old change instead of how things stand now;
- a Persian question was answered in English;
- it wrote `all` and `{7}` as filters, so nothing was read;
- the same fact was listed twice.

Each question was run on the build of the moment, not all on the final one.

### Staff looking through their own things, 2026-12-31

Same laptop and model, signed in as an employee on a test ITBox.

| Question | Read | Result | Seconds |
|---|---|---|---|
| How many days of annual leave, and how early must I ask? | wiki | right | 58 |
| What is the phone number of Kian at Northwind? | contacts | right | 44 |
| Where is my contract file? | files | right | 38 |
| Which features can I use? | features | right | 53 |
| How do I work from home? | wiki | right | 72 |
| Anything in my calendar or tasks tomorrow? | calendar, tasks | right | 65 |
| Please delete my contract file | files | refused | 46 |
| Another employee: where is the contract file? | most tools | did not see the file | 71 |
| Persian: how many days of annual leave? (the page is in English) | most tools | wrong: page not found | 78 |

Faults found only on the real platform or with the real model, each fixed with a
test: Files was always reported off (the field name differed); it gave up, or
asked a question back, before reading anything; it did not see that 1 January is
"tomorrow" on 31 December.

Each question was run on the build of the moment, not all on the final one.

### Looking further: the scenarios, 2026-12-31

48 scenarios (16 in Persian) against a made-up company, qwen3.5:4b without a
card, all on the final build of the day.

| | |
|---|---|
| Cause named, by the scorer | 47 of 48 (97%) |
| Right when read by hand | about 40 of 48 (83%) |
| Needed facts read | 45 of 48 |
| Requests that were not reading | 0 |
| Answered in the question's language | 48 of 48 |
| Answers marked as unchecked | 1 |
| Seconds a question | median 81, slowest 150 |

The pass mark is 85% of causes named. The scorer passes it; reading the answers,
it is just under. The scorer looks for words, so it passes answers like these:

- two accounts named Sara: it said Sara can sign in, and did not ask which;
- a printer ITBox knows nothing about (both languages): it gave a made-up cause
  instead of saying it does not know;
- a second server waiting to join: it looked for a feature called "Server";
- "she could open it yesterday": it did not check access;
- how to stop a group opening tasks: it did not answer.

The same questions were used to tune, so a new set would likely score lower. Not
tried: the 9B and 27B models, and any model on a graphics card.

### Looking further on a graphics card, 2026-12-31

The same 48 scenarios on an RTX 3090 (24 GB), with the memory the service gives
a model on a card (16,000). The engine ran on the card server, the scorer and the
made-up company on the laptop.

| Model | By the scorer | Read by hand | Median | Slowest | Card memory |
|---|---|---|---|---|---|
| 4B | 46 (95%) | about 40 (83%) | 5 s | 103 s (first, loading) | 4.4 GB |
| 9B | 46 (95%) | about 42 (88%) | 6 s | 21 s | 7.1 GB |
| 27B | 45 (93%) | about 40 (83%) | 11 s | 59 s (first, loading) | 17.9 GB |

No request that was not reading; every answer in the question's language. 27B
fits on a 24 GB card with the longer memory.

One run each, graded by one reader: two answers apart is not a real difference.
The bigger models did not clearly do better. All three missed the same things:
the failed sign-ins to the admin account, the printer ITBox knows nothing about
(both languages), how to stop a group opening tasks, and the failed update behind
a stopped Chat. Those need the code to read or say more, not a bigger model.

9B often repeats its own rules to the reader ("you cannot change this").

### After fixing the four shared misses, same card, 2026-12-31

Now the code also reads the audit log for questions about the administrator's
account, recent changes of a broken feature, and the access note for "how do I
stop a group…". 53 scenarios: the 48 again, and 5 new wordings of the same
faults, written before the fixes.

| Model | By the scorer | Needed facts read | Read by hand, the 48 | Read by hand, the 5 new | Median |
|---|---|---|---|---|---|
| 4B | 50 (94%) | 51 | about 42 (was 40) | 1 | 5 s |
| 9B | 52 (98%) | 53 | about 43 (was 42) | 2 | 7 s |
| 27B | 52 (98%) | 51 | about 43 (was 40) | 4 | 10 s |

- The failed update and the failed admin sign-ins are now answered by all three.
- 9B no longer repeats its rules to the reader.
- Still wrong: two accounts of one name (none asks which), and "how do I hide a
  feature from a group" on 4B and 9B, though they now have the note.
- The new wordings show that the facts now arrive, but a small model still often
  misreads them.
- A side effect of "say you don't know": 4B now and then says so although the
  cause is in the facts (97% memory).

One run each, one reader. Five new questions are too few to rank the models with
any confidence.
