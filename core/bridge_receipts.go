package core

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
)

type bridgeReceipts struct{ dir, release string }

// EnableReceipts must run before listening. One writer owns a data directory.
func (bs *BridgeServer) EnableReceipts(dir, release string) error {
	if dir == "" || release == "" {
		return fmt.Errorf("bridge: missing receipt directory or release")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("bridge: create receipt directory: %w", err)
	}
	bs.receipts = &bridgeReceipts{dir, release}
	return nil
}

func (r *bridgeReceipts) path(platform, id string) string {
	return filepath.Join(r.dir, fmt.Sprintf("%x", sha256.Sum256([]byte(platform+"\x00"+id))))
}

// An empty or truncated record is ambiguous and must never be retried automatically.
func (r *bridgeReceipts) status(path string) string {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return "missing"
	}
	switch string(data) {
	case "accepted", "running", "ended":
		return string(data)
	}
	return "unknown"
}

func writeReceipt(path, state string, exclusive bool) error {
	flags := os.O_WRONLY | os.O_TRUNC
	if exclusive {
		flags = os.O_WRONLY | os.O_CREATE | os.O_EXCL
	}
	f, err := os.OpenFile(path, flags, 0600)
	if err != nil {
		return err
	}
	if _, err = f.WriteString(state); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err
}

func (a *bridgeAdapter) receipt(id, kind, state string) {
	if err := writeJSON(a.conn, &a.writeMu, map[string]any{"type": kind, "request_id": id, "turn_id": id, "state": state}); err != nil {
		slog.Warn("bridge: cannot deliver receipt", "error", err)
	}
}

func (a *bridgeAdapter) reportStatus(raw json.RawMessage) {
	var m bridgeMessage
	if json.Unmarshal(raw, &m) != nil || m.RequestID == "" || a.server.receipts == nil {
		return
	}
	r := a.server.receipts
	a.receipt(m.RequestID, "turn_status", r.status(r.path(a.platform, m.RequestID)))
}

func (a *bridgeAdapter) beginRequest(m bridgeMessage, msg *Message) bool {
	r := a.server.receipts
	if r == nil {
		a.receipt(m.RequestID, "turn_status", "unsupported")
		return false
	}
	path := r.path(a.platform, m.RequestID)
	if err := writeReceipt(path, "accepted", true); err != nil {
		if !os.IsExist(err) {
			slog.Error("bridge: cannot persist request", "error", err)
		}
		a.receipt(m.RequestID, "turn_status", r.status(path))
		return false
	}
	a.receipt(m.RequestID, "message_ack", "accepted")
	update := func(kind, state string) {
		if err := writeReceipt(path, state, false); err != nil {
			slog.Error("bridge: cannot update receipt", "error", err)
			return
		}
		a.receipt(m.RequestID, kind, state)
	}
	msg.OnAccepted = func() { update("turn_started", "running") }
	msg.onTurnEnd = func() { update("turn_ended", "ended") }
	return true
}

// reportStage sends only a fixed lifecycle code, never tool arguments or output.
func (bp *BridgePlatform) reportStage(target any, stage string) {
	bp.sendProgress(target, stage, "")
}
func (bp *BridgePlatform) sendProgress(target any, stage, content string) {
	rc, ok := target.(*bridgeReplyCtx)
	if !ok || rc == nil || rc.ReplyCtx == "" {
		return
	}
	a := bp.server.getAdapter(rc.Platform)
	if a == nil || (stage == "tool" && !a.capabilities["tool_stage_v1"]) || !a.capabilities["turn_progress"] || (stage == "preview" && !a.capabilities["answer_preview"]) {
		return
	}
	if err := bp.server.sendToAdapter(rc.Platform, map[string]any{
		"type": "turn_progress", "session_key": rc.SessionKey, "reply_ctx": rc.ReplyCtx, "state": stage, "content": content,
	}); err != nil {
		slog.Warn("bridge: progress unavailable")
	}
}

// A field hint can only select a gateway-defined question. It grants no tool permissions.
func (bp *BridgePlatform) sendClarification(target any, field string) {
	rc, ok := target.(*bridgeReplyCtx)
	if !ok || rc == nil || rc.ReplyCtx == "" {
		return
	}
	a := bp.server.getAdapter(rc.Platform)
	if a == nil || !a.capabilities["clarification_v1"] {
		return
	}
	if err := bp.server.sendToAdapter(rc.Platform, map[string]any{"type": "clarification_requested", "session_key": rc.SessionKey, "reply_ctx": rc.ReplyCtx, "field": field}); err != nil {
		slog.Warn("bridge: clarification unavailable")
	}
}
