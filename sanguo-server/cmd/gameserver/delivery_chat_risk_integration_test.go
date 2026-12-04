package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"sanguo-server/internal/liveops"
)

func TestRealChatRiskHeldAppealAndReview(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_CHAT_RISK_", "http://127.0.0.1:18116", "sanguo_delivery_leaderboard_test")
	key := os.Getenv("SANGUO_TEST_CHAT_RISK_KEY")
	if len(key) < 32 {
		t.Fatal("the isolated review listener needs its configured signing key")
	}
	sender, _, senderCard := createDeliveryRole(t, base, 1001, "riska")
	peer, _, peerCard := createDeliveryRole(t, base, 1001, "riskb")
	seedDeliveryDailyRole(t, db, senderCard.Role, 20, 0, nil)
	upstream, err := url.Parse(base.base)
	if err != nil {
		t.Fatal(err)
	}
	edge := httptest.NewTLSServer(httputil.NewSingleHostReverseProxy(upstream))
	t.Cleanup(edge.Close)
	transport := edge.Client().Transport.(*http.Transport)
	dialer := websocket.Dialer{TLSClientConfig: transport.TLSClientConfig.Clone(), HandshakeTimeout: 5 * time.Second}
	endpoint := "wss://" + edge.Listener.Addr().String() + "/api/game/v1/liveops.stream"
	senderStream := connectDeliveryNotice(t, &dialer, endpoint, sender.token)
	peerStream := connectDeliveryNotice(t, &dialer, endpoint, peer.token)
	senderStream.ping(t)
	peerStream.ping(t)

	benign := sendDeliveryRiskWhisper(t, sender, peerCard.RoleID, "risk-ordinary", "微雨过后看群山")
	waitDeliveryOrdinaryMessage(t, peerStream, benign.ID)
	time.Sleep(1050 * time.Millisecond)
	held := sendDeliveryRiskWhisper(t, sender, peerCard.RoleID, "risk-synthetic-promotion", "招募联测标记 ｈｔｔｐｓ：／／ｅｘａｍｐｌｅ．ｉｎｖａｌｉｄ")
	waitDeliveryOrdinaryMessage(t, senderStream, held.ID)
	assertDeliveryRiskQuiet(t, peerStream, held.ID)
	historyHas := func(viewer deliveryRequestClient, other, id int64) bool {
		t.Helper()
		var history liveops.ChatResult
		viewer.post("liveops.chat", liveops.ChatCommand{Action: "history", Channel: "whisper", PeerID: other}).
			decode(t, http.StatusOK, 0, &history)
		return slices.ContainsFunc(history.Messages, func(message liveops.ChatMessage) bool { return message.ID == id })
	}
	if !historyHas(sender, peerCard.RoleID, held.ID) || historyHas(peer, senderCard.RoleID, held.ID) {
		t.Fatal("a held message did not stay visible only to its sender")
	}
	sender.post("liveops.chat", liveops.ChatCommand{Action: "appeal", RequestID: "risk-appeal", MessageID: held.ID}).
		decode(t, http.StatusOK, 0, nil)
	command := liveops.ChatReview{MessageID: held.ID, Reviewer: "delivery-review", Role: "moderator",
		Decision: "allow", ValidThrough: time.Now().Add(2 * time.Minute).Unix()}
	sendDeliveryChatReview(t, base, command, key, false).decode(t, http.StatusUnauthorized, 40101, nil)
	peer.post("liveops.chat", liveops.ChatCommand{Action: "block", RequestID: "risk-block", PeerID: senderCard.RoleID}).
		decode(t, http.StatusOK, 0, nil)
	sendDeliveryChatReview(t, base, command, key, true).decode(t, http.StatusForbidden, 46003, nil)
	peer.post("liveops.chat", liveops.ChatCommand{Action: "unblock", RequestID: "risk-unblock", PeerID: senderCard.RoleID}).
		decode(t, http.StatusOK, 0, nil)
	sendDeliveryChatReview(t, base, command, key, true).decode(t, http.StatusOK, 0, nil)
	waitDeliveryOrdinaryMessage(t, peerStream, held.ID)
	sendDeliveryChatReview(t, base, command, key, true).decode(t, http.StatusOK, 0, nil)
	assertDeliveryRiskQuiet(t, peerStream, held.ID)
	if !historyHas(peer, senderCard.RoleID, held.ID) {
		t.Fatal("approved message did not become visible in recipient history")
	}
	var reason, decision string
	var appealed bool
	if err := db.QueryRow(`SELECT reason,decision,appealed_at IS NOT NULL FROM game_chat_reviews WHERE message_id=?`,
		held.ID).Scan(&reason, &decision, &appealed); err != nil || reason != "external_invitation" || decision != "allow" || !appealed {
		t.Fatalf("risk audit reason=%q decision=%q appealed=%t: %v", reason, decision, appealed, err)
	}
	t.Log("TLS stream and history: ordinary words visible, NFKC test message held to sender, appeal stored, unsigned and blocked review refused, then signed approval delivered once")
}

