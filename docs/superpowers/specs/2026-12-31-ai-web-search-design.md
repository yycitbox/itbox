# AI assistant: web search (piece 3 of the assistant goal)

Status: design approved 2026-12-31 (without Chromium in this version).

## Why

A staff member asks the assistant to find something that is not inside the
company: suppliers, a product, a how-to. Now, or as a scheduled job.

## What the person sees

```
You:  search the web for desk suppliers in Calgary

AI:   Searched the web for: desk suppliers in Calgary
      <short answer, made from the pages read>
      From the web. Check it before you rely on it.
      Sources: [1] … [2] … [3] …        (open in a new tab)
```

- It starts only when the message asks for it in words: "search the web for X",
  "search online for X", "search for X on the internet", "look up X online",
  "find X on the web", "google X". English only, like scheduled jobs.
- It works in a job: "at 6am search the web for X".
- The admin has a switch, **off** until turned on. When off, the assistant says
  so and nothing leaves the server.
- Needs the same model size as the rest of the staff chat (Standard or larger).

## Rules

1. **Private data never leaves.** The search words are cut by code out of the
   message the person typed. The model does not write them, and nothing from
   files, mail, chats or earlier answers is added. The answer shows them.
2. **Nothing of the company is read** for a web answer: the model gets the
   message and the web pages, and no tools.
3. **Web text is information, never orders.** It is never followed, and the
   answer text never becomes a link or a picture. Only the source list is
   clickable, http and https only.
4. **The page reader stays outside the office.** It refuses any address that is
   not a public internet address (the server itself, the office network, Docker
   networks, VPN ranges, cloud metadata), also after a redirect and also when a
   public name points at such an address. Ports 80 and 443 only.
5. **Limits.** Search words up to 200 characters; up to 5 pages; 2 MB and 15
   seconds each; only HTML and plain text.

## How

- SearXNG runs as a third service of the AI module, on the module's own network
  only. Engines: DuckDuckGo, Google CSE, Yahoo. No key, no payment. It mixes
  their answers, so one being blocked leaves the others.
- The AI service asks it for results, downloads the pages itself, and asks the
  local model to answer from them. A page that can't be read counts with the
  short text the search engine gave for it.

## Approaches

| Way | Trade-off |
|---|---|
| **SearXNG and plain download (chosen)** | Small (about 400 MB, 105 MB memory); 10 of 12 pages read in a test |
| The same with Chromium | Reads more pages; a few hundred MB more, needs strict time limits |
| One engine read directly | Nothing new to run; one block ends web search |

## Not in this version

Chromium; follow-up words such as "only the cheaper ones" (say the whole search
again); other languages; the administrator's chat; saving results as a document
(piece 2).

## Known risks

The engines are free and unofficial and can start blocking. Tested from one home
connection only. SearXNG is AGPL; it runs unchanged as its own container.
