package feishu

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// RestoreMessageReply rebuilds a reply target from a trusted inbound event.
func (p *Platform) RestoreMessageReply(sessionKey, messageID string) (any, error) {
	parts := strings.Split(sessionKey, ":")
	if messageID == "" || (len(parts) != 3 && len(parts) != 4) || parts[0] != p.platformName || parts[1] == "" || parts[2] == "" ||
		(len(parts) == 4 && (parts[2] != "root" || parts[3] == "")) {
		return nil, fmt.Errorf("invalid message reply target")
	}
	if p.tenantOnly != "" && len(parts) == 4 && !p.internalGroup(parts[1]) {
		return nil, fmt.Errorf("group not verified as internal")
	}
	target, err := p.ReconstructReplyCtx(sessionKey)
	if err != nil {
		return nil, err
	}
	rc := target.(replyContext)
	rc.messageID = messageID
	return rc, nil
}

// StartTaskCard uses inline cards so the message ID alone suffices after restart.
func (p *Platform) StartTaskCard(ctx context.Context, target any) (string, error) {
	h, err := p.SendPreviewStart(ctx, target, "**正在处理问题…**")
	if err != nil {
		return "", err
	}
	return h.(*feishuPreviewHandle).messageID, nil
}

// UpdateTaskCard treats model text strictly as Markdown, never as a card definition.
func (p *Platform) UpdateTaskCard(ctx context.Context, id, text string) error {
	if id == "" {
		return fmt.Errorf("missing card message ID")
	}
	return p.patchCardMessage(ctx, id, buildCardJSON(sanitizeMarkdownURLs(text)))
}

func (p *Platform) acceptPrivatePair(kind, chat, user, sender string) bool {
	return kind == "p2p" && sender == "user" && strings.HasPrefix(chat, "oc_") && strings.HasPrefix(user, "ou_") && chat == p.allowChat && user == p.allowFrom
}

// Keep downloads FIFO per conversation without blocking unrelated chats.
func (p *Platform) queueInbound(key string, fn func()) {
	if !p.privatePair && !p.gatewayManaged {
		go fn()
		return
	}
	done := make(chan struct{})
	p.privateDispatchMu.Lock()
	if p.dispatchTails == nil {
		p.dispatchTails = make(map[string]chan struct{})
	}
	prev := p.dispatchTails[key]
	p.dispatchTails[key] = done
	p.privateDispatchMu.Unlock()
	go func() {
		defer func() {
			p.privateDispatchMu.Lock()
			if p.dispatchTails[key] == done {
				delete(p.dispatchTails, key)
			}
			close(done)
			p.privateDispatchMu.Unlock()
		}()
		if prev != nil {
			<-prev
		}
		fn()
	}()
	// The relay drains its current HTTP requests before switching workers.
	if p.localEvents {
		<-done
	}
}

// The header identifies the receiving tenant. The sender can be external.
func (p *Platform) acceptTenantSender(header, tenant, sender, kind, chat, user string) bool {
	return p.tenantOnly != "" && header == p.tenantOnly && tenant == p.tenantOnly && sender == "user" &&
		(kind == "p2p" || kind == "group") && strings.HasPrefix(chat, "oc_") && strings.HasPrefix(user, "ou_")
}

// Recheck before sending a reply because a group can become external.
func (p *Platform) internalGroup(chat string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	get := p.fetchSoloChatInfo
	if p.soloChatFetch != nil {
		get = p.soloChatFetch
	}
	resp, err := get(ctx, chat)
	return err == nil && resp != nil && resp.Success() && resp.Data != nil && resp.Data.External != nil &&
		!*resp.Data.External && stringValue(resp.Data.TenantKey) == p.tenantOnly
}
