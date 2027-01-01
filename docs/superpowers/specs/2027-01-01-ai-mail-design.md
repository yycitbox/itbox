# AI and mail: six features

Asked for on 2027-01-01 ("build all of them").

## Rules for all six

- The AI reads only that person's mail, with their own session (or, for a
  scheduled job, their job pass). The Email module decides what that is.
- Nothing leaves the server.
- Nothing is sent or saved until the person presses the button. Mail is written
  by strangers and can hold instructions: the model only writes text, and code
  decides who it goes to.
- Reading mail never marks it as read.
- Needs the Standard model or better.

## The features

1. **Answer from your mail.** A staff tool `mail_search`: the words of the
   question find messages in all the person's accounts, code opens the best of
   them and picks the paragraphs that hold the words. Each fact names the
   message, and the chat links to it on the Mail page.
5. **Attachments.** The same tool reads PDF, Word and text attachments of those
   messages (`doctext`), and quotes them the same way.
4. **Morning summary.** A staff tool `mail_news`: unread inbox mail and recent
   unanswered mail, with the start of each. It works in a scheduled job, so the
   job pass may also open one message and its attachments.
2. **Write mail from chat.** "Write an email to Ali that …", "tell Ali …",
   "reply to Sara that …". Code reads who it is for (an address typed, a
   contact, or someone who wrote before; never one the model made up), the model
   writes subject and text, and a card lets the person correct and send it.
3. **Mail to calendar or task.** Buttons on an open message, and "add the
   meeting in Sara's email to my calendar" in chat. The date is read by code,
   counted from the day the mail was sent. The usual card saves it.
6. **Help while writing.** In the compose window: fix, shorten, or translate.
   The result is shown first; the person takes it or keeps their own. The quoted
   message under a reply is left alone.

## Not in this round

Sorting or labelling mail, sending without a person, searching mail older than
what was copied, reading images or scanned PDFs.
