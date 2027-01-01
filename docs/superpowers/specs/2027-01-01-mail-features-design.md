# Mail: the missing features

Asked for on 2027-01-01: "lets go for all of them" — the list of what the Email
module still lacks. Built on branch `mail-features`, on top of `ai-mail`.
Nothing is merged or released.

## Not built
Spam filtering, holiday auto-replies and an own mail server stay with the mail
provider.

## How each one works

1. **New-mail notice.** A dot on "Email" in the side menu when unread inbox mail
   has arrived since the person last opened the Mail page. Not "any unread mail":
   a real mailbox holds hundreds of old unread messages and the dot would never
   go out. The browser remembers what was last seen; the server only says when
   the newest unread inbox message was sent.
2. **Signature.** One per person per mailbox, plain text, placed under new mail,
   replies and forwards. The person sees it while writing and can change it.
3. **Several messages at once.** Tick boxes in the list; delete, move, mark read
   or unread. "Empty" button in Trash and Junk, after a question.
6. **Conversations.** An opened message lists the other messages of the same
   conversation (Sent included), found by the mail headers, not by subject.
   The list of messages itself stays as it is.
7. **Bold, lists, links.** The writing box gets a small toolbar. The quoted
   message sits below it as plain text. A message with no formatting is sent as
   plain text, as today. The server rebuilds the HTML from an allowed list of
   tags, whatever the browser sends. The AI's fix/translate work on plain words
   and drop the formatting.
8. **Shared mailbox.** The administrator adds it (address, mail password) and
   picks the people. They read and answer it like their own; they can't
   disconnect it or see the password. An answered message says who answered.
9. **Folders.** Make a folder, and rename one the person made. Inbox, Sent,
   Trash and the like can't be renamed.

## Safety
- Every message is still reached only through one rule: it is in your own
  mailbox, or in a shared mailbox you are a member of. A test tries every route
  as an outsider.
- Removing a person removes their memberships, so a later account with the same
  name gets nothing.
- The AI sees what the person sees, shared mailboxes included.

## Items 4 and 5
- 4 (testing with providers): Migadu, Zoho and Atriomail need accounts there.
- 5 (turning it on): the module is unhidden on this branch at the end; merging
  and releasing are Majid's decision.
