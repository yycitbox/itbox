package tools

import (
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"it-platform/ai/internal/platform"
)

// The staff pages that are read and listed. As everywhere, only the person's
// own session is used, and a feature their groups lack is not read at all.

// running is allowed, and there to be read: a feature that isn't installed or
// is stopped is said to be off, not broken.
func (c *call) running(ctx context.Context, part, module string) bool {
	if !c.allowed(ctx, part, module) {
		return false
	}
	up, _, ok := c.have(ctx)
	if ok && !up[module] {
		c.add(platform.StatusInfo, "feature_off", "module", featureName(module))
		return false
	}
	return ok
}

var staffWikiPages = Tool{
	Name: "wiki_pages", Role: platform.Staff, run: runWikiPages,
	About: "the titles of all the wiki pages you may read",
}

func runWikiPages(ctx context.Context, c *call) error {
	if !c.allowed(ctx, "wiki", "wiki") {
		return nil
	}
	var found struct {
		Pages []struct {
			Title string `json:"title"`
		} `json:"pages"`
	}
	if err := c.s.At(c.s.Wiki).JSON(ctx, "/api/portal/wiki/pages", &found); err != nil {
		c.failed("wiki", err)
		return nil
	}
	var titles []string
	for _, p := range found.Pages {
		titles = append(titles, p.Title)
	}
	if len(titles) == 0 {
		c.add(platform.StatusInfo, "no_wiki_pages")
		return nil
	}
	c.add(platform.StatusInfo, "wiki_list", "count", strconv.Itoa(len(titles)), "names", joined(titles))
	return nil
}

var staffChat = Tool{
	Name: "chat", Role: platform.Staff, run: runChat,
	About:  "your unread chat messages, or messages with some words",
	Params: []Param{{Name: "words", About: "words to search your messages for; empty for what is unread"}},
}

