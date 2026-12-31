# AI Chat History Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Save every AI chat until its owner deletes it, with a chat list and a better chat screen, for staff and admin.

**Architecture:** A new `chats` package in the AI module owns two tables. The existing ask/think routes save each exchange and build the model's history from it; new routes list, open, rename and delete. The web app gets a shared chat list used by the staff page and the admin ask box.

**Tech Stack:** Go (net/http, pgx), Postgres, Vue 3 + TypeScript, vue-i18n, vitest.

**Spec:** `docs/superpowers/specs/2026-12-31-ai-chat-history-design.md`

## Global Constraints

- Owner is `staff:<username>` or `admin:<email>`, taken from the session only, never from the request.
- Another owner's chat, and a missing one, both answer 404 `no_chat`.
- Title: first question, cut to 60 characters (runes). Saved fact texts: cut to 300.
- History for the model comes only from saved messages of that chat; the `history` request field is removed.
- Kept until deleted: no expiry, no cap. The list returns 50 at a time.
- Saving must never lose an answer: on a save failure the answer still goes out, marked not saved.
- Never render an answer with `v-html`.
- New text in `en`, `es`, `fr`, `fa`; layout uses logical CSS properties (Persian mirrors).
- Branch `chat-history`. Add files by path, never `git commit -a`. Leave the deletion of `services` and `docs/superpowers/specs/2026-12-29-connection-check-design.md` alone. No attribution trailers. No push.
- Go tests: `sh $SCRATCH/gotest.sh` (throwaway `ai-testdb`). Core tests: same image and database, `-w /repo/backend`. Web tests: copy `frontend/{src,tests}` into `$SCRATCH/web`, then `docker run --rm -v $SCRATCH/web:/w -w /w node:22-alpine sh -c "npm ci --silent && npm test --silent && npm run build"`.

## Review Focus

- The ITBox page is often plain HTTP on a LAN, where `navigator.clipboard` does not exist: Copy must still work (Task 4).
- Clicking another chat, or New chat, while an answer is still coming: the late events must not appear in the chat now shown (Task 4).
- A chat deleted (here or in another tab) while its answer is being made: no error, nothing comes back (Tasks 1, 2).
- A reused username: the new account must not see the old person's chats (Task 3).
- A chat whose saved detail holds codes this page does not know (older or newer version): it still opens (Task 4).

---

### Task 1: Store chats

**Files:**
- Create: `modules/ai-assistant/service/internal/dbx/migrations/0002_ai_chats.sql`
- Create: `modules/ai-assistant/service/internal/chats/chats.go`
- Test: `modules/ai-assistant/service/internal/chats/chats_test.go`
- Modify: `modules/ai-assistant/manifest.yaml` (`tables: [ai_settings, ai_summaries, ai_chats, ai_messages]`)

**Interfaces:**
- Produces:
  - `type Store struct{ DB *pgxpool.Pool }`
  - `type Chat struct { ID int64; Title, File string; Updated time.Time }` (json `id,title,file,updated`)
  - `type Detail struct { Steps []string; Facts []think.Fact; Sources, Passages json.RawMessage; Partial, Unchecked, General bool; Code, Card string }` (json `steps,facts,sources,passages,partial,unchecked,general,code,card`, all `omitempty`)
  - `type Message struct { ID int64; Question, Answer string; Detail Detail; State string; Created time.Time }` (json `id,question,answer,detail,state,created`)
  - `var ErrNotFound error`; `const Working, Done, Stopped, Failed = "working", "done", "stopped", "error"`
  - `Start(ctx, owner string, chat int64, file, question string) (Chat, int64, []Message, error)`: chat 0 creates; returns the new message's id and the chat's earlier messages (last 6, oldest first). An existing chat keeps its own `file`.
  - `Finish(ctx, message int64, answer string, d Detail, state string) error`: sets the chat's `updated_at`; a deleted message is not an error.
  - `List(ctx, owner string, offset int) (chats []Chat, more bool, err error)`: newest first, 50.
  - `Get(ctx, owner string, chat int64) (Chat, []Message, error)`; `Rename(ctx, owner, chat, title) error`; `Delete(ctx, owner, chat) error`; `Recover(ctx) error` (working → stopped).

