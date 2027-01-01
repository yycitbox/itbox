# AI assistant: jobs and schedule (piece 1 of 4)

Status: waiting for approval.

## The goal behind it

The assistant should work like a real assistant: a staff member gives it a task,
now or for later, and finds the result waiting. It should not only answer while
they watch.

The whole goal, in the order we build it:

1. **Jobs and schedule** (this document). Read only.
2. Creating things: new copies of documents; suggested tasks, events and contacts.
3. Web research.
4. Admin page to switch each ability on or off, module by module.

## Fixed rule

The model never changes data itself; code does, with the person's own access.
From piece 2 on, a job makes a **new copy** or asks the person to **Approve**.
Originals are never changed.

## What the person sees

```
You:  at 5pm, summarize the documents I changed today

AI:   ┌ Job ──────────────────────────────────┐
      │ Summarize the documents changed today │
      │ When: today 17:00    Repeat: no       │
      │  [Confirm] [Change] [Answer now]      │
      └───────────────────────────────────────┘

17:00 → the result is a new message in the same chat
```

- A job is noticed when the message names a later time and asks for work. Code
  reads the time, as it does for event cards; nothing is scheduled until
  Confirm. It reads English only: in other languages the person uses the
  Schedule button.
- A **Schedule** button by the send box opens the same card, for when the
  message isn't noticed.
- Repeat is **no** or **every day**.
- Times are in the person's own time zone, stored with the job.
- **My jobs**: a short list with next run, last result, Stop and Delete.
- A chat with a result you haven't opened shows a dot.
- Deleting a chat deletes its jobs.

## What a job can do in this piece

Everything "look through" can do today (wiki, files, calendar, tasks, contacts,
chat, email, meetings, phone), plus one new thing: **reading the person's own
documents**.

- PDF, Word, text and Markdown, up to 20 MB, using the reader that exists.
- At most 5 files in one job, one at a time, then one combined answer.
- The answer names the files read, and the ones skipped and why.
- "Today" means changed today: files have no creation date we can read.

It needs the same model size as "look through" (Standard or larger). With the
small model the card says so instead of offering Confirm.

## How a job runs as you while you're away

Three ways were considered:

| Way | Trade-off |
|---|---|
| **A job pass (chosen)** | More work; the AI service can only read, only for people who confirmed a job, only when it is due |
| AI service trusted to act as anyone | Simple; one broken container opens everyone's data |
| Run only while signed in | Nothing new for access; a 5pm job fails if the person went home |

- **Confirm.** The AI service sends the person's sign-in to the core. The core
  records a grant (who, when, repeat) and returns a secret for it.
- **When due.** The AI service shows the secret. The core checks the time, the
  account and the group access, then gives a pass that lasts for this run only.
  Before the due time it gives nothing.
- **The pass is not a sign-in.** It lives in its own table with its own cookie.
  Nothing accepts it unless a page was written to. So each reading page the
  assistant needs opts in, in the core and in each module; no page that changes
  anything does, and neither does the chat live connection. A module that isn't
  updated refuses it, and the job says it couldn't read that part.
- **Cancel.** Deleting or stopping the job, disabling or removing the account,
  or an administrator resetting the password ends the grant.

What is left if the AI container is broken into: the intruder could read what
people with waiting jobs may read, at the times those jobs are due. They could
change nothing.

## Queue and limits

- One job runs at a time. A person chatting goes first.
- A job missed because the server was off runs once when it is back.
- 10 waiting jobs per person; a run stops after 30 minutes.
- A failed run says why in the chat. It is not retried; a daily job runs again
  the next day.
- States: waiting, working, done, stopped, error.

## What must be proven before it is called done

- A pass cannot reach any page that changes something (tested against every
  route, not only the ones we expect).
- No reading page that opts in also marks something as read or otherwise writes.
- Disable, delete and lost group access each stop a waiting job.
- A real job, scheduled a few minutes ahead, run while signed out, on the big
  model on a GPU server, in a real browser.
- How long one 5-file job takes, on the card and without it.

## Not in this piece

Writing or changing anything, web research, the admin switches, weekly or
monthly repeats, jobs for administrators, notifications outside the chat.

## Left to the builder

Table layout, how the queue waits, the card's and list's exact look (in four
languages, like the rest of the page).
