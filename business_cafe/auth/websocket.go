package auth

import (
	"log"
	"net/http"
	"sync"

	"github.com/gorilla/websocket"
)

// InitializeWebSocketManager is now a no-op as it's handled by pkg/websocket init
func InitializeWebSocketManager() {
	// Handled by pkg/websocket
}

// BroadcastMessage sends a message to all connected clients
func BroadcastMessage(msgType string, data interface{}) {
	GlobalManager.Broadcast(msgType, data)
}

// SendNotification sends a formatted notification to all connected clients
func SendNotification(phoneNumber, body string) {
	notification := NotificationEntry{
		PhoneNumber: phoneNumber,
		Body:        body,
	}
	BroadcastMessage("notification", notification)
}

// BroadcastNewDeliveryOrder sends a new delivery_agent order offer to all connected delivery_agent agents
func BroadcastNewDeliveryOrder(payload DeliveryOrderPayload) {
	BroadcastMessage("delivery_new_order", payload)
}

// WebSocketManager manages WebSocket connections
type WebSocketManager struct {
	clients     map[*websocket.Conn]bool
	clientsList []*websocket.Conn // For round-robin delivery_agent
	broadcast   chan WebSocketMessage
	balance     chan WebSocketMessage // For load-balanced delivery_agent
	register    chan *websocket.Conn
	unregister  chan *websocket.Conn
	mutex       sync.RWMutex
	nextClient  int // Index for round-robin
}

// WebSocketMessage represents a message sent over WebSocket
type WebSocketMessage struct {
	Type string      `json:"type"`
	Data interface{} `json:"data,omitempty"`
}

// SMSEntry represents a generic SMS message
type SMSEntry struct {
	PhoneNumber string `json:"phone_number"`
	Message     string `json:"message"`
}

// NotificationEntry represents a real-time notification
type NotificationEntry struct {
	PhoneNumber string `json:"phone_number"`
	Body        string `json:"body"`
}

// DeliveryOrderPayload represents a new delivery_agent order broadcast to delivery_agent agents
type DeliveryOrderPayload struct {
	OrderID      uint    `json:"order_id"`
	OrderNumber  string  `json:"order_number"`
	BusinessType string  `json:"business_type"` // cafe, restaurant, pharmacy, vendor
	BusinessID   uint    `json:"business_id"`
	TotalAmount  float64 `json:"total_amount"`
	DeliveryFee  float64 `json:"delivery_fee"`
	Address      string  `json:"address"`
}

var (
	GlobalManager *WebSocketManager
	Upgrader      = websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
		CheckOrigin: func(r *http.Request) bool {
			return true // Allow connections from any origin in development
		},
	}
)

func init() {
	GlobalManager = &WebSocketManager{
		clients:    make(map[*websocket.Conn]bool),
		broadcast:  make(chan WebSocketMessage),
		balance:    make(chan WebSocketMessage, 100),
		register:   make(chan *websocket.Conn),
		unregister: make(chan *websocket.Conn),
	}
	go GlobalManager.Run()
}

// Run starts the WebSocket manager's main loop
func (m *WebSocketManager) Run() {
	for {
		select {
		case conn := <-m.register:
			m.mutex.Lock()
			m.clients[conn] = true
			m.clientsList = append(m.clientsList, conn)
			m.mutex.Unlock()
			log.Printf("Client connected to WebSocket. Total clients: %d", len(m.clientsList))

		case conn := <-m.unregister:
			m.mutex.Lock()
			if _, ok := m.clients[conn]; ok {
				delete(m.clients, conn)
				for i, c := range m.clientsList {
					if c == conn {
						m.clientsList = append(m.clientsList[:i], m.clientsList[i+1:]...)
						if m.nextClient >= len(m.clientsList) && len(m.clientsList) > 0 {
							m.nextClient = 0
						}
						break
					}
				}
				conn.Close()
			}
			m.mutex.Unlock()
			log.Println("Client disconnected from WebSocket")

		case message := <-m.broadcast:
			m.mutex.RLock()
			for conn := range m.clients {
				err := conn.WriteJSON(message)
				if err != nil {
					log.Printf("Error broadcasting to client: %v", err)
				}
			}
			m.mutex.RUnlock()

		case message := <-m.balance:
			m.mutex.Lock()
			if len(m.clientsList) > 0 {
				if m.nextClient >= len(m.clientsList) {
					m.nextClient = 0
				}
				conn := m.clientsList[m.nextClient]
				err := conn.WriteJSON(message)
				if err != nil {
					log.Printf("Error sending balanced message: %v. Retrying...", err)
					delete(m.clients, conn)
					m.clientsList = append(m.clientsList[:m.nextClient], m.clientsList[m.nextClient+1:]...)
					conn.Close()
					if len(m.clientsList) > 0 {
						if m.nextClient >= len(m.clientsList) {
							m.nextClient = 0
						}
						_ = m.clientsList[m.nextClient].WriteJSON(message)
						m.nextClient = (m.nextClient + 1) % len(m.clientsList)
					}
				} else {
					m.nextClient = (m.nextClient + 1) % len(m.clientsList)
				}
			} else {
				log.Println("Warning: No clients connected for balanced delivery_agent")
			}
			m.mutex.Unlock()
		}
	}
}

// Register connects a new client
func (m *WebSocketManager) Register(conn *websocket.Conn) {
	m.register <- conn
}

// Unregister disconnects a client
func (m *WebSocketManager) Unregister(conn *websocket.Conn) {
	m.unregister <- conn
}

// Broadcast sends a message to all clients
func (m *WebSocketManager) Broadcast(msgType string, data interface{}) {
	m.broadcast <- WebSocketMessage{Type: msgType, Data: data}
}
