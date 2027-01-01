# Assistant: send a file, search inside files, make a wiki page

Asked for: "work on 3 items in the new list and finish them, test and commit
without asking me". Built for the Full assistant (the one that looks things up).

## 1. Send me a file
"Send me the Majid contract PDF" shows a card for each matching file with
Download and Ask. Code does it, not the model: the words of the request are
matched against the names of the files the person's own session lists. If no
name matches, the text inside the files is searched. Download goes through the
Files route, which checks access again. No access looks the same as no file.

## 2. Search inside files
A tool `file_search` reads the text of the person's files (PDF, Word, text),
newest first, and returns the paragraphs that match the question with the file's
name. It runs by itself for questions about contracts, invoices, documents and
the like, and the model can ask for it. The answer shows a card for each file it
cites. Limits: 500 files listed, 200 read, 20 MB each, 60 s; when not all were
read, it says so. Extracted text is kept in memory only (64 MB), by path, time
and size; it is used only for paths the asker's own listing returned.
Not covered: scans and photos, Excel.

## 3. Make a wiki page, with Approve
"Make a wiki page under IT called IT Solutions and put Hello in it" shows a card
with title, place and text, all editable. Nothing exists until Create, which the
browser sends with the person's own session and `base_revision: 0`, so an
existing page is never replaced. Tasks, events and contacts already work this way.

## Core change
`GET /api/portal/files/recent` takes `limit` (up to 1000).
