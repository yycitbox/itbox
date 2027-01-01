package tools

import (
	"context"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"it-platform/ai/internal/doctext"
	"it-platform/ai/internal/platform"
)

// Looking inside the person's mail and its attachments. Which messages there
// are is decided by the Email module, asked with the person's own session.
// Reading a message here does not mark it as read.

var staffMailSearch = Tool{
	Name: "mail_search", Role: platform.Staff, run: runMailSearch,
	About:  "reads your email and its attachments for something said in them, such as a price, a date or a name",
	Params: []Param{{Name: "words", About: "what to look for", Required: true}},
}

const (
	mailOpened      = 15  // messages read for one question
	mailAttachments = 8   // and attachments of them
	mailWhole       = 900 // a message this short is given whole
)

// The words of a question that name no particular message.
var mailStop = func() map[string]bool {
	stop := map[string]bool{}
	for _, w := range strings.Fields(`email emails mail mails message messages inbox sent send wrote write written received attached attachment attachments latest last new her him his`) {
		stop[w] = true
	}
	return stop
}()

// MailHead is a message as the list shows it.
type MailHead struct {
	ID       int64  `json:"id"`
	Account  int64  `json:"account_id"`
	FromName string `json:"from_name"`
	FromAddr string `json:"from_addr"`
	To       string `json:"to"`
	Subject  string `json:"subject"`
	Date     string `json:"date"`
	Seen     bool   `json:"seen"`
	Answered bool   `json:"answered"`
	Files    bool   `json:"has_files"`
	Snippet  string `json:"snippet"`
}

// Sender is who the message is from, as a person would say it.
func (m MailHead) Sender() string {
	if m.FromName != "" {
		return m.FromName
	}
	return m.FromAddr
}

// Mail is an opened message.
type Mail struct {
	ID      int64  `json:"id"`
	Account int64  `json:"account_id"`
	Subject string `json:"subject"`
	Date    string `json:"date"`
	From    struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	} `json:"from"`
	Text  string `json:"text"`
	Files []struct {
		N    int    `json:"n"`
		Name string `json:"name"`
		Size int64  `json:"size"`
	} `json:"files"`
}

// MailAccounts is the ids of the accounts the person has connected.
func MailAccounts(ctx context.Context, s platform.Session) ([]int64, error) {
	var setup struct {
		Accounts []struct {
			ID int64 `json:"id"`
		} `json:"accounts"`
	}
	if err := s.At(s.Mail).JSON(ctx, "/api/portal/email/setup", &setup); err != nil {
		return nil, err
	}
	var ids []int64
	for _, a := range setup.Accounts {
		ids = append(ids, a.ID)
	}
	return ids, nil
}

// Messages is the person's mail that has any of the words, newest first. Trash
// and junk are left out.
func Messages(ctx context.Context, s platform.Session, words []string) ([]MailHead, error) {
	var page struct {
		Messages []MailHead `json:"messages"`
	}
	err := s.At(s.Mail).JSON(ctx, "/api/portal/email/messages?q="+url.QueryEscape(strings.Join(words, " "))+"&match=any", &page)
	return page.Messages, err
}

// Inbox is the newest messages of one account's inbox.
func Inbox(ctx context.Context, s platform.Session, account int64) ([]MailHead, error) {
	mail := s.At(s.Mail)
	var folders []struct {
		ID   int64  `json:"id"`
		Role string `json:"role"`
	}
	if err := mail.JSON(ctx, "/api/portal/email/accounts/"+strconv.FormatInt(account, 10)+"/folders", &folders); err != nil {
		return nil, err
	}
	for _, f := range folders {
		if f.Role != "inbox" {
			continue
		}
		var page struct {
			Messages []MailHead `json:"messages"`
		}
		err := mail.JSON(ctx, "/api/portal/email/messages?folder="+strconv.FormatInt(f.ID, 10), &page)
		return page.Messages, err
	}
	return nil, nil
}

// OpenMail reads one message.
func OpenMail(ctx context.Context, s platform.Session, id int64) (Mail, error) {
	var m Mail
	err := s.At(s.Mail).JSON(ctx, "/api/portal/email/messages/"+strconv.FormatInt(id, 10), &m)
	return m, err
}

// blocksOf is the paragraphs of a file, or none when it has no text.
func blocksOf(ctx context.Context, name string, data []byte) []string {
	found, err := doctext.Extract(ctx, name, data)
	if err != nil {
		return nil
	}
	var out []string
	for _, b := range found {
		out = append(out, b.Text)
	}
	return out
}

type mailFile struct {
	name   string
	blocks []string
}

type opened struct {
	head  MailHead
	text  []string
	files []mailFile
	score float64
}

