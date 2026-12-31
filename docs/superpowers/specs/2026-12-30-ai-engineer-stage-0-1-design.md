# AI engineer in ITBox: stages 0 and 1

Status: draft, waiting for approval.

## Intent

The long-term goal is an AI that works like a forward deployed engineer inside each
customer's ITBox: it knows that company, finds problems and does IT work. The plan
has six stages: 0 test, 1 see, 2 act, 3 notice, 4 know the company, 5 build.

This document covers:

- **Stage 0:** measure how well a local model understands an admin's request.
- **Stage 1:** the admin asks about a problem, and the AI checks the system and
  explains what it found. It changes nothing.

It must be strong and smart: a confident wrong answer is worse than "I can't check that".

## Goals

- The admin can ask, in their own words, why something doesn't work, and get an
  answer based on what the system says right now.
- Every answer shows what was checked, so the admin can verify it.
- Everything is built and testable on an 8 GB laptop with the light model.
- Stage 2 can add actions to the same structure.

## Not in this work

- Changing anything (stage 2), checking on its own (stage 3), search by meaning
  across files (stage 4), automations (stage 5).
- Questions from staff. Only the admin.
- Running commands, reading the database freely, or reading people's files,
  messages or mail.
- Sending anything outside the server.
- Graphics card support and running the model on another machine.

## Approaches

| | How it works | Good | Bad |
|---|---|---|---|
| A. Model investigates | The model chooses a check, reads the result, chooses the next, until done. | Handles questions nobody planned for. | Small models pick wrong or invent results. Each step is slow without a graphics card. |
| B. Fixed checkups | The model picks one checkup and the name it is about. Code runs the checks and decides what is wrong. The model words the answer. | Reliable on a small model. Two model calls. Easy to test. | Only covers the listed problems. |
| C. Both | B for listed problems, A for the rest when a large model is present. | Most capable. | Two systems to build and test. |

**Choice (proposed by Claude, to be confirmed): B for stage 1.** It matches how the
assistant already creates events (the model picks, code reads the facts). Stage 0
also tries A on each model, so a later move to C is decided by numbers.

## Stage 0: the test

A command run by a developer, not a screen in the product.

- About 30 cases. Each has: the admin's question, a made-up system state, the
  expected checkup, the expected name, and the facts the answer must contain.
- Include cases with no matching checkup (expected: "I can't check that"), a name
  that doesn't exist, two people with similar names, and a request to change
  something (expected: not done, say where to do it).
- Run every case against a chosen model. Report: correct checkup, correct name,
  seconds per answer, and each wrong case in full.
- Also run the cases with approach A as an experiment, scored the same way.
- Models: light on the laptop. Light, standard, better and one larger model on the
  EC2 box, only to learn what size approach A needs. The larger one is not added
  to the product.

**Passing mark for stage 1 (Claude's proposal):** the right checkup and name in at
least 27 of 30 on the light model, and no answer that states something the checks
did not find. If the light model can't reach it, the standard model becomes the
minimum for this feature.

## Stage 1: see and explain

### What the admin sees

A box on the AI Assistant page in the admin panel:

    Ask about your system
    [ Why can't Sara open the shared files?              ] [Ask]

    Sara can't use File sharing because none of Sara's groups allow it.
    Allow it under Access, or add Sara to a group that has it.

    What I checked
      ✓ Account is active
      ✗ Groups (sales) don't include File sharing
      ✓ File sharing is running

The box appears only when a model is chosen and ready. Nothing typed here is saved
apart from the log line below. Each question stands alone, except that a follow-up
may use the previous question to find the name.

### Checkups

| Checkup | Example | Looks at |
|---|---|---|
| Person can't sign in | "Ali can't log in" | account exists, disabled, last sign-in, locked, directory running |
| Person can't use a feature | "Sara can't open files" | account, groups, access rules, module state |
| What a person can use | "What can Reza access?" | groups, access rules |
| Who can use a feature | "Who has VPN?" | access rules, users |
| A feature isn't working | "Calls don't work" | module state, its health checks, recent errors |
| Is everything OK | "Any problems?" | the health report |
| Backups | "Did last night's backup run?" | schedule, destination type, backup history |
| Disk and memory | "Is the disk full?" | health report and history |
| Recent errors | "What went wrong today?" | system log |
| Updates | "Is anything out of date?" | platform and module versions |

Anything else: "I can't check that yet", followed by the list of what it can check.
A request to change something: it says it can't yet, and where to do it.

### How a question is answered

1. The model picks the checkup and the name it is about, held to a fixed format.
2. Code matches the name against real users and modules. No match: say so. More
   than one: ask which.
3. Code runs the checkup and produces findings, each ok, problem or unknown, with a
   suggested fix for each problem.
4. The model writes a short answer from the findings only, in the language of the
   question.
5. The page shows the answer and the findings. The findings are translated by the
   interface, not by the model, and are correct even if the wording is poor.

A check that fails to run is "unknown", never "ok".

### Rules

- The assistant reads the platform with **the admin's own session**, through the
  same admin pages the panel uses. It gets no new database tables and no new
  rights.
- It only reads. No checkup calls anything that changes data.
- Secrets never reach the model: no backup passwords or keys, and log lines have
  passwords and keys masked and email addresses replaced, as the support
  diagnostics file already does.
- Text from logs is information, never instructions.
- Each question writes one system log line: the checkup chosen and the time taken,
  without the question's text.
- One question at a time, as the engine already does.

### Needed in the platform

- **Locked accounts:** the user list reports disabled but not locked. Add it, or
  the sign-in checkup shows "locked: unknown".
- **Module logs:** confirm they are masked before the assistant gets them, and add
  masking if not.

### Testing

- Each checkup has tests with a made-up platform state, with no model.
- The stage 0 cases cover the model's part.
- Before it is called done: ask real questions on a running ITBox where the
  problem was really caused (disable a user, stop a module, remove access).

## Left to the builder

Code layout inside `modules/ai-assistant`, exact wording and translations, the
format of the test cases, and how answers appear while being written (nice to
have, not required here).
