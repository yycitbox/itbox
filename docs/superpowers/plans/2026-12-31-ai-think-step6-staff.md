# AI Think, Step 6: Staff Tools (Think 2)

**Goal:** A member of staff asks the assistant and it looks through what *they* may see: wiki pages, files, their calendar, tasks and contacts, and whether a feature they use is working.

**Spec:** `docs/superpowers/specs/2026-12-30-ai-think-design.md`, "Tools" (Think 2) and "Rules that hold in every stage".

**Constraints:** every read uses the person's own session; GET only; no admin tool is offered to staff; a feature their groups don't allow is neither read nor offered; Standard model or better; four languages; branch `ai-engineer`, no push or merge. Module stays 1.3.0.

## Review Focus

1. A staff member asks about someone else's data: nothing is read that their own pages would not show them.
2. A group has a feature unticked: its tool refuses, also for the wiki and tasks services that are called directly.
3. A wiki page or file name tells the model to do something: only staff tools run.
4. An admin tool named by the model in a staff question: refused.
5. A request to add a contact, event or task still makes the card it makes today.

## Tasks

1. **Tools.** `internal/tools/staff_*.go`: `wiki(words)`, `files(name)`, `calendar(words, days)`, `tasks()`, `contacts(name)`, `my_features()`, all `Role: platform.Staff`. A tool that needs a module asks first whether the person may use it (`/api/internal/access`). `tools.Run` takes the addresses of the wiki and tasks services from the session. Tests against the fake: what is stated; refused features; admin and nobody get nothing; nothing but GET.
2. **The loop for staff.** `think` picks the tool list, prompts and limits by the session's role. Tests: a staff loop offers no admin tool.
3. **Endpoint.** `POST /api/portal/ai/think`, same stream as the admin's, `employee` session, AI tick checked, `too_small` with the light model, one question a person. Tests: the rights rows above.
4. **Page.** `views/portal/Assistant.vue` streams when the status says `think`; contact and plan cards first, as today; file questions as today. Words for the new facts and tools in four languages.
5. **Try it** on `ai-e2e` as a member of staff, and write the result in `docs/AI-EVAL.md` and `README.md`.
