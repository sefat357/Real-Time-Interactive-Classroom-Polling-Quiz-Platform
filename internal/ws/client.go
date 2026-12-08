package ws

import (
	"encoding/json"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

const (
	// Time allowed to write a message to the peer.
	writeWait = 10 * time.Second

	// Time allowed to read the next pong message from the peer.
	pongWait = 60 * time.Second

	// Send pings to peer with this period. Must be less than pongWait.
	pingPeriod = (pongWait * 9) / 10

	// Maximum message size allowed from peer (64 KB).
	maxMessageSize = 64 * 1024

	// Outbound buffered message capacity per client.
	sendBufferSize = 256
)

const internalInvalidJSONType = "__INVALID_JSON__"

type clientMessage struct {
	client   *Client
	envelope Envelope
	rawErr   string
}

// Client represents a single WebSocket connection (host or student) inside a Room.
type Client struct {
	room         *Room
	conn         *websocket.Conn
	send         chan []byte
	closeOnce    sync.Once
	writeStarted atomic.Bool
	writeDone    chan struct{}

	role     string
	clientID string
	userID   *string
	nickname string
}

// NewClient constructs a Client bound to a Room and WebSocket connection.
func NewClient(room *Room, conn *websocket.Conn, role, clientID, nickname string) *Client {
	return &Client{
		room:      room,
		conn:      conn,
		send:      make(chan []byte, sendBufferSize),
		writeDone: make(chan struct{}),
		role:      role,
		clientID:  clientID,
		nickname:  nickname,
	}
}

func (c *Client) closeSend() {
	c.closeOnce.Do(func() {
		close(c.send)
	})
}

// readPump pumps messages from the WebSocket connection to the Room's inbound channel.
// One readPump goroutine runs per connection.
func (c *Client) readPump() {
	defer func() {
		select {
		case c.room.unregister <- c:
		case <-c.room.done:
		}
		_ = c.conn.Close()
	}()

	c.conn.SetReadLimit(maxMessageSize)
	_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		_, message, err := c.conn.ReadMessage()
		if err != nil {
			break
		}

		var env Envelope
		if err := json.Unmarshal(message, &env); err != nil {
			msg := clientMessage{
				client: c,
				envelope: Envelope{
					Type: internalInvalidJSONType,
				},
				rawErr: "invalid JSON message format",
			}
			select {
			case c.room.inbound <- msg:
			case <-c.room.done:
				return
			}
			continue
		}

		select {
		case c.room.inbound <- clientMessage{client: c, envelope: env}:
		case <-c.room.done:
			return
		}
	}
}

// writePump pumps messages from the buffered send channel to the WebSocket connection.
// This is the SOLE goroutine permitted to write to c.conn.
func (c *Client) writePump() {
	c.writeStarted.Store(true)
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		_ = c.conn.Close()
		close(c.writeDone)
	}()

	for {
		select {
		case message, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			if err := c.conn.WriteMessage(websocket.TextMessage, message); err != nil {
				return
			}

			// Drain any additional queued messages as distinct WebSocket text frames
			n := len(c.send)
			for i := 0; i < n; i++ {
				queued, open := <-c.send
				if !open {
					_ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})
					return
				}
				_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
				if err := c.conn.WriteMessage(websocket.TextMessage, queued); err != nil {
					return
				}
			}

		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
