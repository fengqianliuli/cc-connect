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
