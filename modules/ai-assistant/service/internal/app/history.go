package app

// Each question and what was said to it is kept in a chat of its owner's, and
// what the model is told was said before comes from there.

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"it-platform/ai/internal/auth"
	"it-platform/ai/internal/chats"
	"it-platform/ai/internal/think"
	"it-platform/ai/internal/tools"
)

const maxTitle = 60

func staffOwner(user string) string { return "staff:" + user }

func (a *App) adminOwner(r *http.Request) (string, error) {
	c, err := r.Cookie(adminCookie)
	if err != nil {
		return "", err
	}
	email, err := auth.ValidateAdminSession(r.Context(), a.DB, c.Value)
	return "admin:" + email, err
}

// earlier is what is already in the chat a question names. It answers the
// request itself, and reports false, when that chat isn't the caller's.
func (a *App) earlier(w http.ResponseWriter, r *http.Request, owner string, chat int64) (chats.Chat, []chats.Message, bool) {
	if chat == 0 {
		return chats.Chat{}, nil, true
	}
	c, messages, err := a.Chats.Read(r.Context(), owner, chat)
	if errors.Is(err, chats.ErrNotFound) {
		problem(w, http.StatusNotFound, "no_chat")
		return c, nil, false
	}
	// A question is still worth answering when what came before can't be read.
	if err != nil {
		log.Printf("chats: read: %v", err)
	}
	return c, messages, true
}

// turns is the last n exchanges, as the model is told them.
func turns(messages []chats.Message, n int) []think.Turn {
	var all []think.Turn
	for _, m := range messages {
		said := m.Answer
		if said == "" {
			var words []string
			for _, f := range m.Detail.Quick {
				words = append(words, english(f))
			}
			for _, f := range m.Detail.Facts {
				words = append(words, tools.English(f.Finding))
			}
			said = strings.Join(words, " ")
		}
		if said != "" {
			all = append(all, think.Turn{Question: cut(m.Question, maxQuestion), Answer: cut(said, 500)})
		}
	}
	return all[max(0, len(all)-n):]
}

// record is one exchange being saved. With message 0 it couldn't be, and the
// person is told; they get the answer all the same.
type record struct {
	a       *App
	chat    chats.Chat
	message int64
	answer  string
	detail  chats.Detail
	failed  bool
	done    bool
}

func (a *App) record(ctx context.Context, owner string, chat int64, file, question string) *record {
	rec := &record{a: a}
	var err error
	rec.chat, rec.message, _, err = a.Chats.Start(context.WithoutCancel(ctx), owner, chat, file, question)
	if err != nil {
		log.Printf("chats: start: %v", err)
		rec.message = 0
	}
	return rec
}

type chatLine struct {
	Type  string `json:"type"` // chat, unsaved
	Chat  int64  `json:"chat,omitempty"`
	Title string `json:"title,omitempty"`
}

// opening is the first line of a stream: the chat this is saved in.
func (rec *record) opening() chatLine {
	if rec.message == 0 {
		return chatLine{Type: "unsaved"}
	}
	return chatLine{Type: "chat", Chat: rec.chat.ID, Title: rec.chat.Title}
}

// saw keeps what of an event belongs to the exchange.
func (rec *record) saw(event any) {
	d := &rec.detail
	switch e := event.(type) {
	case think.Event:
		switch e.Type {
		case "step":
			d.Steps = append(d.Steps, e.Tool)
		case "facts":
			d.Facts = append(d.Facts, e.Facts...)
		case "ask":
			rec.answer = e.Text
		case "opinion":
			rec.answer, d.Unchecked, d.General = e.Text, e.Unchecked, e.General
		case "no_facts":
			d.Code = e.Type
		case "error":
			d.Code, rec.failed = e.Code, true
		}
	case filesLine:
		d.Files = encoded(e.Files)
		var names []string
		for _, f := range e.Files {
			names = append(names, f.Name)
		}
		// So that "ask about it" has something to stand on.
		if len(names) > 0 {
			rec.answer = strings.Join(names, ", ")
		}
	case webLine:
		d.Web = &chats.WebNote{Query: e.Query, Sources: e.Sources}
	case line:
		switch e.Type {
		case "quick":
			d.Quick = e.Findings
		case "refused":
			d.Code = e.Code
		}
	}
}