- [ ] **Step 1: Migration.** `ai_chats(id BIGSERIAL PRIMARY KEY, owner TEXT NOT NULL, title TEXT NOT NULL, file TEXT NOT NULL DEFAULT '', created_at, updated_at TIMESTAMPTZ NOT NULL DEFAULT now())`, index on `(owner, updated_at DESC)`; `ai_messages(id BIGSERIAL PRIMARY KEY, chat_id BIGINT NOT NULL REFERENCES ai_chats(id) ON DELETE CASCADE, question TEXT NOT NULL, answer TEXT NOT NULL DEFAULT '', detail JSONB NOT NULL DEFAULT '{}', state TEXT NOT NULL DEFAULT 'working', created_at TIMESTAMPTZ NOT NULL DEFAULT now())`, index on `chat_id`. Use `IF NOT EXISTS`.
- [ ] **Step 2: Write failing tests** (schema-per-test as `newFixture` does, then `dbx.Migrate`):
  - `TestStartAndReadBack`: a 100-rune question gives a 60-rune title; a second `Start` on the chat returns the first message as history; `Get` returns both.
  - `TestOnlyTheOwner`: `staff:ben` and `admin:boss@example.test` get `ErrNotFound` from `Start`, `Get`, `Rename`, `Delete` on `staff:ann`'s chat, and do not see it in `List`.
  - `TestFinishAfterDelete`: `Delete`, then `Finish` returns nil; no rows in `ai_messages`.
  - `TestSavedFactsAreCut`: a fact param of 1000 runes reads back as 300.
  - `TestListPages`: 51 chats → 50 and `more`, then offset 50 → 1 and not `more`; finishing an old chat moves it first.
  - `TestRecover`: a working message reads back `stopped`.
- [ ] **Step 3: Run** `sh $SCRATCH/gotest.sh ./internal/chats/`. Expected: FAIL (undefined).
- [ ] **Step 4: Implement** `chats.go`.
- [ ] **Step 5: Run** the same. Expected: `ok`.
- [ ] **Step 6: Check** `platform.Finding`'s param types are all cut, and `backend/internal/moduledb` grants the two new sequences (it grants those of listed tables).
- [ ] **Step 7: Commit** `AI assistant: keep chats in the module's database`.

### Task 2: Save from the ask routes, and serve the chats

**Files:**
- Create: `modules/ai-assistant/service/internal/app/history.go`, `history_test.go`
- Modify: `internal/app/{app.go,api.go,staffthink.go,think.go,summaries.go}` and the existing tests that send `history`

**Interfaces:**
- Consumes: Task 1.
- Produces (HTTP, staff under `/api/portal/ai`, admin under `/api/ai`):
  - `GET …/chats?offset=N` → `{"chats":[Chat],"more":bool}`
  - `GET …/chats/{id}` → `{"chat":Chat,"messages":[Message]}`
  - `PATCH …/chats/{id}` `{"title"}` → 204 (trimmed, 1–60 runes, else 400); `DELETE …/chats/{id}` → 204
  - `POST` portal `ask`, `think`, `file-ask`; admin `think`, `check`: take `"chat": <id>` (0 or absent = new).
  - Streams send `{"type":"chat","chat":id,"title":…}` first, or `{"type":"unsaved"}`. JSON answers add `"chat":id,"title":…`, or `"unsaved":true`.
- `App` gets `Chats chats.Store`, set in `New`; `Recover` also calls `a.Chats.Recover`.

