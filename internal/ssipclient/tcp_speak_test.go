package ssipclient

import (
	"context"
	"net"
	"testing"
	"time"
)

func TestTCPSpeakerCompletes(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &speakServer{t: t, ln: ln, handle: func(ss *speakSession) {
		if !ss.handshakeAndData() {
			return
		}
		ss.reply("225-42", "225 OK MESSAGE QUEUED")
		ss.writeEvent(701, 42, 9, "", "BEGIN")
		ss.writeEvent(702, 42, 9, "", "END")
		ss.drainUntilQuit(nil)
	}}
	srv.wg.Add(1)
	go srv.serve()
	t.Cleanup(srv.close)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	r, err := NewTCPSpeaker(ln.Addr().String()).Speak(ctx, Request{Text: ".hello\nworld"})
	if err != nil {
		t.Fatal(err)
	}
	if r.MessageID != 42 || len(r.Events) != 2 || r.Events[1].Code != 702 {
		t.Fatalf("unexpected result %#v", r)
	}
	_, bad, _, payloads := srv.snapshot()
	if len(bad) != 0 || len(payloads) != 1 || payloads[0] != ".hello\nworld" {
		t.Fatalf("invalid wire data %v %v", bad, payloads)
	}
}

func TestTCPSpeakerRejectsNonLoopback(t *testing.T) {
	for _, address := range []string{"0.0.0.0:6560", "192.0.2.1:6560", "example.org:6560", "127.0.0.1"} {
		if _, err := NewTCPSpeaker(address).Speak(context.Background(), Request{Text: "test"}); err == nil {
			t.Errorf("%q accepted", address)
		}
	}
}