// finish saves the exchange once, also when the person stopped waiting for it,
// and reports whether it is saved.
func (rec *record) finish(ctx context.Context) bool {
	if rec.done || rec.message == 0 {
		return rec.message != 0
	}
	rec.done = true
	state := chats.Done
	switch {
	case ctx.Err() != nil:
		state = chats.Stopped
	case rec.failed:
		state = chats.Failed
	}
	save, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := rec.a.Chats.Finish(save, rec.message, rec.answer, rec.detail, state); err != nil {
		log.Printf("chats: finish: %v", err)
		return false
	}
	return true
}

// unanswered ends a question that got no answer. When the person has gone it is
// kept, as stopped; otherwise the page puts it back in its box, so nothing of it
// stays.
func (rec *record) unanswered(ctx context.Context) {
	if ctx.Err() != nil {
		rec.finish(ctx)
		return
	}
	if rec.done || rec.message == 0 {
		return
	}
	rec.done = true
	drop, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := rec.a.Chats.Drop(drop, rec.message); err != nil {
		log.Printf("chats: drop: %v", err)
	}
}

// answered saves an exchange answered in one piece, and says in the reply where.
// The answer is made, so it is kept even if the page has gone.
func (rec *record) answered(ctx context.Context, answer string, detail chats.Detail, body map[string]any) map[string]any {
	rec.answer, rec.detail = answer, detail
	if !rec.finish(context.WithoutCancel(ctx)) {
		body["unsaved"] = true
		return body
	}
	body["chat"], body["title"] = rec.chat.ID, rec.chat.Title
	return body
}

// keep saves an exchange answered in one piece, and says in the reply where.
func (a *App) keep(r *http.Request, owner string, chat int64, file, question, answer string, detail chats.Detail, body map[string]any) map[string]any {
	return a.record(r.Context(), owner, chat, file, question).answered(r.Context(), answer, detail, body)
}

func encoded(v any) json.RawMessage {
	data, err := json.Marshal(v)
	if err != nil {
		log.Printf("chats: %v", err)
		return nil
	}
	return data
}

// The pages of past chats, for whoever owns them.

func (a *App) staffChats(h func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return a.employee(func(w http.ResponseWriter, r *http.Request, user string) {
		if ok, err := a.mayUse(r, "ai-assistant"); err != nil || !ok {
			refused(w, err)
			return
		}
		h(w, r, staffOwner(user))
	})
}

func (a *App) adminChats(h func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return a.admin(func(w http.ResponseWriter, r *http.Request) {
		owner, err := a.adminOwner(r)
		if err != nil {
			reply(w, http.StatusUnauthorized, nil)
			return
		}
		h(w, r, owner)
	})
}

func (a *App) listChats(w http.ResponseWriter, r *http.Request, owner string) {
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	list, more, err := a.Chats.List(r.Context(), owner, offset)
	if err != nil {
		fail(w, err)
		return
	}
	if list == nil {
		list = []chats.Chat{}
	}
	reply(w, http.StatusOK, map[string]any{"chats": list, "more": more})
}

func chatID(r *http.Request) int64 {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id
}

// changed answers for one chat: what was asked for, or that there is no such.
func changed(w http.ResponseWriter, err error, status int, body any) {
	switch {
	case errors.Is(err, chats.ErrNotFound):
		problem(w, http.StatusNotFound, "no_chat")
	case err != nil:
		fail(w, err)
	default:
		reply(w, status, body)
	}
}

func (a *App) openChat(w http.ResponseWriter, r *http.Request, owner string) {
	chat, messages, err := a.Chats.Get(r.Context(), owner, chatID(r))
	if messages == nil {
		messages = []chats.Message{}
	}
	changed(w, err, http.StatusOK, map[string]any{"chat": chat, "messages": messages})
}

func (a *App) renameChat(w http.ResponseWriter, r *http.Request, owner string) {
	var in struct {
		Title string `json:"title"`
	}
	if !read(w, r, &in) {
		return
	}
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" || utf8.RuneCountInString(in.Title) > maxTitle {
		problem(w, http.StatusBadRequest, "a name of up to 60 characters is needed")
		return
	}
	changed(w, a.Chats.Rename(r.Context(), owner, chatID(r), in.Title), http.StatusNoContent, nil)
}

func (a *App) deleteChat(w http.ResponseWriter, r *http.Request, owner string) {
	// The chat's jobs go with it; what the platform holds for them must be
	// told first, while it is still known.
	gone, err := a.Jobs.OfChat(r.Context(), owner, chatID(r))
	if err != nil {
		fail(w, err)
		return
	}
	if err = a.Chats.Delete(r.Context(), owner, chatID(r)); err == nil {
		for _, j := range gone {
			a.ended(r.Context(), j)
		}
	}
	changed(w, err, http.StatusNoContent, nil)
}
