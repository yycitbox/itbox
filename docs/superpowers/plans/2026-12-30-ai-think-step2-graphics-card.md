# AI Think, Step 2: Graphics Card Support Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** On a server with an NVIDIA card the administrator can switch the AI Assistant onto it, sees what is missing when it cannot be used, and gets a model suggested for the card.

**Architecture:** Only the platform can change how a module's containers run, so it does the detecting and the switching. A module's manifest names the service that can use a card and the image to run it with; when the switch is on, the platform adds a Compose override (the file it already writes for second servers). The image is Ollama's own full image, so nothing new is built or published. The AI module reads the card from the platform and suggests models by it.

**Tech Stack:** Go (platform and module), Docker Compose override, NVIDIA Container Toolkit, Vue 3 + vue-i18n.

**Spec:** `docs/superpowers/specs/2026-12-30-ai-think-design.md` (section "Models and hardware")

## Global Constraints

- NVIDIA only. The driver and the container toolkit are installed by hand; ITBox says which is missing and never installs them.
- A server without a card behaves exactly as today and downloads nothing extra.
- The normal engine image is unchanged. The card image is `ollama/ollama:0.40.17`, the same version as the normal one.
- A card that cannot be used must never leave the assistant stopped: it runs on the processor and the system log says why.
- Only an administrator sees or changes the switch; changing it is in the audit log.
- The override's `!reset` needs Docker Compose 2.24 or newer. On an older one the start fails and the module falls back to the processor.
- AI module version becomes `1.3.0`. A platform without this feature must still run that module.
- Page text in en, es, fr and fa.
- The longer model memory (16,000 / 8,000 tokens) belongs to step 3, not here.
- Commits on branch `ai-engineer`, under Majid's name only, no attribution trailers. Do not push, merge or tag.
- Never compile on a test server: build images here and copy them over.
- Never touch the uncommitted deletion of `services` or `docs/superpowers/specs/2026-12-29-connection-check-design.md`.
- Test commands, from the repo root, all expected to pass with no `FAIL`:
  - `GOBACK`: `docker run --rm --network host -v "$PWD":/repo:ro -v ai-gocache:/go -e GOFLAGS=-buildvcs=false -e TEST_DATABASE_URL=postgres://postgres:test@127.0.0.1:55432/postgres?sslmode=disable -w /repo/backend golang:1.26 go test ./...` (start the database first: `docker run -d --name ai-testdb -p 127.0.0.1:55432:5432 -e POSTGRES_PASSWORD=test postgres:16-alpine`)
  - `GOAI`: the same with `-w /repo/modules/ai-assistant/service`
  - `WEB`: `docker run --rm -v "$PWD/frontend":/src:ro -v ai-fe:/w -w /w node:24-alpine sh -c 'cp -r /src/src /src/tests /src/*.json /src/*.ts /src/index.html . && npm ci && npm test && npm run build'`

## Review Focus

1. The switch is on and the server has no usable card (restored onto other hardware, driver broken by a system update): the assistant runs on the processor, and the page and log say why (Tasks 1, 2).
2. Not enough disk for the card image (several GB): refused before anything stops, with the space needed (Task 2).
3. The card model (27B) is chosen and the card is then switched off: the page says it does not fit, instead of answering very slowly without a word (Task 3).
4. The switch is pressed while the module is updating or installing: "already being changed", nothing half-written (Task 2).
5. The module is disabled when the switch is pressed: the setting is kept and it stays disabled (Task 2).

---

### Task 1: Run a module's service on the card

**Files:**
- Modify: `backend/internal/modules/manifest.go`, `backend/internal/modules/lifecycle.go`, `backend/internal/modules/reconcile.go`
- Create: `backend/internal/modules/gpu.go`, `backend/internal/modules/gpu_test.go`

**Interfaces:**
- Produces:
  - `type GPU struct { Service, Image string }`; `Manifest.GPU *GPU` (`yaml:"gpu"`, `json:"-"`). `LoadManifest` rejects one with an empty field, or a service not matching `^[a-z0-9-]+$`.
  - `const gpuKey = "ITBOX_GPU"` in the module's stored config, `"1"` when on
  - `func gpuOverride(g GPU) string`
  - `func wantsGPU(manifest *Manifest, config map[string]string, remote bool, usable bool) bool`

The override, exactly:

```yaml
services:
  <service>:
    image: <image>
    build: !reset null
    deploy:
      resources:
        reservations:
          devices:
            - driver: nvidia
              count: all
              capabilities: [gpu]
```

`doInstall` adds it when `wantsGPU`. `ITBOX_GPU` is not a config field, so the existing merge keeps it through updates and reinstalls. If the card is wanted but not usable, or `ComposeUp` with the override fails, render without it, start, and write a `syslog.Warn` for the module. The setting stays on. In reconcile, a module with the setting on that fails to start is rendered again the same way.

