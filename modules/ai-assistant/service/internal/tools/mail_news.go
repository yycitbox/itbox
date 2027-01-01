package tools

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"it-platform/ai/internal/platform"
)

// What a person wants to know in the morning: what has not been read, and what
// was read and still waits for an answer.

var staffMailNews = Tool{
	Name: "mail_news", Role: platform.Staff, run: runMailNews,
	About: "your unread email and the recent email still waiting for your answer, to summarize them",
}

const (
	newsShown  = 8
	waitsFor   = 7 * 24 * time.Hour // older mail is no longer waiting
	newsOfBody = 250                // characters of each
)

// Nobody waits for an answer to these.
func automatic(addr string) bool {
	local, _, _ := strings.Cut(strings.ToLower(addr), "@")
	local = strings.NewReplacer("-", "", "_", "", ".", "").Replace(local)
	return strings.Contains(local, "noreply") || strings.Contains(local, "donotreply") || local == "mailerdaemon"
}

func runMailNews(ctx context.Context, c *call) error {
	accounts := c.mailAccounts(ctx)
	if len(accounts) == 0 {
		return nil
	}
	var unread, waiting []MailHead
	for _, account := range accounts {
		heads, err := Inbox(ctx, c.s, account)
		if err != nil {
			c.failed("email", err)
			return nil
		}
		for _, m := range heads {
			at, err := time.Parse(time.RFC3339, m.Date)
			switch {
			case !m.Seen:
				unread = append(unread, m)
			case !m.Answered && !automatic(m.FromAddr) && err == nil && time.Since(at) < waitsFor:
				waiting = append(waiting, m)
			}
		}
	}
	if len(unread)+len(waiting) == 0 {
		c.add(platform.StatusInfo, "no_mail_news")
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, searchTime)
	defer cancel()
	// Room is kept for what waits, however much is unread.
	shownUnread := min(len(unread), newsShown-min(len(waiting), newsShown/2))
	all := slices.Concat(unread[:shownUnread], waiting[:min(len(waiting), newsShown-shownUnread)])
	c.add(platform.StatusInfo, "mail_count", "unread", strconv.Itoa(len(unread)), "waiting", strconv.Itoa(len(waiting)))
	for i, m := range all {
		code, text := "mail_unread", m.Snippet
		if i >= shownUnread {
			code = "mail_waiting"
		}
		if full, err := OpenMail(ctx, c.s, m.ID); err == nil {
			text = strings.Join(strings.Fields(full.Text), " ")
		}
		c.add(platform.StatusInfo, code, "id", strconv.FormatInt(m.ID, 10), "from", m.Sender(), "subject", cut(m.Subject, 80), "at", c.clock(m.Date), "text", cut(text, newsOfBody))
	}
	if left := len(unread) + len(waiting) - len(all); left > 0 {
		c.add(platform.StatusUnknown, "left_out", "count", strconv.Itoa(left))
	}
	return nil
}
