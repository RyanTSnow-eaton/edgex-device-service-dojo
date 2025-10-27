package main

import (
	"fmt"
	"log"
	"net"
	"time"

	"edgex-device-service-dojo/pkg/protocol"
)

func main() {

	eventChan := make(chan *protocol.ShipEvent, 10)
	pollChan := make(chan *protocol.PollResponse)
	// Connect to server
	conn, err := net.Dial("udp", "localhost:8888")
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()

	fmt.Println("Connected to spaceship server on localhost:8888")

	// Start listening for server messages in background
	go protocol.ListenForEvents(conn, eventChan, pollChan)
	go printPollResponse(pollChan)

	// Add a ship
	fmt.Println("\n=== Adding ship 'Explorer' ===")
	protocol.AddShip(conn, "Explorer", 3, "E", 2)
	time.Sleep(1 * time.Second)

	// Add another ship
	fmt.Println("\n=== Adding ship 'Voyager' ===")
	protocol.AddShip(conn, "Voyager", 7, "V", 1)
	time.Sleep(2 * time.Second)

	// Fire laser
	fmt.Println("\n=== Firing laser from Explorer ===")
	protocol.FireLaser(conn, "Explorer")
	time.Sleep(2 * time.Second)

	// Change row
	fmt.Println("\n=== Moving Explorer to row 6 ===")
	protocol.ChangeRow(conn, "Explorer", 6)
	time.Sleep(1 * time.Second)

	// Poll positions
	fmt.Println("\n=== Polling all ship positions ===")
	protocol.PollPositions(conn)
	time.Sleep(1 * time.Second)

	// Fire from second ship
	fmt.Println("\n=== Firing laser from Voyager ===")
	protocol.FireLaser(conn, "Voyager")

	// Keep running to see events
	fmt.Println("\n=== Monitoring events (press Ctrl+C to exit) ===")
	go printEvents(eventChan)
	select {}
}

func printEvents(eventChan chan *protocol.ShipEvent) {
	for event := range eventChan {
		eventName := event.EventType.String()
		fmt.Printf("\n[EVENT] %s - Ship: %s\n", eventName, event.ShipId)
		fmt.Printf("  Position: Row %d, Col %d\n", event.Row, event.Column)
		fmt.Printf("  Health: %d/3\n", event.Health)
		fmt.Printf("  Distance to finish: %d\n", event.DistanceToFinish)
		fmt.Printf("  Distance to nearest asteroid: %d\n", event.DistanceToClosestAsteroid)
	}
}

func printPollResponse(pollChan chan *protocol.PollResponse) {
	for response := range pollChan {
		fmt.Printf("\n[POLL RESPONSE] Total ships: %d\n", len(response.Ships))
		for _, ship := range response.Ships {
			fmt.Printf("  Ship %s: Row %d, Col %d, Health %d/3, Finish: %d, Asteroid: %d\n",
				ship.ShipId, ship.Row, ship.Column, ship.Health,
				ship.DistanceToFinish, ship.DistanceToClosestAsteroid)
		}
	}
}
