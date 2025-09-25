package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/websocket/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TODO: Remove this from here
type Message struct {
	ID         string    `json:"id" db:"id"`
	Content    string    `json:"content" db:"content"`
	UserID     string    `json:"user_id" db:"user_id"`
	ChatroomID string    `json:"chatroom_id" db:"chatroom_id"`
	CreatedAt  time.Time `json:"created_at" db:"created_at"`
}

// Manages all connections
type WebSocketHub struct {
	logger             *log.Logger
	clients            map[*WebSocketClient]bool
	broadcast          chan []byte
	register           chan *WebSocketClient
	unregister         chan *WebSocketClient
	mu                 sync.RWMutex
	databaseConnection *pgxpool.Pool // TODO: Remove this from here
}

type WebSocketClient struct {
	conn     *websocket.Conn
	send     chan []byte
	userID   string
	userName string
	email    string
	hub      *WebSocketHub
}

type WebSocketMessage struct {
	Type       string    `json:"type"`
	MessageID  string    `json:"message_id,omitempty"`
	Content    string    `json:"content,omitempty"`
	UserID     string    `json:"user_id,omitempty"`
	UserName   string    `json:"user_name,omitempty"`
	ChatroomID string    `json:"chatroom_id,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	Error      string    `json:"error,omitempty"`
}

func NewWebSocketHub(logger *log.Logger, databaseConnection *pgxpool.Pool) *WebSocketHub {
	return &WebSocketHub{
		logger:             logger,
		clients:            make(map[*WebSocketClient]bool),
		broadcast:          make(chan []byte),
		register:           make(chan *WebSocketClient),
		unregister:         make(chan *WebSocketClient),
		databaseConnection: databaseConnection,
	}
}

func (wsHub *WebSocketHub) ManageConnections() {
	for {
		select {
		case client := <-wsHub.register:
			wsHub.mu.Lock()
			wsHub.clients[client] = true
			wsHub.mu.Unlock()
			wsHub.logger.Printf("WebSocket client connected: %s (%s)", client.userName, client.userID)

			welcomeMsg := WebSocketMessage{
				Type:    "connection_established",
				Content: "Successfully connected to Messenger-X",
			}

			if data, err := json.Marshal(welcomeMsg); err == nil {
				select {
				case client.send <- data:
				default:
					close(client.send)
					wsHub.mu.Lock()
					delete(wsHub.clients, client)
					wsHub.mu.Unlock()
				}
			}

		case client := <-wsHub.unregister:
			wsHub.mu.Lock()
			if _, ok := wsHub.clients[client]; ok {
				delete(wsHub.clients, client)
				close(client.send)
				wsHub.logger.Printf("WebSocket client disconnected: %s (%s)", client.userName, client.userID)
			}
			wsHub.mu.Unlock()

		case message := <-wsHub.broadcast:
			wsHub.mu.RLock()
			for client := range wsHub.clients {
				select {
				case client.send <- message:
				default:
					close(client.send)
					delete(wsHub.clients, client)
				}
			}
			wsHub.mu.RUnlock()
		}
	}
}

func (wsHub *WebSocketHub) broadcastMessage(msg WebSocketMessage) {
	if data, err := json.Marshal(msg); err == nil {
		wsHub.broadcast <- data
	} else {
		wsHub.logger.Printf("Websocket broadcast marshal error: %v", err)
	}
}

func (wsClient *WebSocketClient) messageReader() {
	defer func() {
		wsClient.hub.logger.Printf("WebSocket: Client %s (%s) reader finished", wsClient.userName, wsClient.userID)
		wsClient.hub.unregister <- wsClient
		wsClient.conn.Close()
	}()

	wsClient.conn.SetReadLimit(5 * 1024 * 1024) // 10 MB
	wsClient.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	wsClient.conn.SetPongHandler(func(string) error {
		wsClient.hub.logger.Printf("WebSocket: Pong received from %s", wsClient.userName)
		wsClient.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		return nil
	})

	wsClient.hub.logger.Printf("WebSocket: Starting reader for %s (%s)", wsClient.userName, wsClient.userID)

	for {
		var msg WebSocketMessage
		err := wsClient.conn.ReadJSON(&msg)
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				wsClient.hub.logger.Printf("WebSocket: Unexpected close error from %s: %v", wsClient.userName, err)
			} else {
				wsClient.hub.logger.Printf("WebSocket: Normal close from %s: %v", wsClient.userName, err)
			}
			break
		}

		wsClient.hub.logger.Printf("WebSocket: Message received from %s: %+v", wsClient.userName, msg)
		wsClient.readMessage(msg)
	}
}

func (wsClient *WebSocketClient) messageWriter() {
	ticker := time.NewTicker(40 * time.Second)
	defer func() {
		wsClient.hub.logger.Printf("WebSocket: Client %s (%s) writer finished", wsClient.userName, wsClient.userID)
		ticker.Stop()
		wsClient.conn.Close()
	}()

	wsClient.hub.logger.Printf("WebSocket: Starting writer for %s (%s)", wsClient.userName, wsClient.userID)

	for {
		select {
		case message, ok := <-wsClient.send:
			wsClient.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if !ok {
				wsClient.hub.logger.Printf("WebSocket: Send channel closed for %s", wsClient.userName)
				wsClient.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			var wsMsg WebSocketMessage
			if err := json.Unmarshal(message, &wsMsg); err != nil {
				wsClient.hub.logger.Printf("WebSocket: Error unmarshaling message for %s: %v", wsClient.userName, err)
				continue
			}

			if err := wsClient.conn.WriteJSON(wsMsg); err != nil {
				wsClient.hub.logger.Printf("WebSocket: Error writing message to %s: %v", wsClient.userName, err)
				return
			}

			wsClient.hub.logger.Printf("WebSocket: Message sent to %s: %s", wsClient.userName, wsMsg.Type)

		case <-ticker.C:
			wsClient.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := wsClient.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				wsClient.hub.logger.Printf("WebSocket: Error sending ping to %s: %v", wsClient.userName, err)
				return
			}
			wsClient.hub.logger.Printf("WebSocket: Ping sent to %s", wsClient.userName)
		}
	}
}

func (wsClient *WebSocketClient) readMessage(msg WebSocketMessage) {
	wsClient.hub.logger.Printf("WebSocket: Handling message type '%s' from %s", msg.Type, wsClient.userName)

	switch msg.Type {
	case "send_message":
		wsClient.writeMessage(msg)
	case "ping":
		pongMsg := WebSocketMessage{
			Type: "pong",
		}
		if data, err := json.Marshal(pongMsg); err == nil {
			select {
			case wsClient.send <- data:
				wsClient.hub.logger.Printf("WebSocket: Pong sent to %s", wsClient.userName)
			default:
				wsClient.hub.logger.Printf("WebSocket: Failed to send pong to %s (channel full)", wsClient.userName)
			}
		}
	default:
		wsClient.hub.logger.Printf("WebSocket: Unknown message type '%s' from %s", msg.Type, wsClient.userName)
		errorMsg := WebSocketMessage{
			Type:  "error",
			Error: fmt.Sprintf("Unknown message type: %s", msg.Type),
		}
		if data, err := json.Marshal(errorMsg); err == nil {
			select {
			case wsClient.send <- data:
			default:
				wsClient.hub.logger.Printf("WebSocket: Failed to send error message to %s (channel full)", wsClient.userName)
			}
		}
	}
}

func (wsClient *WebSocketClient) writeMessage(msg WebSocketMessage) {
	wsClient.hub.logger.Printf("WebSocket: Processing send_message from %s", wsClient.userName)

	// Validar dados da mensagem
	if msg.Content == "" || msg.ChatroomID == "" {
		wsClient.hub.logger.Printf(
			"WebSocket: Invalid message data from %s: content='%s', chatroom_id='%s'",
			wsClient.userName, msg.Content, msg.ChatroomID,
		)

		errorMsg := WebSocketMessage{
			Type:  "error",
			Error: "Content and chatroom_id are required",
		}

		if data, err := json.Marshal(errorMsg); err == nil {
			select {
			case wsClient.send <- data:
			default:
			}
		}
		return
	}

	if len(msg.Content) > 10000 {
		wsClient.hub.logger.Printf("WebSocket: Message too long from %s: %d characters", wsClient.userName, len(msg.Content))
		errorMsg := WebSocketMessage{
			Type:  "error",
			Error: "Message content too long (max 10000 characters)",
		}
		if data, err := json.Marshal(errorMsg); err == nil {
			select {
			case wsClient.send <- data:
			default:
			}
		}
		return
	}

	// Gerar ID da mensagem
	messageID, err := uuid.NewV7()
	if err != nil {
		wsClient.hub.logger.Printf("Failed to generate UUIDv7. Cause: %s", err)
		messageID = uuid.New()
	}

	now := time.Now().UTC()
	newMessage := Message{
		ID:         messageID.String(),
		Content:    msg.Content,
		UserID:     wsClient.userID,
		ChatroomID: msg.ChatroomID,
		CreatedAt:  now,
	}

	wsClient.hub.logger.Printf("WebSocket: Saving message to database: %s", newMessage.ID)

	// Salvar mensagem no banco de dados
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if _, err := wsClient.hub.databaseConnection.Exec(
		ctx,
		`INSERT INTO messages 
			(id, content, user_id, chatroom_id, created_at)
		 VALUES 
		 	($1, $2, $3, $4, $5)
		`,
		newMessage.ID,
		newMessage.Content,
		newMessage.UserID,
		newMessage.ChatroomID,
		newMessage.CreatedAt,
	); err != nil {
		wsClient.hub.logger.Printf("WebSocket: Failed to insert message into database from %s. Cause: %s", wsClient.userName, err)
		errorMsg := WebSocketMessage{
			Type:  "error",
			Error: "Failed to save message",
		}
		if data, err := json.Marshal(errorMsg); err == nil {
			select {
			case wsClient.send <- data:
			default:
			}
		}
		return
	}

	wsClient.hub.logger.Printf("WebSocket: Message saved successfully, broadcasting to all clients")

	broadcastMsg := WebSocketMessage{
		Type:       "new_message",
		MessageID:  newMessage.ID,
		Content:    newMessage.Content,
		UserID:     wsClient.userID,
		UserName:   wsClient.userName,
		ChatroomID: newMessage.ChatroomID,
		CreatedAt:  newMessage.CreatedAt,
	}

	wsClient.hub.broadcastMessage(broadcastMsg)
	wsClient.hub.logger.Printf("WebSocket: Message broadcasted successfully")
}

type WebSocketHandlers struct {
	hub    *WebSocketHub
	logger *log.Logger
}

func NewWebSocketHandlers(hub *WebSocketHub, logger *log.Logger) *WebSocketHandlers {
	return &WebSocketHandlers{
		hub:    hub,
		logger: logger,
	}
}

func (wsH *WebSocketHandlers) Handle(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	userEmail := c.Locals("email").(string)
	userName := c.Locals("name").(string)

	return websocket.New(func(conn *websocket.Conn) {
		client := &WebSocketClient{
			conn:     conn,
			send:     make(chan []byte, 256),
			email:    userEmail,
			userID:   userID,
			userName: userName,
			hub:      wsH.hub,
		}

		client.hub.register <- client

		go client.messageWriter()
		client.messageReader()
	})(c)
}
