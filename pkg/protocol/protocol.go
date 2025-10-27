package protocol

import (
	"fmt"
	"log"
	"net"
	"time"

	"google.golang.org/protobuf/proto"
)

func AddShip(conn net.Conn, id string, row int, shape string, speed int) {
	msg := &ClientMessage{
		Message: &ClientMessage_AddShip{
			AddShip: &AddShipRequest{
				ShipId: id,
				Row:    int32(row),
				Shape:  shape,
				Speed:  int32(speed),
			},
		},
	}
	sendMessage(conn, msg)
	fmt.Printf("Added ship: %s at row %d, speed %d, shape '%s'\n", id, row, speed, shape)
}

func FireLaser(conn net.Conn, shipID string) {
	msg := &ClientMessage{
		Message: &ClientMessage_Fire{
			Fire: &FireCommand{
				ShipId: shipID,
			},
		},
	}
	sendMessage(conn, msg)
	fmt.Printf("Fired laser from ship: %s\n", shipID)
}

func ChangeRow(conn net.Conn, shipID string, newRow int) {
	msg := &ClientMessage{
		Message: &ClientMessage_ChangeRow{
			ChangeRow: &ChangeRowCommand{
				ShipId: shipID,
				NewRow: int32(newRow),
			},
		},
	}
	sendMessage(conn, msg)
	fmt.Printf("Changed ship %s to row: %d\n", shipID, newRow)
}

func PollPositions(conn net.Conn) {
	msg := &ClientMessage{
		Message: &ClientMessage_Poll{
			Poll: &PollRequest{},
		},
	}
	sendMessage(conn, msg)
}

func sendMessage(conn net.Conn, msg *ClientMessage) {
	data, err := proto.Marshal(msg)
	if err != nil {
		log.Printf("Failed to marshal: %v", err)
		return
	}
	conn.Write(data)
}

func ListenForEvents(conn net.Conn, shipEventChan chan *ShipEvent, pollReplyChan chan *PollResponse) {
	buf := make([]byte, 4096)
	for {
		conn.SetReadDeadline(time.Now().Add(10 * time.Second))
		n, err := conn.Read(buf)
		if err != nil {
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				continue
			}
			log.Printf("Read error: %v", err)
			return
		}

		var serverMsg ServerMessage
		if err := proto.Unmarshal(buf[:n], &serverMsg); err != nil {
			log.Printf("Failed to unmarshal: %v", err)
			continue
		}

		switch msg := serverMsg.Message.(type) {
		case *ServerMessage_Event:
			shipEventChan <- msg.Event
		case *ServerMessage_PollResponse:
			pollReplyChan <- msg.PollResponse
		}
	}
}
