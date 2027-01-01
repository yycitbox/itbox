package app

// "Write an email to Ali that …": a card with who it is for, the subject and
// the text. Nothing is sent here: the card's Send button is the Mail page's own
// route with the person's own session.
//
// Who it is for is never the model's to say. Mail is written by strangers, and
// one could tell the model where to send things. Code takes the address from
// the sentence, a contact, or someone who wrote before; the model only writes.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"it-platform/ai/internal/platform"
	"it-platform/ai/internal/tools"
)

// mailRequest is what a sentence asking for a mail says about who.
type mailRequest struct {
	who   string
	reply bool // answering their last message
	tell  bool // "tell Ali …", a mail only if Ali is someone with an address
}

// mailOffer fills the card.
type mailOffer struct {
	To      string   `json:"to"`
	Subject string   `json:"subject"`
	Text    string   `json:"text"`
	Account int64    `json:"account,omitempty"`
	ReplyTo int64    `json:"reply_to,omitempty"`
	Choices []string `json:"choices,omitempty"` // addresses, when it could be several

	name     string // of the recipient
	answered string // the message being answered, for the model
}

const mailStart = `(?i)^\s*(hey,? |hi,? )?(please |pls )?((can|could|will) you )?(please )?`

var (
	mailWrite = regexp.MustCompile(mailStart + `(write|send|draft|compose|prepare)( me)?( an?| the)?( new| short| polite| quick)* (e-?mail|mail) to (.+)$`)
	mailSend  = regexp.MustCompile(mailStart + `send (.+?) (an?|the) (short |quick |polite )?(e-?mail|mail)\b(.*)$`)
	mailVerb  = regexp.MustCompile(mailStart + `(e-?mail|mail) (.+)$`)
	mailReply = regexp.MustCompile(mailStart + `(reply|respond)( back)? to (.+)$`)
	mailTell  = regexp.MustCompile(mailStart + `tell (.+)$`)
	// Where the name ends.
	mailSays = regexp.MustCompile(`(?i)\s+(that|about|saying|asking|informing|inviting|regarding|for|with|to (say|tell|ask|let|invite|confirm)|and (say|tell|ask|thank|confirm))\b|[:,]`)
	// What follows a name in "Sara's email".
	mailOwn = regexp.MustCompile(`(?i)(['’]s)?( last| latest)?( e-?mail| mail| message)$|['’]s$`)
)

// Nobody these name has an address.
var notNames = []string{"me", "us", "him", "her", "them", "the", "a", "an", "everyone", "everybody", "it", "from", "address", "of", "is", "my"}

// mailAsked reads a request to write a mail.
func mailAsked(question string) (mailRequest, bool) {
	var req mailRequest
	rest, needsText := "", false
	last := func(re *regexp.Regexp) (string, bool) {
		m := re.FindStringSubmatch(question)
		if m == nil {
			return "", false
		}
		return m[len(m)-1], true
	}
	if s, ok := last(mailWrite); ok {
		rest = s
	} else if m := mailSend.FindStringSubmatch(question); m != nil {
		rest = m[6]
	} else if s, ok := last(mailReply); ok {
		rest, req.reply = s, true
	} else if s, ok := last(mailTell); ok {
		rest, req.tell = s, true
	} else if s, ok := last(mailVerb); ok {
		// "email address of Ali" is no request, so something must be said.
		rest, needsText = strings.TrimPrefix(s, "to "), true
	} else {
		return req, false
	}
	at := mailSays.FindStringIndex(rest)
	if at != nil {
		rest = rest[:at[0]]
	} else if needsText {
		return req, false
	}
	req.who = strings.Trim(mailOwn.ReplaceAllString(strings.Trim(rest, " .!?"), ""), " .!?")
	words := strings.Fields(req.who)
	if len(words) == 0 {
		return req, false
	}
	// "tell Ali the meeting moves": where the name ends is not marked.
	if req.tell && at == nil && len(words) > 2 {
		words = words[:2]
		req.who = strings.Join(words, " ")
	}
	first := strings.ToLower(words[0])
	if slices.Contains(notNames, first) && !(first == "my" && !needsText && !req.tell) {
		return req, false
	}
	return req, true
}

type person struct{ name, email string }

// nameHolds reports whether a name holds every one of the words.
func nameHolds(name string, words []string) bool {
	has := platform.Words(name)
	return len(words) > 0 && !slices.ContainsFunc(words, func(w string) bool { return !slices.Contains(has, w) })
}

func (p person) in(list []person) bool {
	return slices.ContainsFunc(list, func(o person) bool { return strings.EqualFold(o.email, p.email) })
}