Rules for each route:
- Refusals (no session, no access, not ready, busy, too small, bad input) save nothing.
- Unknown or foreign `chat`: 404 `no_chat`, before any model call.
- Streams: `Start` before the first event; `Finish` with `context.WithoutCancel`. Person stopped → `stopped`; model error or timeout → `error` with `Code`; otherwise `done`. `Detail` is collected from the events sent (steps, facts, unchecked, general, `no_facts`, card kind `contact`/`event`/`task`); an `ask` or `opinion` event is the answer.
- JSON routes: `Start` and `Finish` together once the answer is ready (including "nothing found" and a card). History is read first with `Get`.
- History: last 6 (staff think, admin), last 2 (`ask`, `file-ask`, as now). A message with no answer but facts contributes `tools.English` of them joined, cut to 500.
- `file-ask` in an existing chat uses the chat's `file`, not the request's path.
- `check`'s `previous` is the last saved question; a finding list without wording is saved in `Detail.Facts` numbered from 1.

- [ ] **Step 1: Write failing tests** in `history_test.go` with `staffed`/`thinking`:
  - `TestChatIsSavedAndContinued`: `think` as `ann` sends `chat` first; `GET chats/{id}` has question, answer, facts, state `done`; a second question with that id sends the first answer to the model (check `f.sent`).
  - `TestHistoryIsNotTakenFromTheBrowser`: a `history` field in the body never reaches the engine.
  - `TestAnotherPersonsChat`: `ben` and `admin` get 404 on get, patch, delete, and on asking into `ann`'s chat; `f.sent` stays empty. No session → 401; `cat` (no assistant) → 403.
  - `TestFailedAndStoppedAnswers`: engine reply `"!"` → state `error`; request cancelled from `f.before` → `stopped`.
  - `TestPlainAskAndFileAskAreSaved`, `TestAdminChats`.
  - `TestDeletedWhileAnswering`: delete from inside `f.before`; the stream still ends with `done`.
- [ ] **Step 2: Run** `sh $SCRATCH/gotest.sh`. Expected: FAIL in `internal/app`.
- [ ] **Step 3: Implement** the routes and `history.go` (a recorder that wraps `send`, so the stream handlers change in one place each).
- [ ] **Step 4: Run** the same. Expected: all `ok`.
- [ ] **Step 5: Commit** `AI assistant: save each chat and serve the list`.

### Task 3: A removed account's chats

**Files:**
- Create: `backend/internal/api/chats_leave.go`, `chats_leave_test.go`
- Modify: `backend/internal/api/users.go` (next to both `forgetMail` calls, create-user and delete-user)

**Interfaces:**
- Consumes: table `ai_chats` with `owner`.
- Produces: `func (s *Server) forgetChats(ctx context.Context, username string) error`, the same shape as `forgetMail`.

- [ ] **Step 1: Write** `TestDeletingUserForgetsTheirChats`, after `mail_leave_test.go`: no error without the module; with `ai_chats(owner text)` holding `staff:ann`, `staff:ben`, `admin:ann`, only `staff:ann` goes.
- [ ] **Step 2: Run** `go test ./internal/api/ -run Chats`. Expected: FAIL.
- [ ] **Step 3: Implement** (lower-case the name; skip when `to_regclass('ai_chats')` is null).
- [ ] **Step 4: Run** `go vet ./... && go test ./...`. Expected: all `ok`.
- [ ] **Step 5: Commit** `Remove a deleted user's assistant chats`.

### Task 4: The staff chat screen

**Files:**
- Create: `frontend/src/chats.ts`, `frontend/src/components/{ChatList.vue,AnswerText.vue}`, `frontend/tests/unit/chats.test.ts`
- Modify: `frontend/src/views/portal/Assistant.vue`, `frontend/src/locales/{en,es,fr,fa}.json`, `frontend/tests/unit/{assistant,assistantThink}.test.ts`
- Modify: `modules/ai-assistant/service/internal/app/{api.go,contact.go}`: portal status also returns `wiki` and `files`, from the same `/api/portal/modules` call, so examples match what the person has.

