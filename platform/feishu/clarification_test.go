package feishu

import (
	larkevent "github.com/larksuite/oapi-sdk-go/v3/event"
	"github.com/larksuite/oapi-sdk-go/v3/event/dispatcher/callback"
	"testing"
)

func TestGatewayQuestionIdentity(t *testing.T) {
	tenant := "company"
	p := &Platform{gatewayManaged: true, tenantOnly: tenant, appID: "app", allowFrom: "*", allowChat: "*"}
	calls := 0
	p.SetClarificationHandler(func(chat, user, mid, q, choice string) bool {
		calls++
		return chat == "oc_1" && user == "ou_1" && mid == "om_1" && q == "question" && choice == "1"
	})
	header := &larkevent.EventHeader{TenantKey: tenant, AppID: "app"}
	action := &callback.CallBackAction{Tag: "button", Value: map[string]any{"action": "bsw_clarify", "revision": "1", "question": "question", "choice": "1"}}
	operator := &callback.Operator{OpenID: "ou_1", TenantKey: &tenant}
	event := &callback.CardActionTriggerEvent{EventV2Base: &larkevent.EventV2Base{Header: header}, Event: &callback.CardActionTriggerRequest{Operator: operator, Action: action, Context: &callback.Context{OpenChatID: "oc_1", OpenMessageID: "om_1"}}}
	if resp, e := p.onCardAction(event); e != nil || resp == nil || resp.Toast.Content != "已收到选择。" {
		t.Fatal(resp, e)
	}
	header.AppID = "other"
	p.onCardAction(event)
	header.AppID = "app"
	header.TenantKey = "other"
	p.onCardAction(event)
	header.TenantKey = tenant
	operator.TenantKey = nil
	p.onCardAction(event)
	operator.TenantKey = &tenant
	action.Value["revision"] = "2"
	p.onCardAction(event)
	action.Value["revision"] = "1"
	action.Value["action"] = "cmd:/cancel"
	p.onCardAction(event)
	if calls != 1 {
		t.Fatal(calls)
	}
}

func TestControlRevisionIsolation(t *testing.T) {
	p := &Platform{gatewayManaged: true, privatePair: true, allowFrom: "ou_p", allowChat: "oc_p", appID: "app"}
	calls := 0
	p.SetClarificationHandler(func(chat, user, mid, token, choice string) bool {
		if token != "op:token" || choice != "stop" {
			t.Fatal(token, choice)
		}
		calls++
		return true
	})
	v := map[string]any{"action": "bsw_control", "revision": "2", "question": "token", "choice": "stop"}
	ev := &callback.CardActionTriggerEvent{EventV2Base: &larkevent.EventV2Base{Header: &larkevent.EventHeader{AppID: "app"}}, Event: &callback.CardActionTriggerRequest{Operator: &callback.Operator{OpenID: "ou_p"}, Context: &callback.Context{OpenChatID: "oc_p", OpenMessageID: "om_1"}, Action: &callback.CallBackAction{Tag: "button", Value: v}}}
	p.onCardAction(ev)
	v["revision"] = "1"
	p.onCardAction(ev)
	v["revision"] = "2"
	v["action"] = "bsw_clarify"
	p.onCardAction(ev)
	if calls != 1 {
		t.Fatal(calls)
	}
}
