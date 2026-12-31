package feishu

import (
	"encoding/json"
	app "github.com/larksuite/oapi-sdk-go/v3/service/application/v6"
	"testing"
)

func TestGatewayMenuAndRelay(t *testing.T) {
	p := &Platform{gatewayManaged: true, tenantOnly: "company", appID: "app", allowFrom: "*", allowChat: "*"}
	p.SetMenuResponses(map[string]string{"guide": "help", "files": "files", "report": "report"})
	var ev app.P2BotMenuV6
	if err := json.Unmarshal([]byte(`{"header":{"app_id":"app","tenant_key":"company"},"event":{"operator":{"operator_id":{"open_id":"ou_a"}},"event_key":"guide"}}`), &ev); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"guide": "help", "files": "files", "report": "report", "/shell": ""} {
		*ev.Event.EventKey = key
		if _, body := p.gatewayMenu(&ev); body != want {
			t.Fatal(key, body)
		}
	}
	*ev.Event.EventKey = "guide"
	ev.EventV2Base.Header.TenantKey = "other"
	if _, body := p.gatewayMenu(&ev); body != "" {
		t.Fatal("tenant")
	}
	p.SetLocalEvents()
	data := []byte(`{"header":{"app_id":"app","tenant_key":"company"},"event":{"operator":{"open_id":"ou_a","tenant_key":"company"},"context":{"open_chat_id":"oc_a","open_message_id":"om_a"},"action":{"tag":"button","value":{"action":"bsw_control","revision":"99","question":"q","choice":"stop"}}}}`)
	p.SetClarificationHandler(func(string, string, string, string, string) bool { t.Fatal("unknown revision"); return true })
	reply, err := p.DispatchGatewayEvent(t.Context(), "card", data)
	if err != nil || reply == nil || reply.Toast == nil || reply.Toast.Content == "" {
		t.Fatal(reply, err)
	}
}

func TestLocalReceiverFinishesBeforeReturn(t *testing.T) {
	p := &Platform{gatewayManaged: true}
	p.SetLocalEvents()
	done := make(chan struct{})
	p.queueInbound("session", func() { close(done) })
	select {
	case <-done:
	default:
		t.Fatal("worker returned before dispatch")
	}
}
