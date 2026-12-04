package main

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"sanguo-server/internal/account"
	"sanguo-server/internal/liveops"
)

func deliveryStream(t *testing.T, upstream *url.URL, sender deliveryRequestClient, senderRole account.RoleCard, unique string) {
	t.Helper()
	edge := httptest.NewTLSServer(httputil.NewSingleHostReverseProxy(upstream))
	t.Cleanup(edge.Close)
	transport := edge.Client().Transport.(*http.Transport)
	dialer := websocket.Dialer{TLSClientConfig: transport.TLSClientConfig.Clone(), HandshakeTimeout: 5 * time.Second}
	endpoint := fmt.Sprintf("wss://%s/api/game/v1/liveops.stream", edge.Listener.Addr())
	_, rejected, err := dialer.Dial(endpoint, nil)
	if err == nil || rejected == nil || rejected.StatusCode != http.StatusUnauthorized {
		t.Fatal("unauthenticated WSS upgrade was not rejected")
	}
	if err := rejected.Body.Close(); err != nil {
		t.Fatal(err)
	}
	recipient := sender
	recipient.token = ""
	var auth account.PasswordAuthResult
	recipient.post("account.register", deliveryCredentials{Account: "friend_" + unique, Password: "Delivery1_" + unique}).
		decode(t, http.StatusOK, 0, &auth)
	var selected account.SelectedRole
	recipient.post("account.role.create", deliveryCharacter{
		Credential: auth.Credential, OriginID: senderRole.OriginServerID, Nickname: "友" + unique[len(unique)-8:], RequestID: "create",
	}).decode(t, http.StatusOK, 0, nil)
	recipient.post("account.role.select", deliveryCharacter{Credential: auth.Credential, OriginID: senderRole.OriginServerID}).
		decode(t, http.StatusOK, 0, &selected)
	recipient.token = selected.Token
	sender.post("liveops.chat", liveops.ChatCommand{Action: "invite", RequestID: "invite", PeerID: selected.Role.RoleID}).
		decode(t, http.StatusOK, 0, nil)
	recipient.post("liveops.chat", liveops.ChatCommand{Action: "accept", RequestID: "accept", PeerID: senderRole.RoleID}).
		decode(t, http.StatusOK, 0, nil)
	headers := http.Header{"Authorization": {"Bearer " + recipient.token}}
	handshakeStarted := time.Now()
	connected, res, err := dialer.Dial(endpoint, headers)
	if err != nil || res.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("authenticated WSS upgrade failed: %v", err)
	}
	if sender.observe != nil {
		sender.observe("WSS TLS handshake", time.Since(handshakeStarted))
	}
	defer func() {
		if err := connected.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			t.Error(err)
		}
	}()
	const timeout = 10 * time.Second
	if err := connected.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		t.Fatal(err)
	}
	pong := make(chan struct{}, 1)
	connected.SetPongHandler(func(payload string) error {
		if payload == "delivery-ready" {
			pong <- struct{}{}
		}
		return nil
	})
	type streamRead struct {
		message liveops.ChatMessage
		err     error
	}
	incoming := make(chan streamRead, 1)
	go func() {
		var message liveops.ChatMessage
		err := connected.ReadJSON(&message)
		incoming <- streamRead{message: message, err: err}
	}()
	if err := connected.WriteControl(websocket.PingMessage, []byte("delivery-ready"), time.Now().Add(timeout)); err != nil {
		t.Fatal(err)
	}
	select {
	case <-pong:
	case <-time.After(timeout):
		t.Fatal("WSS connection did not return the test ping")
	}
	var sent liveops.ChatResult
	sendStarted := time.Now()
	sender.post("liveops.chat", liveops.ChatCommand{
		Action: "send", RequestID: "whisper", Channel: "whisper", PeerID: selected.Role.RoleID, Text: "首关联调",
	}).decode(t, http.StatusOK, 0, &sent)
	frame := <-incoming
	if sender.observe != nil {
		sender.observe("HTTP to WSS whisper delivery", time.Since(sendStarted))
	}
	if frame.err != nil || sent.Message == nil || frame.message.ID != sent.Message.ID || frame.message.Text != sent.Message.Text ||
		frame.message.SenderID != senderRole.RoleID || frame.message.PeerID != selected.Role.RoleID {
		t.Fatalf("the HTTP chat command did not reach the recipient WSS: %v", frame.err)
	}
	if err := connected.Close(); err != nil {
		t.Fatal(err)
	}
	reconnectStarted := time.Now()
	reconnected, res, err := dialer.Dial(endpoint, headers)
	if err != nil || res.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("authenticated WSS reconnect failed: %v", err)
	}
	if sender.observe != nil {
		sender.observe("WSS TLS reconnect", time.Since(reconnectStarted))
	}
	if err := reconnected.Close(); err != nil {
		t.Fatal(err)
	}
	var history liveops.ChatResult
	recipient.post("liveops.chat", liveops.ChatCommand{Action: "history", Channel: "whisper", PeerID: senderRole.RoleID}).
		decode(t, http.StatusOK, 0, &history)
	if len(history.Messages) != 1 || history.Messages[0].ID != frame.message.ID {
		t.Fatal("chat history did not restore the delivered WSS message")
	}
	t.Logf("loopback TLS reverse proxy: WSS rejected anonymous, connected and reconnected with a session; HTTP whisper %d delivered via Redis and restored from history", frame.message.ID)
}
