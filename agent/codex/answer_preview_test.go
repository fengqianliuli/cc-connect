package codex

import (
	"github.com/chenhg5/cc-connect/core"
	"strings"
	"testing"
	"time"
)

func TestSafeAnswerPreview(t *testing.T) {
	s := &appServerSession{ctx: t.Context(), mode: "readonly-unattended", events: make(chan core.Event, 8)}
	s.threadID.Store("thread")
	n := itemNotification{ThreadID: "thread", TurnID: "turn", Item: map[string]any{"type": "agentMessage", "id": "a", "phase": "commentary"}}
	data := []byte(`{"threadId":"thread","turnId":"turn","itemId":"a","delta":"` + strings.Repeat("测", 40) + `"}`)
	now := time.Now()
	s.previewItem(n)
	s.previewDelta(data, now)
	if len(s.events) != 0 {
		t.Fatal("commentary exposed")
	}
	n.Item["phase"] = nil
	s.previewItem(n)
	s.previewDelta(data, now)
	if len(s.events) != 1 || strings.Contains((<-s.events).Content, "测") {
		t.Fatal("unmarked text leaked")
	}
	n.Item["phase"] = "final_answer"
	s.previewItem(n)
	s.previewDelta([]byte(strings.Replace(string(data), "turn\",", "other\",", 1)), now)
	if len(s.events) != 0 {
		t.Fatal("foreign turn")
	}
	s.previewDelta(data, now)
	s.previewDelta(data, now)
	if len(s.events) != 1 || strings.Count((<-s.events).Content, "测") != 40 {
		t.Fatal("preview not throttled")
	}
	s.previewDelta(data, now.Add(2*time.Second))
	if len(s.events) != 1 || strings.Count((<-s.events).Content, "测") != 120 {
		t.Fatal("lost delta")
	}
}

func TestMCPProgressScope(t *testing.T) {
	s := &appServerSession{ctx: t.Context(), events: make(chan core.Event, 8), mcpItems: map[string]string{"item": "turn"}, currentTurn: "turn"}
	s.threadID.Store("thread")
	data := `{"threadId":"thread","turnId":"turn","itemId":"item","message":"sensitive text"}`
	for _, key := range []string{"thread", "turn", "item"} {
		s.handleNotification("item/mcpToolCall/progress", []byte(strings.Replace(data, "\""+key+"\"", "\"foreign\"", 1)))
	}
	if len(s.events) != 0 {
		t.Fatal("foreign progress")
	}
	s.handleNotification("item/mcpToolCall/progress", []byte(data))
	if len(s.events) != 1 {
		t.Fatal("missing progress")
	}
	if ev := <-s.events; ev.Type != core.EventMCPProgress || ev.Content != "" {
		t.Fatal("raw progress exposed")
	}
}

func TestStructuredProgress(t *testing.T) {
	s := &appServerSession{ctx: t.Context(), events: make(chan core.Event, 8), mcpItems: map[string]string{"a": "turn"}, currentTurn: "turn"}
	s.threadID.Store("t")
	for data, want := range map[string]string{`"total":10,"progress":2,"remainingSeconds":5`: "mcp:2/10:5", `"total":2,"progress":3`: "", `"progress":1`: ""} {
		s.handleNotification("item/mcpToolCall/progress", []byte(`{"threadId":"t","turnId":"turn","itemId":"a","message":"private",`+data+`}`))
		if got := (<-s.events).Content; got != want {
			t.Fatal(got)
		}
	}
}