func TestRealChatRiskRepeatedStrangersAndExpiry(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_CHAT_RISK_", "http://127.0.0.1:18116", "sanguo_delivery_leaderboard_test")
	sender, _, caller := createDeliveryRole(t, base, 1001, "riskc")
	seedDeliveryDailyRole(t, db, caller.Role, 20, 0, nil)
	targets := make([]int64, 5)
	for i := range targets {
		_, _, peer := createDeliveryRole(t, base, 1001, "riskd")
		targets[i] = peer.RoleID
	}
	riskReason := func(id int64) string {
		t.Helper()
		var reason string
		if err := db.QueryRow(`SELECT COALESCE(MAX(reason),'') FROM game_chat_reviews WHERE message_id=?`, id).Scan(&reason); err != nil {
			t.Fatal(err)
		}
		return reason
	}
	for index, target := range targets {
		if index > 0 {
			time.Sleep(1050 * time.Millisecond)
		}
		message := sendDeliveryRiskWhisper(t, sender, target, fmt.Sprintf("risk-repeat-%d", index), "联测重复内容编号")
		want := ""
		if index == 4 {
			want = "repeat_contact"
		}
		if got := riskReason(message.ID); got != want {
			t.Fatalf("distinct stranger %d held reason=%q, want %q", index+1, got, want)
		}
	}
	var until int64
	if err := db.QueryRow(`SELECT until_second FROM game_chat_mutes WHERE origin_server_id=? AND role_id=?`,
		caller.OriginServerID, caller.RoleID).Scan(&until); err != nil || until-time.Now().Unix() < 1795 || until-time.Now().Unix() > 1800 {
		t.Fatalf("expected an approximately 30 minute restriction: until=%d %v", until, err)
	}
	time.Sleep(1050 * time.Millisecond)
	muted := sendDeliveryRiskWhisper(t, sender, targets[0], "risk-muted-content", "普通测试消息")
	if riskReason(muted.ID) != "temporary_restriction" {
		t.Fatal("an additional message escaped the temporary restriction")
	}
	change, err := db.Exec(`UPDATE game_chat_mutes SET until_second=? WHERE origin_server_id=? AND role_id=?`,
		time.Now().Add(-time.Second).Unix(), caller.OriginServerID, caller.RoleID)
	checkFixtureRows(t, change, err, 1)
	time.Sleep(1050 * time.Millisecond)
	restored := sendDeliveryRiskWhisper(t, sender, targets[0], "risk-expired-content", "结束测试")
	if riskReason(restored.ID) != "" {
		t.Fatal("new messages were still held after the fixture passed the persisted expiry")
	}
	time.Sleep(1050 * time.Millisecond)
	repeated := sendDeliveryRiskWhisper(t, sender, targets[4], "risk-renewed-content", "联测重复内容编号")
	var renewedUntil int64
	if err := db.QueryRow(`SELECT until_second FROM game_chat_mutes WHERE origin_server_id=? AND role_id=?`,
		caller.OriginServerID, caller.RoleID).Scan(&renewedUntil); err != nil || renewedUntil <= until || riskReason(repeated.ID) != "repeat_contact" {
		t.Fatalf("a second violation did not extend the existing restriction: until=%d error=%v", renewedUntil, err)
	}
	t.Log("first four distinct strangers remained visible, fifth created a 30 minute restriction, new content resumed after the persisted expiry fixture, and a second violation extended the existing row")
}

func sendDeliveryRiskWhisper(t *testing.T, sender deliveryRequestClient, peer int64, key, text string) liveops.ChatMessage {
	t.Helper()
	var result liveops.ChatResult
	sender.post("liveops.chat", liveops.ChatCommand{Action: "send", RequestID: key, PeerID: peer, Channel: "whisper", Text: text}).
		decode(t, http.StatusOK, 0, &result)
	if result.Message == nil {
		t.Fatal("expected a chat receipt")
	}
	return *result.Message
}

func assertDeliveryRiskQuiet(t *testing.T, stream deliveryNoticeSocket, id int64) {
	t.Helper()
	deadline := time.After(400 * time.Millisecond)
	for {
		select {
		case message := <-stream.frames:
			if message.ID == id {
				t.Fatal("the message was delivered unexpectedly")
			}
		case err := <-stream.done:
			t.Fatalf("recipient stream closed: %v", err)
		case <-deadline:
			return
		}
	}
}

func sendDeliveryChatReview(t *testing.T, client deliveryRequestClient, command liveops.ChatReview, key string, signed bool) (response deliveryResponse) {
	t.Helper()
	const path = "/api/game/v1/liveops.chat.review"
	response.path = path
	raw, err := json.Marshal(command)
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPost, client.base+path, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	if signed {
		mac := hmac.New(sha256.New, []byte(key))
		if _, err := mac.Write(append([]byte("sanguo:chat-review\n"), raw...)); err != nil {
			t.Fatal(err)
		}
		request.Header.Set("X-Review-Signature", base64.RawURLEncoding.EncodeToString(mac.Sum(nil)))
	}
	result, err := client.client.Do(request)
	if err != nil {
		response.err = err
		return response
	}
	defer result.Body.Close()
	response.status = result.StatusCode
	response.err = json.NewDecoder(result.Body).Decode(&response.deliveryEnvelope)
	return response
}
