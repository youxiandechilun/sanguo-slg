package liveops

import (
	"context"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/gamehttp"
	"sanguo-server/internal/pkg/response"
)

const maxChatSockets = 256

type chatSocket struct {
	conn             *websocket.Conn
	regular, notices chan ChatMessage
	closed           chan struct{}
	recent           [64]int64
	next             int
	hideNotices      bool
}

type chatHub struct {
	mu      sync.Mutex
	peers   map[model.Role]*chatSocket
	queue   int
	stopped bool
}

func newChatHub(queue int) *chatHub {
	return &chatHub{queue: queue, peers: make(map[model.Role]*chatSocket)}
}

func (h *chatHub) join(role model.Role, conn *websocket.Conn, hideNotices bool) *chatSocket {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.stopped {
		return nil
	}
	old := h.peers[role]
	if old == nil && len(h.peers) >= maxChatSockets {
		return nil
	}
	if old != nil {
		h.drop(old)
	}
	p := &chatSocket{conn: conn, regular: make(chan ChatMessage, 24), notices: make(chan ChatMessage, h.queue), closed: make(chan struct{}), hideNotices: hideNotices}
	h.peers[role] = p
	return p
}

func (h *chatHub) drop(peer *chatSocket) {
	close(peer.closed)
	if err := peer.conn.Close(); err != nil {
		return
	}
}

func (h *chatHub) leave(role model.Role, peer *chatSocket) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.peers[role] == peer {
		delete(h.peers, role)
		h.drop(peer)
	}
}

func (h *chatHub) close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.stopped = true
	for key, peer := range h.peers {
		delete(h.peers, key)
		h.drop(peer)
	}
}

func (h *chatHub) send(item chatDelivery) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for role, peer := range h.peers {
		if role.ServerID != item.Server || len(item.Audience) > 0 && !slices.Contains(item.Audience, role.RoleID) || slices.Contains(peer.recent[:], item.ID) {
			continue
		}
		if item.Message.Notice != nil && peer.hideNotices {
			continue
		}
		peer.recent[peer.next] = item.ID
		peer.next = (peer.next + 1) % len(peer.recent)
		queue := peer.regular
		if item.Message.Notice != nil {
			queue = peer.notices
		}
		select {
		case queue <- item.Message:
		default:
			select {
			case <-queue:
			default:
			}
			select {
			case queue <- item.Message:
			default:
			}
		}
	}
}

var chatUpgrade = websocket.Upgrader{ReadBufferSize: 1024, WriteBufferSize: 2048, HandshakeTimeout: 4 * time.Second}

func (h *ChatHandler) stream(w http.ResponseWriter, r *http.Request) {
	role, ok := gamehttp.Role(r.Context())
	token, valid := gamehttp.Bearer(r.Header.Get("Authorization"))
	if !ok || !valid {
		response.Fail(w, http.StatusUnauthorized, 40101, "请选择已登录的角色")
		return
	}
	conn, err := chatUpgrade.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	peer := h.dispatcher.hub.join(role, conn, r.URL.Query().Get("notices") == "0")
	if peer == nil {
		closeChat(conn)
		return
	}
	defer h.dispatcher.hub.leave(role, peer)
	conn.SetReadLimit(256)
	if err = conn.SetReadDeadline(time.Now().Add(60 * time.Second)); err != nil {
		return
	}
	conn.SetPongHandler(func(string) error { return conn.SetReadDeadline(time.Now().Add(60 * time.Second)) })
	writerDone := make(chan struct{})
	go func() { defer close(writerDone); h.writeChat(peer, role, token); h.dispatcher.hub.leave(role, peer) }()
	for {
		if _, _, err = conn.ReadMessage(); err != nil {
			break
		}
	}
	h.dispatcher.hub.leave(role, peer)
	<-writerDone
}

func (h *ChatHandler) writeChat(peer *chatSocket, role model.Role, token string) {
	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()
	noticeQueue := peer.notices
	var release <-chan time.Time
	var pace *time.Timer
	defer func() {
		if pace != nil {
			pace.Stop()
		}
	}()
	for {
		select {
		case <-peer.closed:
			return
		case item := <-peer.regular:
			if err := sendChat(peer.conn, item); err != nil {
				return
			}
		case item := <-noticeQueue:
			if err := sendChat(peer.conn, item); err != nil {
				return
			}
			wait := time.Duration(item.Notice.DisplaySeconds) * time.Second
			if pace == nil {
				pace = time.NewTimer(wait)
			} else {
				pace.Reset(wait)
			}
			noticeQueue, release = nil, pace.C
		case <-release:
			noticeQueue, release = peer.notices, nil
		case <-ticker.C:
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			current, err := h.service.identity.Authenticate(ctx, token)
			cancel()
			if err != nil || current != role {
				return
			}
			if err = peer.conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(2*time.Second)); err != nil {
				return
			}
		}
	}
}

func sendChat(conn *websocket.Conn, message ChatMessage) error {
	if err := conn.SetWriteDeadline(time.Now().Add(3 * time.Second)); err != nil {
		return err
	}
	return conn.WriteJSON(message)
}

func closeChat(conn *websocket.Conn) {
	if err := conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseTryAgainLater, "chat is full"), time.Now().Add(time.Second)); err != nil {
		if closeErr := conn.Close(); closeErr != nil {
			return
		}
		return
	}
	if err := conn.Close(); err != nil {
		return
	}
}