`usable` comes from Task 2's detection; in this task it is a `Manager` field `gpuUsable func(context.Context) bool` that tests set.

- [ ] **Step 1: Write the failing tests**

```go
func TestGPUOverride(t *testing.T)   // parses as YAML; service, image, nvidia reservation and the !reset tag present
func TestWantsGPU(t *testing.T)      // true only when manifest has gpu, config says "1", not remote, usable
func TestManifestGPU(t *testing.T)   // empty image or service "a b" -> error; absent -> nil, loads as before
```

- [ ] **Step 2: Run `GOBACK`.** Expected: FAIL, `GPU` undefined.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run `GOBACK`.** Expected: all `ok`.
- [ ] **Step 5: Check the override against the real Compose file.** Copy `modules/ai-assistant/docker-compose.yaml` and the override for `ai-engine` to a scratch directory and run `docker compose -f docker-compose.yaml -f docker-compose.override.yaml config` with the variables it needs. Expected: `ai-engine` shows `image: ollama/ollama:0.40.17`, the reservation, and no `build`.
- [ ] **Step 6: Commit** "Let a module's service run on the graphics card"

### Task 2: Find the card and switch it on

**Files:**
- Modify: `backend/internal/docker/client.go`, `backend/internal/modules/gpu.go`, `backend/internal/api/modules.go`, `backend/internal/api/api.go`
- Test: `backend/internal/modules/gpu_test.go`, `backend/internal/api/gpu_test.go` (create)

**Interfaces:**
- Consumes: Task 1
- Produces:
  - `func (c *Client) GPUProbe(ctx context.Context) (string, error)`: `docker run --rm --gpus all --entrypoint nvidia-smi ubuntu:24.04 --query-gpu=name,memory.total --format=csv,noheader,nounits`
  - `type Card struct { State, Name string; MemoryGB float64 }`, `State` is `none` (no NVIDIA driver), `no_toolkit` (driver, but Docker cannot use the card) or `ready`
  - `func detectCard(ctx context.Context, driver bool, probe func(context.Context) (string, error)) Card`; `driver` is whether `/proc/driver/nvidia/version` exists. Without it the probe does not run, so nothing is downloaded. With several cards, the biggest is reported.
  - `func (m *Manager) SetGPU(ctx context.Context, moduleID string, on bool) error`
  - `GET /api/modules/{id}/gpu` → `{supported, on, state, name, memory_gb}`; `PUT` body `{on: bool}`. Admin only, operation id `set-module-gpu`.

`SetGPU` refuses: unknown or not installed module, no `gpu` in the manifest, turning on when the card is not `ready`, less than 8 GB free for turning on, an operation already running (the `beginOp` error). Otherwise it stores the setting and renders again in the background as `refresh` does, starting only if the module was running.

- [ ] **Step 1: Write the failing tests**

```go
func TestDetectCard(t *testing.T)
// no driver -> none, probe never called
// probe error -> no_toolkit
// "NVIDIA GeForce RTX 3090, 24576\n" -> ready, that name, 24
// two lines -> the larger; output not in that form -> no_toolkit
func TestGPUEndpoints(t *testing.T)
// no session / employee -> 401 on GET and PUT
// module without gpu -> supported false, PUT 400
// PUT on with card none -> 409, message names the NVIDIA driver; no_toolkit -> names the toolkit
// PUT on with 2 GB free -> 409 naming 8 GB, nothing stored
// PUT during another operation -> 409 "already being changed"
// PUT on a disabled module -> stored, status stays "stopped"
// a successful PUT appears in the audit log
```

- [ ] **Step 2: Run `GOBACK`.** Expected: FAIL.
- [ ] **Step 3: Implement**, wiring `gpuUsable` to `detectCard(...).State == "ready"`.
- [ ] **Step 4: Run `GOBACK`.** Expected: all `ok`.
- [ ] **Step 5: Commit** "Find the graphics card and let the administrator switch it on"

### Task 3: The assistant knows the card

**Files:**
- Modify: `modules/ai-assistant/manifest.yaml`, `service/internal/app/models.go`, `service/internal/app/api.go` (the last two under `modules/ai-assistant/`)
- Test: `modules/ai-assistant/service/internal/app/models_test.go` (create), `app_test.go`

**Interfaces:**
- Consumes: `GET /api/modules/ai-assistant/gpu`, read with the admin's session (`a.asPerson`)
- Produces:
  - manifest: `gpu: { service: ai-engine, image: "ollama/ollama:0.40.17" }`, `version: "1.3.0"`
  - `Model` gains `cardGB float64` (card memory from which it is recommended) and `cardOnly bool`
  - `Hardware` gains `CardGB float64`: the card's memory when switched on and ready, else 0
  - `unfit` gains the reason `card`; `recommend` is unchanged in signature

