package feishu

import (
	"context"
	"fmt"
	im "github.com/larksuite/oapi-sdk-go/v3/service/im/v1"
	"testing"
	"time"
)

func TestGatewayGroupMentionScope(t *testing.T) {
	h := newAttachmentWaitHarness(t, attachmentWaitOff, 0)
	p := h.p
	p.tenantOnly = "tenant"
	p.gatewayManaged = true
	p.appID = "app"
	p.allowChat = "*"
	p.allowFrom = "*"
	p.SetLocalEvents()
	p.soloChatFetch = func(context.Context, string) (*im.GetChatResp, error) {
		ext := false
		return &im.GetChatResp{Data: &im.GetChatRespData{External: &ext, TenantKey: &p.tenantOnly}}, nil
	}
	for i, thread := range []string{"", "omt_test"} {
		event := fmt.Sprintf("{\"header\":{\"app_id\":\"app\",\"tenant_key\":\"tenant\"},\"event\":{\"sender\":{\"sender_id\":{\"open_id\":\"ou_a\"},\"sender_type\":\"user\",\"tenant_key\":\"tenant\"},\"message\":{\"message_id\":\"om_ask%d\",\"chat_id\":\"oc_chat\",\"chat_type\":\"group\",\"message_type\":\"text\",\"create_time\":\"%d\",\"thread_id\":\"%s\",\"root_id\":\"om_root\",\"parent_id\":\"om_root\",\"content\":\"{\\\"text\\\":\\\"@_user_1 分析这个log\\\"}\",\"mentions\":[{\"key\":\"@_user_1\",\"id\":{\"open_id\":\"ou_bot\"}}]}}}", i, time.Now().UnixMilli(), thread)
		if _, e := p.DispatchGatewayEvent(t.Context(), "message", []byte(event)); e != nil {
			t.Fatal(e)
		}
		m := h.expect()
		if got, ok := GatewayMention(m); !ok || got != thread || m.UserMessageTimeMs <= 0 || m.Content != "分析这个log" {
			t.Fatalf("scope %q %v text=%q", got, ok, m.Content)
		}
	}
}
