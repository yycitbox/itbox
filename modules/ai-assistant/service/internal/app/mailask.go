package app

import "regexp"

// Which of the two mail tools a question needs, so that the mail is read before
// the model is asked: a small model does not always think of it.

var (
	mailWords = regexp.MustCompile(`(?i)\b(e-?mails?|mails?|inbox|attach(ed|ments?)|sent me|wrote (to )?me)\b|ایمیل`)
	mailNews  = regexp.MustCompile(`(?i)\b(new|unread)\s+(e-?mails?|mails?)\b|` +
		`\b(e-?mails?|mails?|inbox)\b.{0,40}\b(waiting|unread|today|this morning)\b|` +
		`\bwaiting for (my|an) (answer|reply)\b|` +
		`\b(summari[sz]e|check) (my |the )(new )?(e-?mails?|mails?|inbox)\b|` +
		`\bwhat('?s| is) new in (my )?(e-?mails?|mails?|inbox)\b|ایمیل(‌| )?ها?ی (تازه|جدید)`)
)

// "What did Sara offer": what someone said is often in their mail, though the
// question does not say so. The mail is read as well, and said nothing about
// when none of it matches.
var mailSaid = regexp.MustCompile(`(?i)\b(did|has|does)\s+\S+(\s+\S+)?\s+(say|said|offer(ed)?|sen[dt]|ask(ed)?|write|written|wrote|repl(y|ied)|quoted?|propose[d]?|promise[d]?|confirm(ed)?|want(ed)?)\b`)

var chatWords = regexp.MustCompile(`(?i)\b(chat|wiki)\b`)

// alsoMail reports whether the mail is worth a look beside everything else.
func alsoMail(question string) bool {
	return mailRead(question) == "" && mailSaid.MatchString(question) && !chatWords.MatchString(question) &&
		!howWords.MatchString(question) && !composing.MatchString(question)
}

// mailRead is the mail tool to read with first, or "".
func mailRead(question string) string {
	if howWords.MatchString(question) || composing.MatchString(question) {
		return ""
	}
	switch {
	case mailNews.MatchString(question):
		return "mail_news"
	case mailWords.MatchString(question):
		return "mail_search"
	}
	return ""
}
