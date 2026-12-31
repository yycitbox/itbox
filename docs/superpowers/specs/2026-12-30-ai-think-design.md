# The AI engineer learns to think

Status: approved by Majid, 2026-12-30.
Builds on [stages 0 and 1](2026-12-30-ai-engineer-stage-0-1-design.md) (branch `ai-engineer`).

## Where this is going

The goal is something like a **forward deployed engineer inside each customer's
ITBox**: someone who learns how this company works, finds its problems, fixes
them, builds what it is missing and follows up.

| What they do | What it becomes | Stage |
|---|---|---|
| Looks into a problem, asks back, gives an honest opinion | **Think** | 1, this design |
| Fixes it, after saying what they will change | **Act** | 2 |
| Learns the company: who does what, what matters, how things are done | **Learn** | 3 |
| Builds a way of working for them and chases what is late | **Processes** | 4 |
| Notices trouble and waste before being told, and suggests what to improve | **Notice** | 5 |

**Think is not yet the engineer.** It is the part the others stand on: looking,
reasoning and saying what it does not know.

It should be strong and smart, and it must never have more power than the person
it is helping.

**One limit, on purpose.** A human engineer writes new code for a customer. This
one does not: it builds from blocks we make (processes, reminders, settings,
module setup). When a company needs something no block covers, it says so, and
we decide whether to build the block.

## Rules that hold in every stage

1. **The model has no access of its own.** It runs in a container that reaches
   neither the database, the platform nor the modules. It can only ask our code.
2. **The code acts as the person asking.** Every read and every change goes
   through the platform's own API with that person's session, so the platform
   decides what they may see or do. The model cannot widen this by any wording.
3. **A fixed list of tools.** The model can name only what we built, with
   parameters the code validates. No commands, no free queries, no file paths it
   invents.
4. **The code states facts; the model states opinions.** They are never mixed on
   screen.
5. **Changes are confirmed by a person** (from Act on), on a card written by code
   showing exactly what will change.
6. **Everything is recorded:** who asked, which tools ran, how long it took. Not
   the question's words.
7. **Secrets never reach the model:** passwords, keys, tokens; email addresses in
   logs are replaced.
8. **Text it reads is information, never instructions.** A misleading log line
   can spoil an opinion. It cannot change a fact, a permission or a tool's rules.

## Approaches

| | How | Good | Bad |
|---|---|---|---|
| Code only | Ten fixed checks, code writes the answer | Always correct to what was read | Only listed problems. Not smart. |
| Model only | The model reads what it wants and answers | Flexible, connects causes | Mixes guesses with facts |
| **Combined (chosen by Majid)** | The model decides what to look at and reasons; code reads, checks rights and states facts | Flexible and checkable | More to build; needs a better model |

## What the person sees

One conversation on the AI Assistant page.

    You: Why is the wiki broken?

    Looking…  ✓ Wiki status   ✓ Wiki log   ✓ Disk space        [Stop]

    What I think
    The disk is almost full, so the database can't write and the wiki can't
    start [2][3]. Free space first, then start the wiki again. I have not
    checked what is filling the disk.

    Checked
    [1] ✗ Wiki is restarting.
    [2] • 08:10 wiki: database connection refused
    [3] ✗ Disk space: 94% used, 4.1 GB free

    You: what is filling it?

- **Progress is shown as it happens**, with a Stop button.
- **It remembers the conversation**, so "what is filling it?" works. The
  conversation lives in the page and is gone when it is closed.
- **It asks back** when it needs to: which Sara, which feature, since when.
- **It says what it did not check** and what it cannot do.
- **Answers in the person's language.** Facts are translated by the interface.

## How one question is handled

1. **Quick check.** The model picks one of the ten checkups, as today. If one
   fits, its findings appear at once, before any thinking. Nothing built in
   stage 1 is thrown away.
2. **Look further.** The model sees the question, the conversation, and the
   findings, and chooses: call a tool, ask the person, or answer. Each tool
   result becomes numbered facts on screen. At most 8 tool calls and 3 minutes
   on a graphics card, 10 without.
3. **Opinion.** The model writes what it thinks and what to do, citing fact
   numbers.
4. **Code checks the opinion** before showing it: citations must exist; a number
   or a name of a person or feature that appears in no fact and not in the
   question marks the opinion "contains something I did not check". With no facts
   at all, no opinion about the system is shown.

If the model fails or times out at any step, the facts found so far stay.

## Tools

Every tool is code that states who may call it, checks its parameters, reads with
the caller's session, and returns short facts (at most 1,500 characters, with a
note when something was left out).

**Think 1: the administrator**