| Model | Recommended with a card from | Without a card |
|---|---|---|
| `standard` (4B) | 7 GB | as today |
| `better` (9B) | 10 GB | as today |
| `large` (`qwen3.5:27b`, new) | 22 GB | cannot be chosen |

With a card, a model up to its row is chosen by card memory and the server-memory minimum of `light` applies to all of them. A platform that answers 404, or any error, means no card.

Take `large`'s download size from `https://ollama.com/library/qwen3.5/tags`; its memory in use is measured in Task 5.

- [ ] **Step 1: Write the failing tests**

```go
func TestRecommendWithCard(t *testing.T) // 8 GB card -> standard; 12 -> better; 24 -> large; 0 -> as today
func TestLargeNeedsCard(t *testing.T)    // no card: unfit(large) == "card"
func TestStatusReadsCard(t *testing.T)   // platform says on+ready, 24 -> recommended large; 404 -> as without a card
func TestChosenModelNoLongerFits(t *testing.T) // large chosen, card off -> status lists it unfit "card" and still chosen
```

- [ ] **Step 2: Run `GOAI`.** Expected: FAIL.
- [ ] **Step 3: Implement.** Check that the engine version check or manifest lint in `backend/internal/modules` still passes with the new field.
- [ ] **Step 4: Run `GOAI` and `GOBACK`.** Expected: all `ok`.
- [ ] **Step 5: Commit** "Suggest a model for the graphics card (AI Assistant 1.3.0)"

### Task 4: The card on the AI page

**Files:**
- Create: `frontend/src/components/AiCard.vue`, `frontend/tests/unit/aiCard.test.ts`
- Modify: `frontend/src/views/AiAssistant.vue`, the four locale files

**Interfaces:**
- Consumes: Task 2's endpoints; the `card` unfit reason from Task 3
- Produces: a section under "This server": the card's name and memory, a switch, and one sentence for each state

| Answer | Shown |
|---|---|
| 404 or `supported: false` | nothing |
| `none` | "No NVIDIA graphics card was found. The assistant runs on the processor." |
| `no_toolkit` | "A graphics card is here but Docker cannot use it. Install the NVIDIA Container Toolkit on the server." |
| `ready`, off | name, memory, "Use the graphics card" with "the first time downloads several GB" |
| `ready`, on | name, memory, "Stop using it" |
| on, not `ready` | the reason above and "It is running on the processor for now." |

The model list reloads after a change, and a chosen model that does not fit shows its reason as a warning.

- [ ] **Step 1: Write the failing tests**: one per row, plus `PUT` sends `{on: true}` and a refused change shows the server's message.
- [ ] **Step 2: Run `WEB`.** Expected: FAIL, component missing.
- [ ] **Step 3: Implement**, with the sentences in all four languages.
- [ ] **Step 4: Run `WEB`.** Expected: tests pass, build succeeds.
- [ ] **Step 5: Commit** "Show the graphics card on the AI Assistant page"

### Task 5: Try it on a rented server with a card

Needs from Majid: a **virtual machine** with an NVIDIA card, Ubuntu 22.04 or 24.04, root over SSH, 60 GB of free disk. Vast's usual rentals are containers and cannot run Docker; choose its VM type, or a cloud GPU server. Ask before starting this task, and say when it can be destroyed.

**Files:**
- Modify: `README.md` ("AI Assistant"), `docs/AI-EVAL.md`

- [ ] **Step 1:** Build the backend, frontend and AI module images here, copy them over, install ITBox and the module. Install the NVIDIA driver but not yet the toolkit. Expected: the page shows the `no_toolkit` sentence.
- [ ] **Step 2:** Install the toolkit. Switch the card on. Expected: the engine runs `ollama/ollama:0.40.17`; `ollama ps` shows `100% GPU`.
- [ ] **Step 3:** Ask the ten stage 1 questions with 4B, card on and off. Record the times in `docs/AI-EVAL.md`. With 27B and 9B, record card and server memory in use, and correct `large`'s figures. If 27B does not start under the engine's `mem_limit`, raise it, test first.
- [ ] **Step 4:** Update the module (same version reinstalled) and reboot the server. Expected: still on the card.
- [ ] **Step 5:** Stop Docker from seeing the card (remove the toolkit), reboot. Expected: the assistant runs on the processor, the log says why, the page says it too.
- [ ] **Step 6:** Write the two manual installs (driver, toolkit) and the switch into `README.md`. Commit "Try the graphics card on a real server". Tell Majid the server can be destroyed.
