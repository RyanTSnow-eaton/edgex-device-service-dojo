package main

import (
	"flag"
	"fmt"
	"log"
	"math/rand"
	"net"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"google.golang.org/protobuf/proto"

	pb "edgex-device-service-dojo/pkg/protocol" // Update with your module path
)

const (
	FIELD_WIDTH  = 100
	FIELD_HEIGHT = 10
	MAX_HEALTH   = 3
	UDP_PORT     = 8888
)

type Asteroid struct {
	Row    int
	Column int
}

type Laser struct {
	Row       int
	Column    int
	CreatedAt time.Time
}

type Ship struct {
	ID       string
	Row      int
	Column   int
	Shape    string
	Speed    int
	Health   int
	LastMove time.Time
}

type GameState struct {
	Ships     map[string]*Ship
	Asteroids []Asteroid
	Lasers    []Laser
	mu        sync.RWMutex
}

type ClientAddr struct {
	addr *net.UDPAddr
}

type model struct {
	game           *GameState
	conn           *net.UDPConn
	clients        map[string]*ClientAddr
	clientsMu      sync.RWMutex
	width          int
	height         int
	simulationMode bool
}

type (
	tickMsg time.Time
	udpMsg  struct {
		data []byte
		addr *net.UDPAddr
	}
)

func NewGameState() *GameState {
	gs := &GameState{
		Ships:     make(map[string]*Ship),
		Asteroids: make([]Asteroid, 0),
		Lasers:    make([]Laser, 0),
	}

	// Populate with random asteroids
	// MODIFY THIS NUMBER to change asteroid count
	rand.Seed(time.Now().UnixNano())
	for i := 0; i < 100; i++ { // <-- Change 30 to any number you want
		gs.Asteroids = append(gs.Asteroids, Asteroid{
			Row:    rand.Intn(FIELD_HEIGHT) + 1,
			Column: rand.Intn(FIELD_WIDTH-20) + 10, // Spawns between column 10-80
		})
	}

	return gs
}

func (gs *GameState) AddShip(id string, row, speed int, shape string) {
	gs.mu.Lock()
	defer gs.mu.Unlock()

	gs.Ships[id] = &Ship{
		ID:       id,
		Row:      row,
		Column:   0,
		Shape:    shape,
		Speed:    speed,
		Health:   MAX_HEALTH,
		LastMove: time.Now(),
	}
}

func (gs *GameState) FireLaser(shipID string) bool {
	gs.mu.Lock()
	defer gs.mu.Unlock()

	ship, exists := gs.Ships[shipID]
	if !exists {
		return false
	}

	gs.Lasers = append(gs.Lasers, Laser{
		Row:       ship.Row,
		Column:    ship.Column + 1,
		CreatedAt: time.Now(),
	})

	return true
}

func (gs *GameState) ChangeShipRow(shipID string, newRow int) bool {
	gs.mu.Lock()
	defer gs.mu.Unlock()

	ship, exists := gs.Ships[shipID]
	if !exists {
		return false
	}

	// Validate row is within bounds
	if newRow < 1 || newRow > FIELD_HEIGHT {
		return false
	}

	ship.Row = newRow
	return true
}

func (gs *GameState) DistanceToClosestAsteroid(ship *Ship) int {
	minDist := FIELD_WIDTH
	for _, ast := range gs.Asteroids {
		if ast.Row == ship.Row && ast.Column > ship.Column {
			dist := ast.Column - ship.Column
			if dist < minDist {
				minDist = dist
			}
		}
	}
	return minDist
}

