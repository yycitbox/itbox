# AI Think, Step 4: The Conversation Page

**Goal:** The question box on the AI page becomes one conversation: every exchange stays on screen, and the next question can point back at it.

**Spec:** `docs/superpowers/specs/2026-12-30-ai-think-design.md`, "What the person sees".

**Constraints:** page only, no server change. The conversation lives in the page and is gone when it is left. Four languages. Branch `ai-engineer`, no push or merge.

## Task 1: The page keeps the conversation

`frontend/src/components/AiCheck.vue`, `frontend/tests/unit/aiThink.test.ts`, the four locale files.

- Each exchange shows the question, then what it did before (opinion or question back, checked facts, notes). Older exchanges keep their facts folded under "What I checked".
- The box is below the conversation. "New conversation" clears it and the history; it is off while a question runs.
- A question that could not be sent (busy, refused by the server) adds no exchange and stays in the box.
- A stopped or timed-out exchange stays, and goes into the history with what it had found, so a follow-up still has its subject.
- Without Think (light model) the exchanges are kept the same way.

Tests: two questions both on screen and the second sends the first in `history`; after Stop the next question's history carries the finding; New conversation empties screen and history; busy adds no exchange; light model keeps two answers.

## Task 2: In a real browser

Headless browser (Playwright container) against the test install `ai-e2e`: sign in, ask, see steps arrive, Stop, ask a follow-up, look at a screenshot in English and Persian. Fix what is wrong, test first.
