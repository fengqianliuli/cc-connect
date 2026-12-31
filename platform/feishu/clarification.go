package feishu

import (
	"context"
	"encoding/json"
	"strconv"

	"github.com/chenhg5/cc-connect/core"
	"github.com/larksuite/oapi-sdk-go/v3/event/dispatcher/callback"
)

// Install before starting the platform. Never route these actions to permission handlers.
func (p *Platform) SetClarificationHandler(fn func(string, string, string, string, string) bool) {
	p.clarificationHandler = fn
}

func (p *Platform) onClarification(ev *callback.CardActionTriggerEvent) *callback.CardActionTriggerResponse {
	if ev == nil || ev.EventV2Base == nil || ev.EventV2Base.Header == nil || ev.EventV2Base.Header.AppID != p.appID || ev.Event == nil {
		return nil
	}
	e := ev.Event
	if e.Context == nil || e.Operator == nil || e.Action == nil || e.Action.Tag != "button" {
		return nil
	}
	v := e.Action.Value
	q, _ := v["question"].(string)
	choice, _ := v["choice"].(string)
	if v["action"] != "bsw_clarify" || v["revision"] != "1" || q == "" || choice == "" {
		return nil
	}
	user, chat, mid := e.Operator.OpenID, e.Context.OpenChatID, e.Context.OpenMessageID
	if user == "" || chat == "" || mid == "" || !core.AllowList(p.allowFrom, user) || !core.AllowList(p.allowChat, chat) {
		return nil
	}
	if p.tenantOnly != "" && (ev.EventV2Base.Header.TenantKey != p.tenantOnly || stringValue(e.Operator.TenantKey) != p.tenantOnly) {
		return nil
	}
	if p.privatePair && (chat != p.allowChat || user != p.allowFrom) {
		return nil
	}
	toast := &callback.Toast{Type: "info", Content: "问题已失效、已回答或不属于当前用户。"}
	if p.clarificationHandler(chat, user, mid, q, choice) {
		toast.Content = "已收到选择。"
	}
	return &callback.CardActionTriggerResponse{Toast: toast}
}

// Patch an existing inline message. Values are opaque references, never executable commands.
func (p *Platform) UpdateQuestion(ctx context.Context, mid, id, text string, choices []string) error {
	type obj = map[string]any
	elements := []obj{{"tag": "markdown", "content": text}}
	for i, label := range append(append([]string{}, choices...), "取消") {
		choice := strconv.Itoa(i + 1)
		if i == len(choices) {
			choice = "cancel"
		}
		elements = append(elements, obj{"tag": "button", "type": "default", "text": obj{"tag": "plain_text", "content": label},
			"behaviors": []obj{{"type": "callback", "value": obj{"action": "bsw_clarify", "question": id, "choice": choice, "revision": "1"}}}})
	}
	body, err := json.Marshal(obj{"schema": "2.0", "config": obj{"update_multi": true}, "body": obj{"elements": elements}})
	if err != nil {
		return err
	}
	return p.patchCardMessage(ctx, mid, string(body))
}
