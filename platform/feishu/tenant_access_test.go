package feishu

import (
	"context"
	"testing"

	larkim "github.com/larksuite/oapi-sdk-go/v3/service/im/v1"
)

func TestTenantOnly(t *testing.T) {
	p := &Platform{tenantOnly: "internal"}
	for _, kind := range []string{"p2p", "group"} {
		if !p.acceptTenantSender("internal", "internal", "user", kind, "oc_dm", "ou_member") {
			t.Fatal(kind)
		}
		for _, pair := range [][2]string{{"internal", "outside"}, {"outside", "internal"}, {"internal", ""}, {"", "internal"}} {
			if p.acceptTenantSender(pair[0], pair[1], "user", kind, "oc_dm", "ou_member") {
				t.Fatal(pair)
			}
		}
	}
	if p.acceptTenantSender("internal", "internal", "bot", "group", "oc_dm", "ou_member") {
		t.Fatal("accepted bot")
	}
	internal, external := false, true
	for i, c := range []struct {
		tenant   string
		external *bool
		ok       bool
	}{{"internal", &internal, true}, {"internal", &external, false}, {"outside", &internal, false}, {"internal", nil, false}, {"", &internal, false}} {
		p.soloChatFetch = func(context.Context, string) (*larkim.GetChatResp, error) {
			return &larkim.GetChatResp{Data: &larkim.GetChatRespData{External: c.external, TenantKey: &c.tenant}}, nil
		}
		if p.internalGroup("oc_group") != c.ok {
			t.Fatal(i)
		}
	}
}
