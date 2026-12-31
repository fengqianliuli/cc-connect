package feishu

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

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
	unknown := false
	if v["action"] == "bsw_control" && v["revision"] == "2" && choice != "" && q != "" {
		q = "op:" + q
	} else if v["action"] != "bsw_clarify" || v["revision"] != "1" || strings.HasPrefix(q, "op:") || q == "" || choice == "" {
		if v["action"] != "bsw_control" && v["action"] != "bsw_clarify" {
			return nil
		}
		unknown = true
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
	if !unknown && p.clarificationHandler != nil && p.clarificationHandler(chat, user, mid, q, choice) {
		toast.Content = "已收到选择。"
		if choice == "other" {
			toast.Content = "请回复这张卡片，使用字段名=具体值。"
		}
	}
	return &callback.CardActionTriggerResponse{Toast: toast}
}

// Patch an existing inline message. Values are opaque references, never executable commands.
func (p *Platform) UpdateQuestion(ctx context.Context, mid, id, text string, choices []string) error {
	buttons := make([][2]string, 0, len(choices)+2)
	for i, label := range choices {
		buttons = append(buttons, [2]string{strconv.Itoa(i + 1), label})
	}
	buttons = append(buttons, [2]string{"other", "其他 / 自定义"}, [2]string{"cancel", "取消"})
	return p.patchActions(ctx, mid, id, text, buttons, "bsw_clarify", "1")
}

// Keep business controls separate from command and permission callbacks.
func (p *Platform) UpdateActions(ctx context.Context, mid, id, text string, buttons [][2]string) error {
	return p.patchActions(ctx, mid, id, text, buttons, "bsw_control", "2")
}
func (p *Platform) patchActions(ctx context.Context, mid, id, text string, buttons [][2]string, action, revision string) error {
	type obj = map[string]any
	elements := []obj{{"tag": "markdown", "content": sanitizeCardMarkdownForCard(text)}}
	for _, button := range buttons {
		elements = append(elements, obj{"tag": "button", "type": "default", "text": obj{"tag": "plain_text", "content": button[1]},
			"behaviors": []obj{{"type": "callback", "value": obj{"action": action, "question": id, "choice": button[0], "revision": revision}}}})
	}
	body, err := json.Marshal(obj{"schema": "2.0", "config": obj{"update_multi": true}, "body": obj{"elements": elements}})
	if err != nil {
		return err
	}
	return p.patchCardMessage(ctx, mid, string(body))
}
