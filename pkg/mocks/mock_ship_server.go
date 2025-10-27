package mocks

import (
	"bytes"
	"net"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"edgex-device-service-dojo/pkg/protocol"
)

// MockShipServerConn is a mock implementation of net.Conn that simulates
// the UDP game server for testing purposes
type MockShipServerConn struct {
	// Buffers for reading/writing
	writeBuffer bytes.Buffer
	readBuffer  bytes.Buffer
	mu          sync.Mutex

	// Track ships for mock responses
	ships map[string]*protocol.ShipPosition

	// Channels for events
	eventQueue []*protocol.ShipEvent

	// Connection state
	closed bool
}

// NewMockShipServerConn creates a new mock connection with initial state
func NewMockShipServerConn() *MockShipServerConn {
	return &MockShipServerConn{
		ships:      make(map[string]*protocol.ShipPosition),
		eventQueue: make([]*protocol.ShipEvent, 0),
		closed:     false,
	}
}

// Read implements net.Conn.Read
// Returns data from the read buffer (server responses)
func (m *MockShipServerConn) Read(b []byte) (n int, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.closed {
		return 0, net.ErrClosed
	}

	// Wait a bit to simulate network delay
	time.Sleep(10 * time.Millisecond)

	// If there's nothing in the read buffer, return would block error
	if m.readBuffer.Len() == 0 {
		return 0, &net.OpError{Op: "read", Err: &timeoutError{}}
	}

	return m.readBuffer.Read(b)
}

// Write implements net.Conn.Write
// Processes client messages and generates appropriate responses
func (m *MockShipServerConn) Write(b []byte) (n int, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.closed {
		return 0, net.ErrClosed
	}

	// Parse the client message
	var clientMsg protocol.ClientMessage
	if err := proto.Unmarshal(b, &clientMsg); err != nil {
		return 0, err
	}

	// Process the message and generate response
	m.processClientMessage(&clientMsg)

	return len(b), nil
}

// processClientMessage handles different client message types
func (m *MockShipServerConn) processClientMessage(msg *protocol.ClientMessage) {
	switch clientMsg := msg.Message.(type) {
	case *protocol.ClientMessage_AddShip:
		m.handleAddShip(clientMsg.AddShip)
	case *protocol.ClientMessage_Fire:
		m.handleFire(clientMsg.Fire)
	case *protocol.ClientMessage_ChangeRow:
		m.handleChangeRow(clientMsg.ChangeRow)
	case *protocol.ClientMessage_Poll:
		m.handlePoll()
	}
}

// handleAddShip processes an AddShip request
func (m *MockShipServerConn) handleAddShip(req *protocol.AddShipRequest) {
	// Add ship to tracking
	m.ships[req.ShipId] = &protocol.ShipPosition{
		ShipId:                    req.ShipId,
		Row:                       req.Row,
		Column:                    0,
		Health:                    3,
		DistanceToFinish:          100,
		DistanceToClosestAsteroid: 10,
	}

	// Generate a ship added event
	event := &protocol.ShipEvent{
		EventType:                 protocol.EventType_MOVED,
		ShipId:                    req.ShipId,
		Health:                    3,
		DistanceToClosestAsteroid: 10,
		DistanceToFinish:          100,
		Row:                       req.Row,
		Column:                    0,
	}

	m.queueEvent(event)
}

// handleFire processes a Fire command
func (m *MockShipServerConn) handleFire(cmd *protocol.FireCommand) {
	ship, exists := m.ships[cmd.ShipId]
	if !exists {
		return
	}

	// Generate a fired laser event
	event := &protocol.ShipEvent{
		EventType:                 protocol.EventType_FIRED_LASER,
		ShipId:                    cmd.ShipId,
		Health:                    ship.Health,
		DistanceToClosestAsteroid: ship.DistanceToClosestAsteroid,
		DistanceToFinish:          ship.DistanceToFinish,
		Row:                       ship.Row,
		Column:                    ship.Column,
	}

	m.queueEvent(event)
}

