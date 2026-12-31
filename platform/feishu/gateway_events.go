package feishu

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/chenhg5/cc-connect/core"
	"github.com/larksuite/oapi-sdk-go/v3/event/dispatcher/callback"
	app "github.com/larksuite/oapi-sdk-go/v3/service/application/v6"
	im "github.com/larksuite/oapi-sdk-go/v3/service/im/v1"
)

// Configure before Start. A local worker never opens an additional WebSocket.
func (p *Platform) SetGatewayRelay(fn func(context.Context, string, any) (*callback.CardActionTriggerResponse, error)) {
	p.relay = fn
}
func (p *Platform) SetLocalEvents()                          { p.localEvents = true }
func (p *Platform) SetMenuResponses(items map[string]string) { p.menuResponses = items }

func (p *Platform) gatewayMenu(ev *app.P2BotMenuV6) (string, string) {
	if ev == nil || ev.EventV2Base == nil || ev.EventV2Base.Header == nil || ev.EventV2Base.Header.AppID != p.appID || ev.Event == nil || ev.Event.Operator == nil || ev.Event.Operator.OperatorId == nil || p.groupOnly {
		return "", ""
	}
	user := stringValue(ev.Event.Operator.OperatorId.OpenId)
	if !strings.HasPrefix(user, "ou_") || !core.AllowList(p.allowFrom, user) {
		return "", ""
	}
	if p.tenantOnly != "" {
		if ev.EventV2Base.Header.TenantKey != p.tenantOnly || p.allowChat != "*" {
			return "", ""
		}
	} else if !p.privatePair || user != p.allowFrom {
		return "", ""
	}
	return user, p.menuResponses[stringValue(ev.Event.EventKey)]
}

func (p *Platform) DispatchGatewayEvent(ctx context.Context, kind string, data []byte) (*callback.CardActionTriggerResponse, error) {
	if !p.localEvents || !p.gatewayManaged {
		return nil, errors.New("local gateway events disabled")
	}
	switch kind {
	case "message":
		var e im.P2MessageReceiveV1
		if err := json.Unmarshal(data, &e); err != nil {
			return nil, err
		}
		if e.EventV2Base == nil || e.EventV2Base.Header == nil || e.EventV2Base.Header.AppID != p.appID {
			return nil, errors.New("invalid app")
		}
		return nil, p.onMessage(ctx, &e)
	case "recall":
		var e im.P2MessageRecalledV1
		if err := json.Unmarshal(data, &e); err != nil {
			return nil, err
		}
		return nil, p.onMessageRecalled(ctx, &e)
	case "card":
		var e callback.CardActionTriggerEvent
		if err := json.Unmarshal(data, &e); err != nil {
			return nil, err
		}
		return p.onCardAction(&e)
	case "menu":
		var e app.P2BotMenuV6
		if err := json.Unmarshal(data, &e); err != nil {
			return nil, err
		}
		return nil, p.onBotMenu(&e)
	}
	return nil, errors.New("unsupported gateway event")
}

type groupQuoteTextOnly struct{}

// GatewayMention returns the original thread ID only for a verified group mention.
// A top-level group message has its own session key but no thread ID.
func GatewayMention(msg *core.Message) (string, bool) {
	rc, ok := msg.ReplyCtx.(replyContext)
	return rc.threadID, ok && rc.groupMention && rc.sessionKey == msg.SessionKey && rc.messageID == msg.MessageID
}

func (p *Platform) GatewayParent(ctx context.Context, id string) (*im.Message, error) {
	r, e := p.client.Im.V1.Message.Get(ctx, im.NewGetMessageReqBuilder().MessageId(id).Build())
	if e != nil || r == nil || !r.Success() || r.Data == nil {
		return nil, errors.New("cannot read parent")
	}
	for _, m := range r.Data.Items {
		if m != nil && stringValue(m.MessageId) == id {
			return m, nil
		}
	}
	return nil, errors.New("parent missing")
}

func (p *Platform) GatewayHistory(ctx context.Context, req *im.ListMessageReq) (*im.ListMessageRespData, error) {
	r, e := p.client.Im.V1.Message.List(ctx, req)
	if e != nil || r == nil || !r.Success() || r.Data == nil {
		return nil, errors.New("cannot read attachment history")
	}
	return r.Data, nil
}

// Bound each transfer by the remaining aggregate budget without mutating the shared client.
func (p *Platform) GatewayResource(ctx context.Context, id, key, kind string, remaining int) ([]byte, error) {
	if remaining <= 0 || p.isMessageRecalled(id) || !canStageAttachment(kind) || kind == "media" || !strings.HasPrefix(id, "om_") || key == "" || strings.ContainsAny(key+id, "/?#%\\") {
		return nil, errors.New("invalid or recalled attachment")
	}
	reader := &Platform{platformName: p.platformName, domain: p.domain, resourceDownloadHTTP: p.resourceDownloadHTTP, resourceChunkSize: p.resourceChunkSize, resourceMaxBytes: int64(remaining), fetchResourceToken: p.fetchResourceTokenOrDefault}
	data, err := reader.downloadResourceChunked(ctx, id, key, kind)
	if p.isMessageRecalled(id) {
		return nil, errors.New("attachment recalled")
	}
	return data, err
}