func (gs *GameState) Update() []*pb.ShipEvent {
	gs.mu.Lock()
	defer gs.mu.Unlock()

	events := make([]*pb.ShipEvent, 0)
	now := time.Now()

	// Update lasers
	newLasers := make([]Laser, 0)
	for _, laser := range gs.Lasers {
		// Check if laser hits asteroid
		hit := false
		newAsteroids := make([]Asteroid, 0)
		for _, ast := range gs.Asteroids {
			if ast.Row == laser.Row && ast.Column <= laser.Column+10 && ast.Column >= laser.Column {
				hit = true
				// Don't add this asteroid back
			} else {
				newAsteroids = append(newAsteroids, ast)
			}
		}
		gs.Asteroids = newAsteroids

		// Keep laser if it hasn't hit and is not old
		if !hit && now.Sub(laser.CreatedAt) < 500*time.Millisecond {
			newLasers = append(newLasers, laser)
		}
	}
	gs.Lasers = newLasers

	// Update ships
	for id, ship := range gs.Ships {
		moveInterval := time.Duration(1000/ship.Speed) * time.Millisecond

		if now.Sub(ship.LastMove) >= moveInterval {
			ship.Column++
			ship.LastMove = now

			// Check if reached finish
			if ship.Column >= FIELD_WIDTH {
				events = append(events, &pb.ShipEvent{
					EventType:                 pb.EventType_REACHED_FINISH,
					ShipId:                    ship.ID,
					Health:                    int32(ship.Health),
					DistanceToClosestAsteroid: int32(gs.DistanceToClosestAsteroid(ship)),
					DistanceToFinish:          0,
					Row:                       int32(ship.Row),
					Column:                    int32(ship.Column),
				})
				delete(gs.Ships, id)
				continue
			}

			// Check collision with asteroid
			hitAsteroid := false
			for i, ast := range gs.Asteroids {
				if ast.Row == ship.Row && ast.Column == ship.Column {
					ship.Health--
					hitAsteroid = true
					// Remove asteroid
					gs.Asteroids = append(gs.Asteroids[:i], gs.Asteroids[i+1:]...)

					events = append(events, &pb.ShipEvent{
						EventType:                 pb.EventType_HIT_ASTEROID,
						ShipId:                    ship.ID,
						Health:                    int32(ship.Health),
						DistanceToClosestAsteroid: int32(gs.DistanceToClosestAsteroid(ship)),
						DistanceToFinish:          int32(FIELD_WIDTH - ship.Column),
						Row:                       int32(ship.Row),
						Column:                    int32(ship.Column),
					})

					if ship.Health <= 0 {
						events = append(events, &pb.ShipEvent{
							EventType:                 pb.EventType_DESTROYED,
							ShipId:                    ship.ID,
							Health:                    0,
							DistanceToClosestAsteroid: 0,
							DistanceToFinish:          int32(FIELD_WIDTH - ship.Column),
							Row:                       int32(ship.Row),
							Column:                    int32(ship.Column),
						})
						delete(gs.Ships, id)
					}
					break
				}
			}

			if !hitAsteroid && gs.Ships[id] != nil {
				events = append(events, &pb.ShipEvent{
					EventType:                 pb.EventType_MOVED,
					ShipId:                    ship.ID,
					Health:                    int32(ship.Health),
					DistanceToClosestAsteroid: int32(gs.DistanceToClosestAsteroid(ship)),
					DistanceToFinish:          int32(FIELD_WIDTH - ship.Column),
					Row:                       int32(ship.Row),
					Column:                    int32(ship.Column),
				})
			}
		}
	}

	return events
}

func initialModel(simulationMode bool) model {
	conn, err := net.ListenUDP("udp", &net.UDPAddr{Port: UDP_PORT})
	if err != nil {
		log.Fatal(err)
	}

	m := model{
		game:           NewGameState(),
		conn:           conn,
		clients:        make(map[string]*ClientAddr),
		simulationMode: simulationMode,
	}

	if simulationMode {
		// Add some demo ships
		m.game.AddShip("alpha", 2, 2, "A")
		m.game.AddShip("beta", 5, 1, "B")
		m.game.AddShip("gamma", 8, 3, "G")
	}

	return m
}

func (m model) Init() tea.Cmd {
	return tea.Batch(
		tickCmd(),
		listenUDP(m.conn),
	)
}