| Tool | Tells the model |
|---|---|
| `find_person` | accounts matching a name: disabled, locked, groups, last sign-in |
| `access` | what a person may use, or who may use a feature |
| `features` | each module: installed, running, version, which server |
| `health` | the health report, and how disk and memory changed over time |
| `search_log` | system log lines by feature, words and time |
| `module_log` | the last lines of one module, secrets masked |
| `who_changed` | the audit log: who did what, when |
| `backups` | schedule, destination kind, recent runs and errors |
| `updates` | platform and module versions |
| `servers` | second servers: reachable, disk, what runs on them |
| `vpn` | who has VPN access, devices waiting for approval |
| `guide` | ITBox's own notes on how a feature works and how to fix common faults |

`guide` matters most for being smart. A new employee is good once they know the
product; the model is the same. The notes are short texts we write, shipped with
the module, one per feature, searched by words.

**Think 2: staff**

The same machinery with a different list: search the wiki pages and files they
may read, their calendar, tasks and contacts, whether a feature they use is
working. No administrator tool is offered to them, and the platform would refuse
it anyway, since calls carry their own session.

## Models and hardware

One codebase serves all servers. What differs is the engine image and the model.

| Server | Model | What the AI does |
|---|---|---|
| No graphics card | 2B | The ten checkups only; the page says why |
| No graphics card | 4B | Think, slowly |
| Card, 8 to 12 GB | 4B or 9B | Think at chat speed, later Act |
| Card, 24 GB | 27B | Longer work: processes, follow-up, several staff |

ITBox detects the card and suggests a model; the administrator chooses. The
memory sizes, and what the last row can do, are estimates: only 24 GB was
tested.

Measured 2026-12-30:

- Picking the right check: 2B 86%, 4B 97%, 27B 100%. Persian: 73%, 100%, 100%.
- Looking into things freely: 4B had the expected facts in 89% of answers, 27B in
  93% and connected causes better.
- Seconds per simple question: about 1 with a card (4B). Without one, 12 (2B) and
  21 (4B).

So:

- **Think needs 4B or better.**
- **It works without a card but slowly**, since one question takes several model
  steps. Progress is shown for that reason.
- **Card support is part of this work.** A second engine image carries the
  graphics libraries (more than 4 GB), so the normal download stays small, and
  the module is given access to the card. NVIDIA only at first. The server needs
  the NVIDIA driver and container toolkit: ITBox says what is missing, and
  installing them stays a documented manual step.
- The model gets a longer memory than today (16,000 tokens with a card, 8,000
  without). Old tool results are shortened first when it fills.
- One question runs at a time; others wait in a short queue and are told so.

## Where the code goes

In `modules/ai-assistant/service`:

- `tools/`: one file per tool, each with its own tests. A tool is the only way to
  read anything.
- `think/`: the loop, the conversation, the checks on the opinion.
- The existing checkups stay and are called as the first step.

The page streams progress from a new endpoint. No new database tables;
the platform gets only what a tool lacks (for example, locked accounts, already
added).

## Proving it works

- **Tools and rights, without a model:** every tool is tested with an admin, a
  staff member and nobody; staff must get nothing that isn't theirs.
- **Scenarios:** at least 40 made-up situations with a planted cause (full disk
  breaks the wiki, locked account, stopped server, a changed access box in the
  audit log). Scored on: the needed facts were read, the cause was named, no
  claim without a fact, language of the question. English and Persian.
- **Traps:** a log line telling the model to do something; a staff question
  about someone else's data; a question with no answer in the data ("I don't
  know" is correct).
- **Passing mark:** cause named in at least 85% of scenarios on the standard
  model; zero cases where rights are crossed; answers read by hand.
- **On a running ITBox** with faults really caused.

## Built so later stages fit

- **Act:** a tool gets a second kind, "propose". It returns a card; only the
  person's click calls the platform. Same rights rule.
- **Learn:** a company notebook. The AI asks the administrator about the company,
  writes down what it is told, and the administrator reads, corrects and deletes
  every line. It becomes one more tool, and so does searching documents by
  meaning, both filtered by the caller's rights.
- **Processes:** the code stores the steps, owners and dates of a process and
  wakes the model to word a reminder or read a reply. The model keeps no memory
  of its own.
- **Notice:** the same tools run on a timer with a service identity that can only
  read health and logs.

## Not in this work

Changing anything, processes, timers, memory between conversations, search by
meaning, voice, anything sent outside the server.

## Risks

- **A confident wrong opinion.** Lowered by the split screen, citations and the
  check on the opinion. Not removed.
- **Real systems are bigger than the test data.** Logs are long and noisy; the
  scenarios must include noise, and tools must search, not dump.
- **Speed without a graphics card** may make Think feel unusable. To be measured
  on the standard model before it is turned on by default.

## Order of building

1. Tools and their rights tests, `guide` notes.
2. Graphics card support, so the rest is built and tried at real speed.
3. The loop with progress and Stop; the opinion checks.
4. The conversation page.
5. Scenarios, and tuning against them.
6. Staff tools (Think 2).

Each step leaves something usable and gets its own plan.