**Interfaces:**
- Consumes: Task 2's routes and events.
- Produces:
  - `chats.ts`: `useChats(base: '/portal/ai/chats' | '/ai/chats')` → `{ list, more, current, load(), older(), open(id): Promise<SavedMessage[]>, started(id, title), fresh(), rename(id, title), remove(id) }`
  - `<ChatList :chats :current :more @open @new @rename @remove @older />`
  - `<AnswerText :text />`: paragraphs, `- `/`1.` lists and `**bold**`; everything else as written.

Screen (spec "The screen"): list at the side, grouped Today / Earlier, "..." → Rename / Delete (asks once); hidden behind a button on a narrow screen. Chat fills the window height, messages scroll, input fixed at the bottom; Send becomes Stop while working. Empty chat: one line and 3–4 clickable examples chosen by the status flags; the three hint paragraphs go. Question in a bubble, answer as plain text, `[n]` marks muted. Copy under each answer. Saved card → one line. `unsaved` → one line under the answer. The open chat is in the address (`?chat=<id>`), so reload and Back work; `?file=` still starts a chat about that file.

- [ ] **Step 1: Write failing tests** in `chats.test.ts`:
  - lists chats and opens one: question, answer, "What I checked" and "From:" shown; a follow-up posts `chat: id` and no `history`
  - a new question takes the id from the `chat` event and the chat appears first in the list
  - New chat empties the screen and posts no id
  - rename sends PATCH; delete asks, sends DELETE, and empties the screen if it was open
  - events arriving after another chat was opened are not shown
  - a saved card shows a line and no Save button; an unknown fact code and tool still opens
  - `AnswerText` with `<img src=x>` and `**a**` renders text and one `<strong>`
  - Copy works with `navigator.clipboard` undefined (`document.execCommand('copy')` called)
  - a 404 `no_chat` shows "This chat was deleted" and starts a new one
- [ ] **Step 2: Run** the web tests. Expected: FAIL in `chats.test.ts`.
- [ ] **Step 3: Implement.** Opening a chat or New chat aborts the running request. Update the old tests only where the request body or hint text changed.
- [ ] **Step 4: Run** web tests and build, and `gotest.sh`. Expected: all pass.
- [ ] **Step 5: Commit** `Assistant page: chat list and a new chat screen`.

### Task 5: The admin ask box

**Files:**
- Modify: `frontend/src/components/AiCheck.vue`, `frontend/src/locales/*.json`, `frontend/tests/unit/{aiCheck,aiThink}.test.ts`

**Interfaces:**
- Consumes: `useChats('/ai/chats')`, `ChatList`, `AnswerText`.

"Start over" becomes New chat; the in-memory `history` and `previous` go; check results keep their look.

- [ ] **Step 1: Write failing tests:** lists and reopens an admin chat with its findings; a follow-up posts `chat`; New chat posts none.
- [ ] **Step 2: Run** web tests. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** web tests and build. Expected: all pass.
- [ ] **Step 5: Commit** `Admin assistant: keep its chats too`.

### Task 6: See it work in a real browser

No GPU server is needed for this: use the laptop test install (`ai-e2e`) with the smallest model, building images on the laptop. It is slow and can't run many modules at once; answer quality is not being judged here.

- [ ] **Step 1:** Build core and AI images, update the `ai-e2e` install (module migration must apply with the module's own database login).
- [ ] **Step 2:** Playwright, two staff users and the admin: ask, leave, come back, continue; reload keeps the chat; rename; delete; the other user and the admin see nothing; restart the AI service during an answer → shows stopped; phone width; Persian. Screenshots into `$SCRATCH/shots`, and look at each.
- [ ] **Step 3:** Delete a test user and confirm their rows are gone.
- [ ] **Step 4:** Fix what is found (test first), then stop `ai-e2e` and remove `ai-testdb`.
- [ ] **Step 5:** Report what was and was not tried. A GPU run with the large model stays for later, with the user.