func tickCmd() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func listenUDP(conn *net.UDPConn) tea.Cmd {
	return func() tea.Msg {
		buf := make([]byte, 1024)
		conn.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
		n, addr, err := conn.ReadFromUDP(buf)
		if err != nil {
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				return listenUDP(conn)()
			}
			return nil
		}
		return udpMsg{data: buf[:n], addr: addr}
	}
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if msg.String() == "q" || msg.String() == "ctrl+c" {
			m.conn.Close()
			return m, tea.Quit
		}

		// Simulation mode controls
		if m.simulationMode {
			switch msg.String() {
			case "f":
				// Fire random ship's laser
				m.game.mu.RLock()
				for id := range m.game.Ships {
					m.game.mu.RUnlock()
					m.game.FireLaser(id)
					break
				}
			}
		}

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

	case tickMsg:
		events := m.game.Update()

		// Broadcast events to all clients
		for _, event := range events {
			serverMsg := &pb.ServerMessage{
				Message: &pb.ServerMessage_Event{Event: event},
			}
			m.broadcastMessage(serverMsg)
		}

		return m, tea.Batch(tickCmd(), listenUDP(m.conn))

	case udpMsg:
		m.handleUDPMessage(msg.data, msg.addr)
		return m, listenUDP(m.conn)
	}

	return m, nil
}

func (m *model) handleUDPMessage(data []byte, addr *net.UDPAddr) {
	var clientMsg pb.ClientMessage
	if err := proto.Unmarshal(data, &clientMsg); err != nil {
		log.Printf("Failed to unmarshal: %v", err)
		return
	}

	// Register client
	addrKey := addr.String()
	m.clientsMu.Lock()
	m.clients[addrKey] = &ClientAddr{addr: addr}
	m.clientsMu.Unlock()

	switch msg := clientMsg.Message.(type) {
	case *pb.ClientMessage_AddShip:
		req := msg.AddShip
		if req.Row >= 1 && req.Row <= FIELD_HEIGHT && req.Speed >= 1 && req.Speed <= 3 {
			m.game.AddShip(req.ShipId, int(req.Row), int(req.Speed), req.Shape)
		}

	case *pb.ClientMessage_Fire:
		if m.game.FireLaser(msg.Fire.ShipId) {
			event := &pb.ShipEvent{
				EventType: pb.EventType_FIRED_LASER,
				ShipId:    msg.Fire.ShipId,
			}
			serverMsg := &pb.ServerMessage{
				Message: &pb.ServerMessage_Event{Event: event},
			}
			m.broadcastMessage(serverMsg)
		}

	case *pb.ClientMessage_ChangeRow:
		if m.game.ChangeShipRow(msg.ChangeRow.ShipId, int(msg.ChangeRow.NewRow)) {
			// Get updated ship info for event
			m.game.mu.RLock()
			ship, exists := m.game.Ships[msg.ChangeRow.ShipId]
			if exists {
				event := &pb.ShipEvent{
					EventType:                 pb.EventType_CHANGED_ROW,
					ShipId:                    ship.ID,
					Health:                    int32(ship.Health),
					DistanceToClosestAsteroid: int32(m.game.DistanceToClosestAsteroid(ship)),
					DistanceToFinish:          int32(FIELD_WIDTH - ship.Column),
					Row:                       int32(ship.Row),
					Column:                    int32(ship.Column),
				}
				m.game.mu.RUnlock()

				serverMsg := &pb.ServerMessage{
					Message: &pb.ServerMessage_Event{Event: event},
				}
				m.broadcastMessage(serverMsg)
			} else {
				m.game.mu.RUnlock()
			}
		}

	case *pb.ClientMessage_Poll:
		m.game.mu.RLock()
		positions := make([]*pb.ShipPosition, 0, len(m.game.Ships))
		for _, ship := range m.game.Ships {
			positions = append(positions, &pb.ShipPosition{
				ShipId:                    ship.ID,
				Row:                       int32(ship.Row),
				Column:                    int32(ship.Column),
				Health:                    int32(ship.Health),
				DistanceToFinish:          int32(FIELD_WIDTH - ship.Column),
				DistanceToClosestAsteroid: int32(m.game.DistanceToClosestAsteroid(ship)),
			})
		}
		m.game.mu.RUnlock()

		response := &pb.ServerMessage{
			Message: &pb.ServerMessage_PollResponse{
				PollResponse: &pb.PollResponse{Ships: positions},
			},
		}
		m.sendMessage(response, addr)
	}
}

