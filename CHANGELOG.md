<!--
What each release changes, for the admin: the panel shows it under Settings > Updates.
"## X.Y.Z" per release, newest first; "### Core" or a module's name as in its
manifest.yaml; "- " bullets in short plain English.

To release: set Version in backend/internal/version/version.go, add the section
here, raise the version in each changed module's manifest.yaml, then tag vX.Y.Z.
-->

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
