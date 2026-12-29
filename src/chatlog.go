package main

import (
	"cmp"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The record of everything that was said and done, of one visit or of the whole server.

const linesAtOnce = 200

// logGroups sorts the kinds of lines for the filter.
var logGroups = map[string][]string{
	"talk":     {"chat", "admin"},
	"commands": {"command"},
	"server":   {"answer", "notice", "server"},
	"events":   {"join", "leave", "paused", "unpaused", "loaded", "milestone", "phase", "fuse", "derailed"},
	"trouble":  {"kicked", "banned", "rule_kick", "rule_warned", "rule_ban"},
}

type logLine struct {
	ChatMessage
	Key string `json:"key"` // whom the line belongs to
}

// logLines returns the newest lines that match, oldest first.
func (s *store) logLines(where string, args []any, limit int) (out []logLine, more bool, err error) {
	rows, err := s.db.Query(`SELECT c.id,c.time,c.kind,c.author,c.text,c.visit,IFNULL(v.pubkey,'?') FROM chat c LEFT JOIN visits v ON v.id=c.visit
		WHERE `+where+` ORDER BY c.id DESC LIMIT ?`, append(slices.Clone(args), limit+1)...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	out = []logLine{}
	for rows.Next() {
		var l logLine
		if err := rows.Scan(&l.ID, &l.Time, &l.Kind, &l.Author, &l.Text, &l.visit, &l.Key); err != nil {
			return nil, false, err
		}
		switch l.Key {
		case "":
			l.Key = noKey
		case "?":
			l.Key = ""
		}
		out = append(out, l)
	}
	if len(out) > limit {
		out, more = out[:limit], true
	}
	slices.Reverse(out)
	return out, more, rows.Err()
}

// meanwhile returns everything that happened on the server during a visit. The lines of the visit
// itself are there even when they were written a moment after its end.
func (s *store) meanwhile(v *pastVisit, before int64, limit int) ([]logLine, bool, error) {
	if before <= 0 {
		before = 1 << 62
	}
	end := time.Now().UTC().Add(time.Hour)
	if v.End != nil {
		end = *v.End
	}
	return s.logLines(`c.id<? AND c.time BETWEEN ? AND ? AND (c.visit=? OR c.time BETWEEN ? AND ?)`,
		[]any{before, v.Start.Add(-5 * time.Second), end.Add(10 * time.Second), v.ID, v.Start, end}, limit)
}

// getHistoryRecord returns the older part of a long visit.
func (s *server) getHistoryRecord(w http.ResponseWriter, r *http.Request, _ *Admin) {
	id, _ := strconv.ParseInt(r.URL.Query().Get("visit"), 10, 64)
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	v := &pastVisit{ID: id}
	if s.db.db.QueryRow(`SELECT started,ended FROM visits WHERE id=?`, id).Scan(&v.Start, &v.End) != nil {
		fail(w, http.StatusNotFound, "not_found")
		return
	}
	lines, more, err := s.db.meanwhile(v, before, linesAtOnce)
	if err != nil {
		oops(w, err)
		return
	}
	reply(w, map[string]any{"lines": lines, "more": more})
}

// logFilter turns the choice on the page into a condition.
func logFilter(get func(string) string) (where string, args []any, err error) {
	parts := []string{"1=1"}
	add := func(p string, a ...any) { parts, args = append(parts, p), append(args, a...) }
	if q := strings.TrimSpace(get("q")); q != "" {
		like := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q) + "%"
		add("(c.text LIKE ? OR c.author LIKE ?)", like, like)
	}
	for _, x := range [][2]string{{"from", "c.time>=?"}, {"to", "c.time<=?"}} {
		if v := get(x[0]); v != "" {
			t, err := time.Parse(time.RFC3339, v)
			if err != nil {
				return "", nil, codeError("bad_request")
			}
			add(x[1], t.UTC())
		}
	}
	if who := get("who"); who != "" {
		if !validKey(who) {
			return "", nil, codeError("bad_request")
		}
		add("v.pubkey=?", ownKey(who))
	}
	if groups := get("groups"); groups != "" {
		marks := []string{}
		for _, g := range strings.Split(groups, ",") {
			for _, k := range logGroups[g] {
				marks = append(marks, "?")
				args = append(args, k)
			}
		}
		if len(marks) == 0 {
			return "", nil, codeError("bad_request")
		}
		parts = append(parts, "c.kind IN ("+strings.Join(marks, ",")+")")
	}
	if v := get("before"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return "", nil, codeError("bad_request")
		}
		add("c.id<?", id)
	}
	return strings.Join(parts, " AND "), args, nil
}

func (s *server) getHistorySearch(w http.ResponseWriter, r *http.Request, a *Admin) {
	q := r.URL.Query()
	where, args, err := logFilter(q.Get)
	if err != nil {
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	limit := linesAtOnce
	if q.Get("file") == "1" {
		limit = 100000
	}
	lines, more, err := s.db.logLines(where, args, limit)
	if err != nil {
		oops(w, err)
		return
	}
	if q.Get("file") != "1" {
		reply(w, map[string]any{"lines": lines, "more": more})
		return
	}
	s.log(a, "history_export", "%d", len(lines))
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="factory-log-`+time.Now().Format("20060102-1504")+`.txt"`)
	fmt.Fprintf(w, "Lines: %d\nTimes: %s\n\n", len(lines), time.Now().Format("MST -07:00"))
	for _, l := range lines {
		fmt.Fprintln(w, l.Time.Local().Format("2006-01-02 15:04:05")+"  "+plainLine(l.ChatMessage))
	}
}

// getHistoryAround returns what happened just before and after one line.
func (s *server) getHistoryAround(w http.ResponseWriter, r *http.Request, _ *Admin) {
	id, _ := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	before, _, err := s.db.logLines("c.id<=?", []any{id}, 13)
	if err != nil {
		oops(w, err)
		return
	}
	last := id
	if err := s.db.db.QueryRow(`SELECT IFNULL(MAX(id),0) FROM (SELECT id FROM chat WHERE id>? ORDER BY id LIMIT 12) x`, id).Scan(&last); err != nil {
		oops(w, err)
		return
	}
	after, _, err := s.db.logLines("c.id>? AND c.id<=?", []any{id, last}, 12)
	if err != nil {
		oops(w, err)
		return
	}
	reply(w, append(before, after...))
}

// plainLine is a line of the record as a text.
func plainLine(m ChatMessage) string {
	switch m.Kind {
	case "chat", "admin":
		return m.Author + ": " + m.Text
	case "command":
		return m.Author + " > " + m.Text
	case "answer", "notice":
		return "Server -> " + cmp.Or(m.Author, "everyone") + ": " + strings.ReplaceAll(m.Text, "\n", " / ")
	}
	return "* " + strings.TrimSpace(strings.TrimSpace(m.Author+" "+m.Kind)+" "+m.Text)
}

// told keeps what the server wrote to everybody.
func (h *history) told(kind, text string) { h.store(ChatMessage{Kind: kind, Text: text}) }
