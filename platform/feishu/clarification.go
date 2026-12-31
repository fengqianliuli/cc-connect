package feishu

import (
	"context"
	"encoding/json"
	"errors"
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

// GatewayCard keeps all model output in Markdown, separate from trusted controls.
type GatewayCard struct {
	Title, Body, Hint, Feedback, Menu string
	Fields                            []string
	Rating                            string
	Panels                            [][2]string
	Page, Pages                       int
	Notice                            string
}

// Patch the same message so replies and callbacks keep their original anchor.
func (p *Platform) UpdateQuestion(ctx context.Context, mid, id string, card GatewayCard, choices []string) error {
	buttons := make([][2]string, 0, len(choices)+2)
	for i, label := range choices {
		n := strconv.Itoa(i + 1)
		buttons = append(buttons, [2]string{n, n + ". " + label})
	}
	buttons = append(buttons, [2]string{"other", "其他 / 自定义"}, [2]string{"cancel", "取消"})
	return p.patchActions(ctx, mid, id, card, buttons, "bsw_clarify", "1")
}

func (p *Platform) UpdateActions(ctx context.Context, mid, id string, card GatewayCard, buttons [][2]string) error {
	return p.patchActions(ctx, mid, id, card, buttons, "bsw_control", "2")
}

func (p *Platform) patchActions(ctx context.Context, mid, id string, card GatewayCard, buttons [][2]string, action, revision string) error {
	body, err := renderGatewayCard(id, card, buttons, action, revision)
	if err != nil {
		return err
	}
	if len(body) > maxRichCardJSONBytes {
		return errors.New("gateway card exceeds patch budget")
	}
	return p.patchCardMessage(ctx, mid, string(body))
}

type gatewayElement = map[string]any

func gatewayRow(items ...gatewayElement) gatewayElement {
	if len(items) == 1 {
		return items[0]
	}
	columns := make([]gatewayElement, 0, len(items))
	for _, item := range items {
		columns = append(columns, gatewayElement{"tag": "column", "width": "weighted", "weight": 1, "vertical_align": "center", "elements": []gatewayElement{item}})
	}
	return gatewayElement{"tag": "column_set", "flex_mode": "none", "horizontal_spacing": "8px", "columns": columns}
}

func renderGatewayCard(id string, card GatewayCard, buttons [][2]string, action, revision string) ([]byte, error) {
	type obj = gatewayElement
	template := "blue"
	var options []obj
	controls := make(map[string]obj)
	for _, button := range buttons {
		key, label := button[0], button[1]
		style := "default"
		switch key {
		case "up":
			style = "primary"
		case "down":
			style = "danger"
		case "full":
			style = "primary_text"
		case "next":
			style = "primary"
		case "download":
			template = "green"
			style = "primary_filled"
		case "stop":
			style = "danger"
		case "other":
			style = "primary_text"
		case "cancel":
			style = "text"
		}
		value := obj{"action": action, "question": id, "choice": key, "revision": revision}
		b := obj{"tag": "button", "type": style, "width": "fill", "text": obj{"tag": "plain_text", "content": label},
			"behaviors": []obj{{"type": "callback", "value": value}}}
		if (key == "up" || key == "down") && card.Rating != "" {
			b["disabled"] = true
			if card.Feedback != "" {
				b["disabled_tips"] = obj{"tag": "plain_text", "content": card.Feedback}
			}
			if key == card.Rating {
				b["text"] = obj{"tag": "plain_text", "content": "✓ " + label}
			} else {
				b["type"] = "default"
			}
		}
		if key == "next" || key == "prev" {
			b["disabled"] = (key == "prev" && card.Page == 1) || (key == "next" && card.Page == card.Pages)
			value["choice"] = key + ":" + strconv.Itoa(card.Page)
		}
		if action == "bsw_clarify" && key != "other" && key != "cancel" {
			options = append(options, b)
		} else {
			controls[key] = b
		}
	}
	if controls["report"] != nil && controls["download"] == nil {
		controls["report"]["type"] = "primary_filled"
	}
	var elements []obj
	add := func(items ...obj) { elements = append(elements, items...) }
	divider := obj{"tag": "hr"}
	caption := func(text string) {
		if text != "" {
			add(obj{"tag": "markdown", "text_size": "notation", "content": text})
		}
	}
	segments := []string{card.Body}
	for _, panel := range card.Panels {
		segments = append(segments, panel[1])
	}
	clean := sanitizeCardMarkdownSegmentsForCard(segments)
	body := obj{"tag": "markdown", "content": clean[0]}
	if len(card.Fields) > 0 {
		var fields []obj
		for _, v := range card.Fields {
			fields = append(fields, obj{"tag": "markdown", "content": v})
		}
		add(gatewayRow(fields...))
	}
	if stop := controls["stop"]; stop != nil && len([]rune(card.Body)) <= 20 {
		add(gatewayRow(body, stop))
	} else {
		add(body)
		if stop != nil {
			add(stop)
		}
	}
	if action == "bsw_clarify" {
		for len(options) > 0 {
			n := min(2, len(options))
			add(gatewayRow(options[:n]...))
			options = options[n:]
		}
		caption(card.Hint)
		add(divider, gatewayRow(controls["other"], controls["cancel"]))
	}
	for i, panel := range card.Panels {
		add(obj{"tag": "collapsible_panel", "expanded": false, "background_color": "grey", "padding": "8px 12px",
			"header": obj{"title": obj{"tag": "plain_text", "content": panel[0]},
				"icon":          obj{"tag": "standard_icon", "token": "down-small-ccm_outlined", "color": "grey", "size": "16px 16px"},
				"icon_position": "right", "icon_expanded_angle": -180},
			"elements": []obj{{"tag": "markdown", "content": clean[i+1]}}})
	}
	caption(card.Notice)
	if card.Pages > 1 {
		add(gatewayRow(controls["prev"], obj{"tag": "markdown", "text_align": "center", "content": strconv.Itoa(card.Page) + " / " + strconv.Itoa(card.Pages)}, controls["next"]))
	}
	if full := controls["full"]; full != nil {
		add(full)
	}
	if download := controls["download"]; download != nil {
		add(download)
	}
	if controls["up"] != nil {
		add(divider)
		add(gatewayRow(controls["up"], controls["down"]))
		if card.Rating != "" {
			caption(card.Feedback)
		}
	}
	if controls["report"] != nil {
		if card.Menu != "" {
			add(divider)
			caption(card.Menu)
		}
		add(controls["report"], gatewayRow(controls["guide"], controls["files"]))
		if card.Hint != "" {
			add(divider)
			caption(card.Hint)
		}
	}
	return json.Marshal(obj{"schema": "2.0", "config": obj{"update_multi": true},
		"header": obj{"template": template, "title": obj{"tag": "plain_text", "content": card.Title}},
		"body":   obj{"vertical_spacing": "12px", "elements": elements}})
}
