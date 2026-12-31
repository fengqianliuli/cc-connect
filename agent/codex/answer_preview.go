package codex

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/chenhg5/cc-connect/core"
)

// Owned by the app-server notification reader. Unphased messages can still
// become tool commentary, so only count those characters without storing them.
type answerPreview struct {
	thread, turn, item string
	final              bool
	chars, sent        int
	text               []rune
	last               time.Time
}

func (s *appServerSession) previewItem(n itemNotification) {
	s.preview = answerPreview{}
	if s.mode != "readonly-unattended" || n.Item["type"] != "agentMessage" || n.ThreadID == "" || n.TurnID == "" || n.ThreadID != s.CurrentSessionID() {
		return
	}
	id, _ := n.Item["id"].(string)
	phase, _ := n.Item["phase"].(string)
	if id == "" || (phase != "" && phase != "final_answer") {
		return
	}
	s.preview = answerPreview{thread: n.ThreadID, turn: n.TurnID, item: id, final: phase == "final_answer"}
}

func (s *appServerSession) previewDelta(raw json.RawMessage, now time.Time) {
	p := &s.preview
	if p.item == "" {
		return
	}
	var d struct{ ThreadID, TurnID, ItemID, Delta string }
	if json.Unmarshal(raw, &d) != nil || d.ThreadID != p.thread || d.TurnID != p.turn || d.ItemID != p.item || d.Delta == "" {
		return
	}
	p.chars += utf8.RuneCountInString(d.Delta)
	if p.final && len(p.text) < 2000 {
		for _, r := range d.Delta {
			p.text = append(p.text, r)
			if len(p.text) == 2000 {
				break
			}
		}
	}
	if p.chars-p.sent < 30 || now.Sub(p.last) < 1500*time.Millisecond || p.sent >= 2000 {
		return
	}
	body := fmt.Sprintf("正在生成回答，已生成 %d 字…", p.chars)
	if p.final {
		body = strings.TrimSpace(string(p.text))
		if body == "" || strings.HasPrefix(body, "NO_REPLY") {
			return
		}
		body += "\n\n…"
	}
	p.sent = p.chars
	p.last = now
	s.emit(core.Event{Type: core.EventAnswerPreview, Content: body})
}
