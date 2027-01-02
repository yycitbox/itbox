<!--
What each release changes, for the admin: the panel shows it under Settings > Updates.
"## X.Y.Z" per release, newest first; "### Core" or a module's name as in its
manifest.yaml; "- " bullets in short plain English.

To release: set Version in backend/internal/version/version.go, add the section
here, raise the version in each changed module's manifest.yaml, then tag vX.Y.Z.
-->

## 1.10.0

### Core
- New in the Module Store: Antivirus, which checks files saved to File Share for known viruses.
- A file refused as a virus is explained in the web file browser, and Office no longer keeps retrying such a save.
- A module that needs more memory than the server has free is not installed, and one whose data another module uses cannot be removed first.

### Antivirus
- New. A file with a known virus is refused as it is saved, set aside, and listed with Restore and Delete.
- Update OfficeMarmot and File Share first: with an older File Share, files are only checked after they are saved.
- Needs about 3 GB of free memory. Email attachments and staff computers are not checked.

### File Share (WebDAV)
- Uploads are checked for viruses before they appear, when Antivirus is installed.

### Email
- Gmail is a provider choice, with an app password.
- Shared mailboxes that several people read and answer, showing who replied.
- Conversations, folders, signatures, bold, lists and links, and several messages at once.
- A dot on Email when new mail arrives. The newest mail is copied first, with progress shown.
- Update OfficeMarmot before this module.

### AI Assistant
- Answers from your own mail and its attachments, and says what is new.
- Writes a reply or a new message on a card that you send, and fixes, shortens or translates what you write.
- Turns a meeting or task in a message into a card to save.
- The mail features need the Standard model or better. Update Email before this module.

## 1.9.0

### Core
- ITBox is now called OfficeMarmot. A name you set yourself in Settings stays as it is.
- The installer asks whether to set up an NVIDIA graphics card, and restarts the server at the end if needed.
- Running the installer again on a working server no longer stops with "ports already in use".
- If you use the server's own HTTPS certificate, devices keep trusting it; an existing one is still listed as "ITBOX local CA".

### AI Assistant
- Uses the new name, OfficeMarmot.

### Email
- App passwords made from now on are labelled with the new name.

## 1.8.0

### Core
- The assistant can look further back through a person's files, so it can find them by name or by what they say.
- A script sets up an NVIDIA graphics card on the server: scripts/install-gpu.sh.

### AI Assistant
- Ask for a file ("send me the lease file") and get it in the chat, if you may open it.
- Ask what your files say: it reads your PDF, Word and text files and shows which one it used. Not scans or spreadsheets.
- Ask it to make a wiki page: nothing is saved until you press Create.
- These need a Full assistant model, and requests in English. Update ITBox itself before this module.

## 1.7.0

### Core
- Staff can give the AI assistant a job for later; the server checks their access again when it runs.
- A module's graphics card stays usable after a system update on the server.

### AI Assistant
- Ask in one conversation: the assistant looks through what you may see before it answers.
- Chats are kept and listed, on a wider chat screen.
- Scheduled jobs: once or every day, with the answer waiting in the chat. It only reads.
- Web search with a Web button. Off until the administrator switches it on; only the words typed go to public search engines.
- Can use an NVIDIA graphics card, with a larger model.

### Wiki
- Scheduled assistant jobs can read your pages with your own access.

### Tasks
- Scheduled assistant jobs can read your tasks with your own access.

### Chat
- Scheduled assistant jobs can read your messages with your own access.

### Email
- Scheduled assistant jobs can read your mail with your own access.

### Meeting Transcripts
- Scheduled assistant jobs can read your meetings with your own access.

### Phone System
- Scheduled assistant jobs can read the phone list with your own access.

## 1.6.1

### Core
- Updates now come from the product's new home on GitHub.
