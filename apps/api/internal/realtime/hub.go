package realtime

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"sync"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/rangka/api/internal/auth"
	"github.com/redis/go-redis/v9"
)

const pubsubChannel = "rangka:events"

// Event is a real-time message broadcast to workspace subscribers.
type Event struct {
	WorkspaceID uuid.UUID `json:"workspace_id"`
	ProjectID   uuid.UUID `json:"project_id,omitempty"`
	UserID      uuid.UUID `json:"user_id,omitempty"` // optional target user for notifications
	Type        string    `json:"type"`
	Payload     any       `json:"payload"`
}

type client struct {
	conn        *websocket.Conn
	userID      uuid.UUID
	workspaceID uuid.UUID
	send        chan []byte
}

// Hub manages WebSocket connections and fans out Redis Pub/Sub events.
type Hub struct {
	rdb       *redis.Client
	authSvc   *auth.Service
	appOrigin string
	upgrader  websocket.Upgrader

	mu      sync.RWMutex
	clients map[*client]struct{}
}

func NewHub(rdb *redis.Client, authSvc *auth.Service, appOrigin string) *Hub {
	h := &Hub{
		rdb:       rdb,
		authSvc:   authSvc,
		appOrigin: appOrigin,
		clients:   make(map[*client]struct{}),
	}
	h.upgrader = websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool {
			origin := r.Header.Get("Origin")
			return origin == "" || origin == appOrigin
		},
	}
	return h
}

// StartSubscriber listens to Redis Pub/Sub and forwards events to connected clients.
func (h *Hub) StartSubscriber(ctx context.Context) {
	if h.rdb == nil {
		return
	}
	sub := h.rdb.Subscribe(ctx, pubsubChannel)
	go func() {
		defer func() { _ = sub.Close() }()
		ch := sub.Channel()
		for {
			select {
			case <-ctx.Done():
				return
			case msg, ok := <-ch:
				if !ok {
					return
				}
				var ev Event
				if err := json.Unmarshal([]byte(msg.Payload), &ev); err != nil {
					continue
				}
				h.dispatchLocal(ev, []byte(msg.Payload))
			}
		}
	}()
}

// Publish publishes an event to Redis Pub/Sub (or dispatches locally if Redis is nil).
func (h *Hub) Publish(ctx context.Context, ev Event) {
	raw, err := json.Marshal(ev)
	if err != nil {
		return
	}
	if h.rdb != nil {
		if err := h.rdb.Publish(ctx, pubsubChannel, string(raw)).Err(); err != nil {
			log.Printf("redis publish error: %v", err)
			h.dispatchLocal(ev, raw)
		}
		return
	}
	h.dispatchLocal(ev, raw)
}

func (h *Hub) dispatchLocal(ev Event, raw []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.clients {
		if c.workspaceID != ev.WorkspaceID {
			continue
		}
		if ev.UserID != uuid.Nil && c.userID != ev.UserID {
			continue
		}
		select {
		case c.send <- raw:
		default:
		}
	}
}

// HandleWS upgrades HTTP requests to WebSocket after verifying cookie auth and workspace membership.
func (h *Hub) HandleWS(w http.ResponseWriter, r *http.Request) {
	au, ok := auth.UserFromContext(r.Context())
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	wsID, err := uuid.Parse(r.URL.Query().Get("workspace_id"))
	if err != nil {
		http.Error(w, "workspace_id diperlukan", http.StatusBadRequest)
		return
	}
	if _, err := h.authSvc.RequireRole(r.Context(), wsID, au.ID, "viewer"); err != nil {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	conn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	c := &client{
		conn:        conn,
		userID:      au.ID,
		workspaceID: wsID,
		send:        make(chan []byte, 64),
	}

	h.mu.Lock()
	h.clients[c] = struct{}{}
	h.mu.Unlock()

	go func() {
		defer func() {
			_ = conn.Close()
		}()
		for msg := range c.send {
			if err := conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		}
	}()

	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			break
		}
	}

	h.mu.Lock()
	delete(h.clients, c)
	h.mu.Unlock()
	close(c.send)
}