func (m *model) sendMessage(msg *pb.ServerMessage, addr *net.UDPAddr) {
	data, err := proto.Marshal(msg)
	if err != nil {
		log.Printf("Failed to marshal: %v", err)
		return
	}
	m.conn.WriteToUDP(data, addr)
}

func (m *model) broadcastMessage(msg *pb.ServerMessage) {
	data, err := proto.Marshal(msg)
	if err != nil {
		log.Printf("Failed to marshal: %v", err)
		return
	}

	m.clientsMu.RLock()
	defer m.clientsMu.RUnlock()

	for _, client := range m.clients {
		m.conn.WriteToUDP(data, client.addr)
	}
}

func (m model) View() string {
	var sb strings.Builder

	// Styles
	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#00FF00")).
		Padding(0, 1)

	borderStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#555555"))

	shipStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#00FFFF")).
		Bold(true)

	asteroidStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#FF0000"))

	laserStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#FFFF00"))

	// Title
	title := "SPACESHIP PROTOCOL DEMO"
	if m.simulationMode {
		title += " [SIMULATION MODE]"
	}
	sb.WriteString(titleStyle.Render(title) + "\n\n")

	// Game field
	m.game.mu.RLock()
	defer m.game.mu.RUnlock()

	// Create field
	field := make([][]string, FIELD_HEIGHT+1)
	for i := range field {
		field[i] = make([]string, FIELD_WIDTH+1)
		for j := range field[i] {
			field[i][j] = " "
		}
	}

	// Place asteroids
	for _, ast := range m.game.Asteroids {
		if ast.Row >= 1 && ast.Row <= FIELD_HEIGHT && ast.Column >= 0 && ast.Column < FIELD_WIDTH {
			field[ast.Row][ast.Column] = asteroidStyle.Render("*")
		}
	}

	// Place lasers
	for _, laser := range m.game.Lasers {
		for i := laser.Column; i < laser.Column+10 && i < FIELD_WIDTH; i++ {
			if laser.Row >= 1 && laser.Row <= FIELD_HEIGHT {
				field[laser.Row][i] = laserStyle.Render("-")
			}
		}
	}

	// Place ships
	for _, ship := range m.game.Ships {
		if ship.Row >= 1 && ship.Row <= FIELD_HEIGHT && ship.Column >= 0 && ship.Column < FIELD_WIDTH {
			field[ship.Row][ship.Column] = shipStyle.Render(ship.Shape)
		}
	}

	// Draw field
	sb.WriteString(borderStyle.Render("╔"+strings.Repeat("═", FIELD_WIDTH+2)+"╗") + "\n")
	for row := 1; row <= FIELD_HEIGHT; row++ {
		sb.WriteString(borderStyle.Render("║") + " ")
		for col := 0; col < FIELD_WIDTH; col++ {
			sb.WriteString(field[row][col])
		}
		sb.WriteString(borderStyle.Render(" ║") + lipgloss.NewStyle().Faint(true).Render(fmt.Sprintf(" Row %d", row)) + "\n")
	}
	sb.WriteString(borderStyle.Render("╚"+strings.Repeat("═", FIELD_WIDTH+2)+"╝") + "\n")

	// Stats
	sb.WriteString("\n")
	sb.WriteString(fmt.Sprintf("Ships: %d | Asteroids: %d | UDP Port: %d\n",
		len(m.game.Ships), len(m.game.Asteroids), UDP_PORT))

	if m.simulationMode {
		sb.WriteString(lipgloss.NewStyle().Faint(true).Render("Press 'f' to fire laser | Press 'q' to quit\n"))
	} else {
		sb.WriteString(lipgloss.NewStyle().Faint(true).Render("Listening for UDP commands | Press 'q' to quit\n"))
	}

	return sb.String()
}

func main() {
	simulationMode := flag.Bool("sim", false, "Run in simulation mode with auto-generated ships")
	flag.Parse()

	p := tea.NewProgram(initialModel(*simulationMode), tea.WithAltScreen())

	if _, err := p.Run(); err != nil {
		log.Fatal(err)
	}
}