// peopleNamed is who could be meant: contacts, or else people who wrote before.
func (a *App) peopleNamed(r *http.Request, words []string) []person {
	var book struct {
		Contacts []struct {
			Name   string `json:"name"`
			Emails []struct {
				Value string `json:"value"`
			} `json:"emails"`
		} `json:"contacts"`
	}
	var found []person
	if status, err := a.asPerson(r, employeeCookie, a.Platform+"/api/portal/contacts", &book); err == nil && status == http.StatusOK {
		for _, c := range book.Contacts {
			if !nameHolds(c.Name, words) {
				continue
			}
			for _, e := range c.Emails {
				if p := (person{c.Name, e.Value}); !p.in(found) {
					found = append(found, p)
				}
			}
		}
	}
	if len(found) > 0 {
		return found
	}
	heads, err := tools.Messages(r.Context(), a.session(r), words)
	if err != nil {
		return nil
	}
	for _, m := range heads {
		if p := (person{m.FromName, m.FromAddr}); nameHolds(m.FromName+" "+m.FromAddr, words) && !p.in(found) && len(found) < 5 {
			found = append(found, p)
		}
	}
	return found
}

// mailFor is the card a message asks for, without its text yet, or nil when it
// asks for none or the person has no mail here.
func (a *App) mailFor(r *http.Request, question string) *mailOffer {
	req, ok := mailAsked(question)
	if !ok {
		return nil
	}
	if ok, err := a.mayUse(r, "email"); err != nil || !ok {
		return nil
	}
	accounts, err := tools.MailAccounts(r.Context(), a.session(r))
	if err != nil || len(accounts) == 0 {
		return nil
	}
	offer := &mailOffer{Account: accounts[0], name: req.who}
	var found []person
	typed := emailsIn(question)
	if at := emailsIn(req.who); len(at) > 0 {
		offer.To = at[0]
		return offer
	}
	words := platform.Words(req.who)
	for n := min(len(words), 3); n > 0 && len(found) == 0; n-- {
		found = a.peopleNamed(r, words[:n])
	}
	if req.reply && len(found) > 0 {
		a.answering(r, offer, platform.Words(found[0].name+" "+found[0].email))
		if offer.ReplyTo > 0 {
			return offer
		}
	}
	switch {
	case len(found) == 1:
		offer.To, offer.name = found[0].email, found[0].name
	case len(found) > 1:
		for _, p := range found {
			offer.Choices = append(offer.Choices, p.email)
		}
	case req.tell || req.reply:
		return nil
	case len(typed) == 1:
		offer.To = typed[0]
	}
	return offer
}

// answering points the card at the newest message from that person.
func (a *App) answering(r *http.Request, offer *mailOffer, who []string) {
	session := a.session(r)
	heads, err := tools.Messages(r.Context(), session, who)
	if err != nil {
		return
	}
	address := who
	for _, m := range heads {
		if !nameHolds(m.FromName+" "+m.FromAddr, address) {
			continue
		}
		full, err := tools.OpenMail(r.Context(), session, m.ID)
		if err != nil {
			return
		}
		offer.ReplyTo, offer.Account, offer.To, offer.name = m.ID, full.Account, full.From.Email, m.Sender()
		offer.Subject = full.Subject
		if !strings.HasPrefix(strings.ToLower(offer.Subject), "re:") {
			offer.Subject = "Re: " + offer.Subject
		}
		offer.answered = fmt.Sprintf("From: %s\nSubject: %s\n\n%s", m.Sender(), full.Subject, full.Text)
		return
	}
}

const writePrompt = `Write the email the request asks for, from the person asking to the recipient, in the language of the request. ` +
	`Say only what the request says: do not invent names, dates, amounts or reasons, and put [fill in] where one is needed. ` +
	`Start with a greeting and end with a short closing without a name. subject is a few words.`

var writeSchema = json.RawMessage(`{"type":"object","properties":{"subject":{"type":"string"},"text":{"type":"string"}},"required":["subject","text"]}`)

// compose has the model write the subject and text of the card.
func (a *App) compose(ctx context.Context, tag, request string, offer *mailOffer) error {
	prompt, said := writePrompt, "The recipient: "+offer.name+"\nThe request: "+request
	if offer.answered != "" {
		prompt += " It is a reply to the message given." + emailRule
		said += "\n<email>\n" + cut(offer.answered, maxEmail) + "\n</email>"
	}
	out, err := a.generateAs(ctx, tag, []message{{"system", prompt}, {"user", said}}, 600, writeSchema)
	if err != nil {
		return err
	}
	var got struct{ Subject, Text string }
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		return err
	}
	if offer.Subject == "" {
		offer.Subject = cut(strings.TrimSpace(got.Subject), 200)
	}
	offer.Text = strings.TrimSpace(got.Text)
	return nil
}