// read opens the messages with their readable attachments.
func readMail(ctx context.Context, s platform.Session, heads []MailHead) []opened {
	var out []opened
	attached := 0
	for _, h := range heads {
		m, err := OpenMail(ctx, s, h.ID)
		if err != nil {
			continue
		}
		o := opened{head: h, text: blocksOf(ctx, "mail.txt", []byte(m.Text))}
		for _, f := range m.Files {
			if attached == mailAttachments || !doctext.Readable(f.Name) || f.Size > doctext.MaxFileBytes {
				continue
			}
			attached++
			data, err := s.At(s.Mail).Bytes(ctx, "/api/portal/email/messages/"+strconv.FormatInt(h.ID, 10)+"/files/"+strconv.Itoa(f.N), doctext.MaxFileBytes)
			if err != nil {
				continue
			}
			o.files = append(o.files, mailFile{f.Name, blocksOf(ctx, f.Name, data)})
		}
		out = append(out, o)
	}
	return out
}

// best scores the messages by the words they hold, a word few of them hold
// counting for more, and keeps the ones that answer.
func best(all []opened, words []string) ([]opened, func([]string) (float64, int)) {
	said := make([][]string, len(all))
	in := map[string]int{}
	for i, o := range all {
		text := o.head.FromName + " " + o.head.FromAddr + " " + o.head.Subject + " " + strings.Join(o.text, " ")
		for _, f := range o.files {
			text += " " + f.name + " " + strings.Join(f.blocks, " ")
		}
		said[i] = platform.Words(text)
		for _, w := range words {
			if begins(said[i], w) {
				in[w]++
			}
		}
	}
	worth := func(low []string) (score float64, n int) {
		for _, w := range words {
			if begins(low, w) {
				score += math.Log(1 + float64(len(all))/float64(max(1, in[w])))
				n++
			}
		}
		return score, n
	}
	top := 0.0
	for i := range all {
		score, _ := worth(said[i])
		// Who it is from and what it is called say the most.
		name, _ := worth(platform.Words(all[i].head.FromName + " " + all[i].head.Subject))
		if score > 0 {
			all[i].score = score + name
		}
		top = max(top, all[i].score)
	}
	slices.SortStableFunc(all, func(a, b opened) int {
		switch {
		case a.score > b.score:
			return -1
		case a.score < b.score:
			return 1
		}
		return 0
	})
	var out []opened
	for _, o := range all {
		if len(out) < maxHits && o.score > 0 && o.score >= top/2 {
			out = append(out, o)
		}
	}
	return out, worth
}

// mailAccounts says when there is no mail to look at.
func (c *call) mailAccounts(ctx context.Context) []int64 {
	if !c.running(ctx, "email", "email") {
		return nil
	}
	ids, err := MailAccounts(ctx, c.s)
	if err != nil {
		c.failed("email", err)
		return nil
	}
	if len(ids) == 0 {
		c.add(platform.StatusInfo, "no_mail_account")
	}
	return ids
}

func runMailSearch(ctx context.Context, c *call) error {
	accounts := c.mailAccounts(ctx)
	if len(accounts) == 0 {
		return nil
	}
	words := slices.DeleteFunc(sought(c.args["words"]), func(w string) bool { return mailStop[w] })
	var heads []MailHead
	var err error
	// A question that names nothing is about the newest mail.
	if len(words) == 0 {
		heads, err = Inbox(ctx, c.s, accounts[0])
	} else {
		heads, err = Messages(ctx, c.s, words)
	}
	if err != nil {
		c.failed("email", err)
		return nil
	}
	// The ones whose sender and subject already hold the words are read first;
	// among equals, the newest.
	hits := func(m MailHead) (n int) {
		low := platform.Words(m.FromName + " " + m.FromAddr + " " + m.Subject + " " + m.Snippet)
		for _, w := range words {
			if begins(low, w) {
				n++
			}
		}
		return n
	}
	slices.SortStableFunc(heads, func(a, b MailHead) int { return hits(b) - hits(a) })
	ctx, cancel := context.WithTimeout(ctx, searchTime)
	defer cancel()
	all := readMail(ctx, c.s, heads[:min(len(heads), mailOpened)])
	found, worth := best(all, words)
	if len(words) == 0 {
		found = all[:min(len(all), maxHits)]
	}
	if len(found) == 0 {
		c.add(platform.StatusInfo, "no_mail_match")
		return nil
	}
	for _, o := range found {
		about := []string{"id", strconv.FormatInt(o.head.ID, 10), "from", o.head.Sender(), "subject", cut(o.head.Subject, 80), "at", c.clock(o.head.Date)}
		said := passages(o.text, words, worth)
		// The answer to "what price" need not hold the word price.
		if whole := strings.Join(o.text, " "); len([]rune(whole)) <= mailWhole && whole != "" {
			said = []string{whole}
		}
		for _, p := range said {
			c.add(platform.StatusInfo, "mail_match", append(about, "text", p)...)
		}
		for _, f := range o.files {
			for _, p := range passages(f.blocks, words, worth) {
				c.add(platform.StatusInfo, "mail_file_match", append(about, "name", f.name, "text", p)...)
			}
		}
	}
	return nil
}
