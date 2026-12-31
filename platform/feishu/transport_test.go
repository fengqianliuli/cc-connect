package feishu

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRestoreMessageReply(t *testing.T) {
	p := &Platform{platformName: "feishu"}
	target, err := p.RestoreMessageReply("feishu:chat:root:topic", "original")
	if err != nil {
		t.Fatal(err)
	}
	rc := target.(replyContext)
	if rc.chatID != "chat" || rc.messageID != "original" || rc.sessionKey != "feishu:chat:root:topic" {
		t.Fatal(rc)
	}
	if _, err = p.RestoreMessageReply("other:chat:user", "id"); err == nil {
		t.Fatal("foreign platform accepted")
	}
}

func TestTaskCardUpdatesOriginalReply(t *testing.T) {
	p, stub := newCardkitStubPlatform(t)
	rc, err := p.RestoreMessageReply("feishu:oc_test:ou_test", "om_request")
	if err != nil {
		t.Fatal(err)
	}
	id, err := p.StartTaskCard(t.Context(), rc)
	if err != nil || id != "om_progress" {
		t.Fatal(id, err)
	}
	for _, body := range []string{"Checking", `{"schema":"2.0","body":{"elements":[{"tag":"button"}]}}`} {
		if err := p.UpdateTaskCard(t.Context(), id, body); err != nil {
			t.Fatal(err)
		}
	}
	count := 0
	for _, c := range stub.take() {
		if !strings.HasPrefix(c.path, "/open-apis/im/") {
			continue
		}
		if count == 0 {
			if c.method != "POST" || !strings.HasSuffix(c.path, "/om_request/reply") || c.body["msg_type"] != "interactive" {
				t.Fatal(c)
			}
		} else if c.method != "PATCH" || !strings.HasSuffix(c.path, "/om_progress") {
			t.Fatal(c)
		}
		var card struct {
			Body struct{ Elements []struct{ Tag string } }
		}
		if err := json.Unmarshal([]byte(c.body["content"].(string)), &card); err != nil || len(card.Body.Elements) == 0 || card.Body.Elements[0].Tag != "markdown" {
			t.Fatalf("bad card: %+v", c)
		}
		count++
	}
	if count != 3 {
		t.Fatal(count)
	}
}

func TestPrivatePair(t *testing.T) {
	p := &Platform{allowFrom: "ou_me", allowChat: "oc_dm"}
	if !p.acceptPrivatePair("p2p", "oc_dm", "ou_me", "user") {
		t.Fatal("valid pair denied")
	}
	for _, c := range [][4]string{{"p2p", "oc_other", "ou_me", "user"}, {"p2p", "oc_dm", "ou_other", "user"}, {"group", "oc_dm", "ou_me", "user"}, {"p2p", "oc_dm", "ou_me", "app"}, {"", "", "", ""}} {
		if p.acceptPrivatePair(c[0], c[1], c[2], c[3]) {
			t.Fatal(c)
		}
	}
}

func TestPrivateQuoteOwner(t *testing.T) {
	p := &Platform{privatePair: true, allowFrom: "ou_me", allowChat: "oc_dm"}
	files := []quotedFileMeta{{senderID: "ou_me"}, {senderID: "ou_other"}, {senderID: ""}}
	if n := len(p.filterQuotedFilesForUser(files, nil, "ou_me")); n != 1 {
		t.Fatal(n)
	}
	if n := len(p.filterQuotedFilesForUser(files, nil, "ou_other")); n != 0 {
		t.Fatal(n)
	}
	p.privatePair = false
	if n := len(p.filterQuotedFilesForUser(files, nil, "ou_me")); n != 0 {
		t.Fatal(n)
	}
}

func TestPrivateDownloadOrder(t *testing.T) {
	p := &Platform{privatePair: true}
	unblock := make(chan struct{})
	out := make(chan int, 2)
	p.queueInbound("dm", func() { <-unblock; out <- 1 })
	p.queueInbound("dm", func() { out <- 2 })
	close(unblock)
	if <-out != 1 || <-out != 2 {
		t.Fatal("overtaken download")
	}
}
