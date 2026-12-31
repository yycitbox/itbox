# AI assistant: chat history and a better chat screen

Date: 2026-12-31. Status: waiting for approval.

## Why

Today a conversation is lost as soon as you leave the page. People should be able to
come back to what they asked, continue it, and find the answer again, as in Claude or
ChatGPT. It is also the base for the next step: background jobs (web research) that
put their result back into the chat they were started from.

## Goals

- Every chat is saved on the server and kept until the person deletes it.
- A list of past chats: open, continue, rename, delete.
- A chat screen that is simple and comfortable to use, also on a phone.
- On the staff Assistant page and on the admin AI page.

## Not in this step

Searching old chats, sharing a chat, background jobs, web research, an answer that
keeps running after the page is closed.

## Approaches

| Way | Good | Bad |
|---|---|---|
| **A. The server saves as it answers (chosen)** | Same chats on every device. Ready for background jobs. The server builds the model's memory from what it saved, not from what the browser sends. | Two new tables, new routes. |
| B. The browser sends each finished answer to be saved | Less server change | A closed page loses the answer. No use for jobs. |
| C. Keep chats in the browser only | Smallest | Lost on another computer or phone. |

## The screen

```
 Assistant
 +----------------------+---------------------------------------------+
 | [ + New chat ]       |  Files I changed last week                  |
 |                      |                                             |
 | TODAY                |                  +------------------------+ |
 | Files I changed...   |                  | which files did I      | |
 | Meeting with Ben  .. |                  | change last week?      | |
 |                      |                  +------------------------+ |
 | EARLIER              |  You changed three files:                   |
 | How to share a file  |  - budget.xlsx                              |
 | Phone number of Ann  |  - offer.docx                               |
 |                      |  - plan.pdf                                 |
 |                      |  > What I checked          [Copy]           |
 |                      |                                             |
 |                      | +-----------------------------------------+ |
 |                      | | Ask something...              [ Send ]  | |
 |                      | +-----------------------------------------+ |
 +----------------------+---------------------------------------------+
```

- **Height:** the chat fills the window. The messages scroll; the input stays at the
  bottom.
- **New chat:** the three hint paragraphs go. An empty chat shows one short line and
  three or four example questions to click. Only examples for features this person
  has are shown.
- **Messages:** your question is a bubble on the right. The answer is plain text on the
  page, with lists and bold shown properly (never as raw HTML).
- **Under an answer:** "What I checked" (closed), "From:" links, a Copy button, and the
  existing notes ("not from company data", "not checked").
- **While it works:** the steps are shown as now, and Send turns into Stop.
- **The list:** newest first, grouped Today / Earlier. A "..." on each chat has Rename
  and Delete. Delete asks once. 50 chats are loaded, then "Show older".
- **Phone:** the list is hidden and opens with a button at the top.
- All new text in en, es, fr and fa; the layout mirrors for Persian.

## Rules

- A chat is named after its first question (cut to 60 characters). The owner can
  rename it.
- Only the owner can read, continue, rename or delete a chat. An administrator cannot
  open another person's chats. Asking for someone else's chat answers "not found".
- Delete is permanent. Backups made earlier keep it until they expire.
- Old chats are not updated. An answer shows what was true, and what you were allowed
  to see, on the day it was given. It stays even if that access is removed later.
- A follow-up in an old chat checks access again, with the person's session of today.
- Removing a user account removes their chats.
- Each chat is separate: the model's memory is only the last answers of that chat.
- A chat started about one file (from the Files page) is saved with that file's path.
  If the file is gone, the chat stays readable and a new question says it was not found.
- A contact or event card that was saved or cancelled is shown in an old chat as one
  line, not as a form. A card not yet saved is also a line: ask again to get the form.

## Data

In the module's own database, added to `database: tables:` in `manifest.yaml` and as a
new migration:

- `ai_chats`: id, owner (`staff:<username>` or `admin:<email>`), title, file path
  (empty unless the chat is about a file), created, updated.
- `ai_messages`: id, chat (deleted with it), question, answer, detail (what was
  checked, sources, passages, notes, as JSON), state (working, done, stopped, error),
  created.

Saved facts are cut to the length shown on screen (300 characters), so whole wiki pages
and files are not copied into the chat.

## How it works

- A question carries a chat number, or none for a new chat. The server first makes sure
  the chat belongs to the caller, saves the question, and sends the chat number and
  title back before the answer.
- The server takes the history from the saved messages. The history sent by the browser
  is removed.
- When the answer ends, it is saved as done. Stop or a closed page saves it as stopped;
  a failure saves it as error. A message still "working" after a restart of the service
  is marked stopped at startup.
- If the chat is deleted while its answer is being made, the answer is thrown away.
- If saving fails, the person still gets the answer, with a note that it was not saved.
- One service of list / open / rename / delete routes for staff (`/api/portal/ai/chats`)
  and the same for admin (`/api/ai/chats`), with the same checks as asking.
- The core deletes a removed user's rows when it deletes the account, the same way it
  does for mail accounts (skipped if the module was never installed).

## Admin AI page

The "why doesn't it work" box gets the same list, New chat button and saving. It keeps
its own look for the check results. Its "Start over" button becomes "New chat".

## How we know it works

- Go tests: save and reload; another person gets "not found" (staff to staff, staff to
  admin, admin to staff); delete removes messages; history comes from the saved chat;
  stopped and failed states; account removal.
- Web tests: list, open, rename, delete, new chat, Stop.
- Real browser on a GPU server: ask, leave the page, come back and continue; a second
  user sees none of it; phone width; Persian.

## Left to the builder

Route shapes, how the page is split into components, the example questions' wording.