// handleChangeRow processes a ChangeRow command
func (m *MockShipServerConn) handleChangeRow(cmd *protocol.ChangeRowCommand) {
	ship, exists := m.ships[cmd.ShipId]
	if !exists {
		return
	}

	// Update ship position
	ship.Row = cmd.NewRow

	// Generate a changed row event
	event := &protocol.ShipEvent{
		EventType:                 protocol.EventType_CHANGED_ROW,
		ShipId:                    cmd.ShipId,
		Health:                    ship.Health,
		DistanceToClosestAsteroid: ship.DistanceToClosestAsteroid,
		DistanceToFinish:          ship.DistanceToFinish,
		Row:                       ship.Row,
		Column:                    ship.Column,
	}

	m.queueEvent(event)
}

// handlePoll processes a Poll request
func (m *MockShipServerConn) handlePoll() {
	// Build poll response with all ships
	ships := make([]*protocol.ShipPosition, 0, len(m.ships))
	for _, ship := range m.ships {
		ships = append(ships, ship)
	}

	pollResp := &protocol.PollResponse{
		Ships: ships,
	}

	// Wrap in server message
	serverMsg := &protocol.ServerMessage{
		Message: &protocol.ServerMessage_PollResponse{
			PollResponse: pollResp,
		},
	}

	// Marshal and add to read buffer
	data, err := proto.Marshal(serverMsg)
	if err != nil {
		return
	}

	m.readBuffer.Write(data)
}

// queueEvent adds an event to the queue and prepares it for reading
func (m *MockShipServerConn) queueEvent(event *protocol.ShipEvent) {
	serverMsg := &protocol.ServerMessage{
		Message: &protocol.ServerMessage_Event{
			Event: event,
		},
	}

	data, err := proto.Marshal(serverMsg)
	if err != nil {
		return
	}

	m.readBuffer.Write(data)
}

// Close implements net.Conn.Close
func (m *MockShipServerConn) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed = true
	return nil
}

// LocalAddr implements net.Conn.LocalAddr
func (m *MockShipServerConn) LocalAddr() net.Addr {
	return &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 12345}
}

// RemoteAddr implements net.Conn.RemoteAddr
func (m *MockShipServerConn) RemoteAddr() net.Addr {
	return &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 54321}
}

// SetDeadline implements net.Conn.SetDeadline
func (m *MockShipServerConn) SetDeadline(t time.Time) error {
	return nil
}

// SetReadDeadline implements net.Conn.SetReadDeadline
func (m *MockShipServerConn) SetReadDeadline(t time.Time) error {
	return nil
}

// SetWriteDeadline implements net.Conn.SetWriteDeadline
func (m *MockShipServerConn) SetWriteDeadline(t time.Time) error {
	return nil
}

// Helper methods for testing

// GetShip returns a ship from the mock server's state
func (m *MockShipServerConn) GetShip(shipID string) (*protocol.ShipPosition, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ship, exists := m.ships[shipID]
	return ship, exists
}

// UpdateShipPosition manually updates a ship's position for testing
func (m *MockShipServerConn) UpdateShipPosition(shipID string, row, col, health int32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if ship, exists := m.ships[shipID]; exists {
		ship.Row = row
		ship.Column = col
		ship.Health = health
	}
}

// SimulateShipMove generates a MOVED event for a ship
func (m *MockShipServerConn) SimulateShipMove(shipID string, newCol int32) {
	m.mu.Lock()
	defer m.mu.Unlock()

	ship, exists := m.ships[shipID]
	if !exists {
		return
	}

	ship.Column = newCol
	ship.DistanceToFinish -= 1

	event := &protocol.ShipEvent{
		EventType:                 protocol.EventType_MOVED,
		ShipId:                    shipID,
		Health:                    ship.Health,
		DistanceToClosestAsteroid: ship.DistanceToClosestAsteroid,
		DistanceToFinish:          ship.DistanceToFinish,
		Row:                       ship.Row,
		Column:                    ship.Column,
	}

	m.queueEvent(event)
}

// timeoutError implements net.Error for timeout simulation
type timeoutError struct{}

func (e *timeoutError) Error() string   { return "i/o timeout" }
func (e *timeoutError) Timeout() bool   { return true }
func (e *timeoutError) Temporary() bool { return true }
