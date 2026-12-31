package core

import (
	"sync/atomic"
	"testing"
)

func TestBridgeReceiptDuplicateSurvivesRestart(t *testing.T) {
	dir := t.TempDir()
	var calls atomic.Int32
	for i := 0; i < 2; i++ {
		bs, url := startTestBridge(t, "")
		if err := bs.EnableReceipts(dir, "release"); err != nil {
			t.Fatal(err)
		}
		bp := bs.NewPlatform("test")
		bs.RegisterEngine("test", NewEngine("test", &stubAgent{}, []Platform{bp}, "", LangEnglish), bp)
		bp.handler = func(_ Platform, m *Message) { calls.Add(1); runMessageAccepted(m); m.onTurnEnd() }
		conn := dialWS(t, url, nil)
		register(t, conn, "test", nil)
		msg := map[string]string{"type": "message", "request_id": "../id", "session_key": "test:chat:user", "user_id": "user", "content": "hello"}
		mustWriteJSON(t, conn, msg)
		want := []string{"message_ack", "turn_started", "turn_ended"}
		if i == 1 {
			want = []string{"turn_status"}
		}
		for _, kind := range want {
			var ev map[string]string
			mustReadJSON(t, conn, &ev)
			if ev["type"] != kind || ev["request_id"] != "../id" || i == 1 && ev["state"] != "ended" {
				t.Fatalf("unexpected receipt: %v", ev)
			}
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("dispatched %d times", calls.Load())
	}
}