func runChat(ctx context.Context, c *call) error {
	if !c.running(ctx, "chat", "chat") {
		return nil
	}
	chat := c.s.At(c.s.Chat)
	if words := c.args["words"]; utf8.RuneCountInString(words) >= 2 {
		var found struct {
			Messages []struct {
				From    string `json:"sender_username"`
				Group   string `json:"group_name"`
				Content string `json:"content"`
				At      string `json:"created_at"`
			} `json:"messages"`
		}
		if err := chat.JSON(ctx, "/api/portal/chat/search?q="+url.QueryEscape(words), &found); err != nil {
			c.failed("chat", err)
			return nil
		}
		for i, m := range found.Messages {
			if i == maxFound {
				c.add(platform.StatusUnknown, "left_out", "count", strconv.Itoa(len(found.Messages)-maxFound))
				break
			}
			from := m.From
			if m.Group != "" {
				from += " in " + m.Group
			}
			c.add(platform.StatusInfo, "chat_message", "from", from, "at", c.clock(m.At), "text", cut(m.Content, 150))
		}
		if len(found.Messages) == 0 {
			c.add(platform.StatusInfo, "no_chat_message", "words", words)
		}
		return nil
	}
	var unread struct {
		Counts map[string]int `json:"counts"`
	}
	if err := chat.JSON(ctx, "/api/portal/chat/unread", &unread); err != nil {
		c.failed("chat", err)
		return nil
	}
	var mine struct {
		Groups []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"groups"`
	}
	if err := chat.JSON(ctx, "/api/portal/chat/groups", &mine); err != nil {
		c.failed("chat", err)
	}
	var lines []string
	for key, n := range unread.Counts {
		if n == 0 {
			continue
		}
		kind, name, _ := strings.Cut(key, ":")
		if kind == "custom" {
			for _, g := range mine.Groups {
				if strconv.FormatInt(g.ID, 10) == name {
					name = g.Name
				}
			}
		}
		lines = append(lines, name+": "+strconv.Itoa(n))
	}
	slices.Sort(lines)
	if len(lines) == 0 {
		c.add(platform.StatusInfo, "no_unread")
		return nil
	}
	c.add(platform.StatusInfo, "chat_unread", "names", joined(lines))
	return nil
}

var staffEmail = Tool{
	Name: "email", Role: platform.Staff, run: runEmail,
	About:  "your newest email, or email with some words",
	Params: []Param{{Name: "words", About: "words to search your email for; empty for the newest"}},
}

func runEmail(ctx context.Context, c *call) error {
	if !c.running(ctx, "email", "email") {
		return nil
	}
	mail := c.s.At(c.s.Mail)
	var setup struct {
		Accounts []struct {
			ID int64 `json:"id"`
		} `json:"accounts"`
	}
	if err := mail.JSON(ctx, "/api/portal/email/setup", &setup); err != nil {
		c.failed("email", err)
		return nil
	}
	if len(setup.Accounts) == 0 {
		c.add(platform.StatusInfo, "no_mail_account")
		return nil
	}
	words, ask := c.args["words"], ""
	if words != "" {
		ask = "q=" + url.QueryEscape(words) + "&match=any"
	} else {
		var folders []struct {
			ID   int64  `json:"id"`
			Role string `json:"role"`
		}
		if err := mail.JSON(ctx, "/api/portal/email/accounts/"+strconv.FormatInt(setup.Accounts[0].ID, 10)+"/folders", &folders); err != nil {
			c.failed("email", err)
			return nil
		}
		for _, f := range folders {
			if f.Role == "inbox" {
				ask = "folder=" + strconv.FormatInt(f.ID, 10)
			}
		}
		if ask == "" {
			c.add(platform.StatusInfo, "no_mail")
			return nil
		}
	}
	var page struct {
		Messages []struct {
			From    string `json:"from_name"`
			Addr    string `json:"from_addr"`
			Subject string `json:"subject"`
			Date    string `json:"date"`
			Seen    bool   `json:"seen"`
			Snippet string `json:"snippet"`
		} `json:"messages"`
	}
	if err := mail.JSON(ctx, "/api/portal/email/messages?"+ask, &page); err != nil {
		c.failed("email", err)
		return nil
	}
	const newest = 6
	for i, m := range page.Messages {
		if i == newest {
			break
		}
		from := m.From
		if from == "" {
			from = m.Addr
		}
		code := "mail"
		if !m.Seen {
			code = "mail_new"
		}
		c.add(platform.StatusInfo, code, "from", from, "subject", cut(m.Subject, 80), "at", c.clock(m.Date), "text", cut(m.Snippet, 80))
	}
	if len(page.Messages) == 0 {
		c.add(platform.StatusInfo, "no_mail")
	}
	return nil
}

var staffMeetings = Tool{
	Name: "meetings", Role: platform.Staff, run: runMeetings,
	About: "the meetings you may read a transcript of: when, and who spoke",
}

func runMeetings(ctx context.Context, c *call) error {
	if !c.running(ctx, "meetings", "meeting-transcripts") {
		return nil
	}
	var page struct {
		Transcripts []struct {
			At       string   `json:"started_at"`
			Speakers []string `json:"speakers"`
		} `json:"transcripts"`
	}
	if err := c.s.At(c.s.Transcripts).JSON(ctx, "/api/portal/transcripts/list", &page); err != nil {
		c.failed("meetings", err)
		return nil
	}
	for i, m := range page.Transcripts {
		if i == maxFound {
			c.add(platform.StatusUnknown, "left_out", "count", strconv.Itoa(len(page.Transcripts)-maxFound))
			break
		}
		c.add(platform.StatusInfo, "meeting", "at", c.clock(m.At), "names", strings.Join(m.Speakers, ", "))
	}
	if len(page.Transcripts) == 0 {
		c.add(platform.StatusInfo, "no_meetings")
	}
	return nil
}

var staffPhone = Tool{
	Name: "phone", Role: platform.Staff, run: runPhone,
	About:  "your office phone extension and your colleagues'",
	Params: []Param{{Name: "name", About: "a colleague; empty for everyone"}},
}

func runPhone(ctx context.Context, c *call) error {
	if !c.running(ctx, "phone", "voip") {
		return nil
	}
	phone := c.s.At(c.s.Phone)
	// The page holds the phone's password too: it is not read into anything.
	var me struct {
		Extension *struct {
			Number string `json:"number"`
		} `json:"extension"`
	}
	if err := phone.JSON(ctx, "/api/portal/voip/me", &me); err != nil {
		c.failed("phone", err)
		return nil
	}
	if me.Extension == nil {
		c.add(platform.StatusInfo, "no_extension")
	} else {
		c.add(platform.StatusInfo, "my_extension", "number", me.Extension.Number)
	}
	var page struct {
		Entries []struct {
			Name   string `json:"name"`
			Number string `json:"number"`
		} `json:"entries"`
	}
	if err := phone.JSON(ctx, "/api/portal/voip/directory", &page); err != nil {
		c.failed("phone", err)
		return nil
	}
	wanted := platform.Words(c.args["name"])
	var lines []string
	for _, e := range page.Entries {
		if len(wanted) == 0 || within(wanted, platform.Words(e.Name)) {
			lines = append(lines, e.Name+" "+e.Number)
		}
	}
	if len(lines) > 0 {
		c.add(platform.StatusInfo, "extensions", "names", joined(lines))
	}
	return nil
}
