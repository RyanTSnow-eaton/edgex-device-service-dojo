# Spaceship Game Protocol Specification

## Overview

The Spaceship Game Protocol is a UDP-based communication protocol for controlling spaceships in a simple side-scrolling game. Ships move automatically from left to right across a 100-column field, avoiding asteroids and attempting to reach the finish line.

The protocol simply exchanges encoded protobuf messages over a UDP connection.  The protocol buffers are defined in `game.proto`.

## Game Rules

- **Field Dimensions**: 100 columns × 10 rows
- **Ship Starting Position**: Column 0
- **Ship Health**: 3 hit points
- **Speed Options**: 1 (slow), 2 (medium), or 3 (fast)
- Ships move automatically based on their speed
- Hitting an asteroid reduces health by 1
- Ship is destroyed at 0 health

## Message Flow

```
Client                          Server
  |                               |
  |------ AddShip Request ------->|
  |<------ Ship Event (MOVED) ----|
  |                               |
  |------ Poll Request ---------->|
  |<------ Poll Response ---------|
  |                               |
  |------ Fire Command ---------->|
  |<------ Ship Event (FIRED) ----|
  |                               |
  |        (automatic updates)    |
  |<------ Ship Event (MOVED) ----|
  |<------ Ship Event (HIT) ------|
```

## Client Messages

All client messages are sent as UDP packets containing a serialized `ClientMessage` protobuf.

### 1. Add Ship

Registers a new ship in the game.

**Fields:**
- `ship_id` (string): Unique identifier for the ship
- `row` (int32): Starting row (1-10)
- `shape` (string): Single character to display (e.g., "X", "A", "V")
- `speed` (int32): Movement speed (1, 2, or 3)

**Example:**
```
AddShipRequest {
  ship_id: "Explorer"
  row: 5
  shape: "E"
  speed: 2
}
```

### 2. Fire Laser

Commands a ship to fire its laser, destroying asteroid in front of it.

**Fields:**
- `ship_id` (string): ID of the ship firing

**Example:**
```
FireCommand {
  ship_id: "Explorer"
}
```

### 3. Change Row

Moves a ship to a different row.

**Fields:**
- `ship_id` (string): ID of the ship to move
- `new_row` (int32): Target row (1-10)

**Example:**
```
ChangeRowCommand {
  ship_id: "Explorer"
  new_row: 3
}
```

### 4. Poll Positions

Requests current state of all ships.

**Fields:** None (empty request)

**Example:**
```
PollRequest {}
```

## Server Messages

All server messages are sent as UDP packets containing a serialized `ServerMessage` protobuf.

### 1. Ship Event

Notifies clients about ship state changes.

**Event Types:**
- `MOVED` - Ship advanced forward
- `HIT_ASTEROID` - Ship collided with asteroid
- `DESTROYED` - Ship ran out of health
- `REACHED_FINISH` - Ship completed the course
- `FIRED_LASER` - Ship fired its laser
- `CHANGED_ROW` - Ship moved to new row

**Fields:**
- `event_type` (EventType enum)
- `ship_id` (string)
- `row` (int32): Current row position
- `column` (int32): Current column position
- `health` (int32): Remaining hit points (0-3)
- `distance_to_finish` (int32): Columns until finish line
- `distance_to_closest_asteroid` (int32): Distance to next obstacle

**Example:**
```
ShipEvent {
  event_type: MOVED
  ship_id: "Explorer"
  row: 5
  column: 23
  health: 3
  distance_to_finish: 77
  distance_to_closest_asteroid: 15
}
```

### 2. Poll Response

Returns current state of all active ships.

**Fields:**
- `ships` (repeated ShipPosition): List of all ships

**ShipPosition Fields:**
- `ship_id` (string)
- `row` (int32)
- `column` (int32)
- `health` (int32)
- `distance_to_finish` (int32)
- `distance_to_closest_asteroid` (int32)

**Example:**
```
PollResponse {
  ships: [
    {
      ship_id: "Explorer"
      row: 5
      column: 23
      health: 3
      distance_to_finish: 77
      distance_to_closest_asteroid: 15
    },
    {
      ship_id: "Voyager"
      row: 7
      column: 18
      health: 2
      distance_to_finish: 82
      distance_to_closest_asteroid: 8
    }
  ]
}
```

## Communication Pattern

### Connecting to Server

1. Client establishes UDP connection to `server_address:8888`
2. No handshake required - server automatically registers clients on first message
3. Server will reply back on same source port used to establisht the UDP connection to the server.

### Sending Commands

1. Client creates appropriate `ClientMessage` protobuf message for their desired action.
2. Encode and send to the server on the established UDP connection to the server address and port.
3. If a reply is expected, it will return again on sthe same UDP connection.

### Receiving Updates

1. Listen for UDP packets from server using the same source port used to orginally establish the connection.
2. All data received from server will come in as an encoded `ServerMessage` message to be decoded.

### Event Broadcasting

- Server automatically broadcasts `ShipEvent` messages to all connected clients
- Events are triggered by:
  - Ship movement (every ~100ms based on speed)
  - Client commands (fire, change row)
  - Collisions with asteroids
  - Reaching finish line

### Polling State
- Client can request current game state anytime by sending a `PollRequest` message.
- The server will reply with an encoded `PollResponse` message on the same UDP connection, which will include the information for all registered ships.

## Example Workflow

1. **Client connects and adds ship:**
   ```
   Client → Server: AddShip(id="Explorer", row=5, shape="E", speed=2)
   Server → Client: ShipEvent(MOVED, Explorer at (5, 0))
   ```

2. **Server broadcasts automatic movement:**
   ```
   (every 500ms for speed=2)
   Server → All Clients: ShipEvent(MOVED, Explorer at (5, 1))
   Server → All Clients: ShipEvent(MOVED, Explorer at (5, 2))
   ```

3. **Client fires laser:**
   ```
   Client → Server: FireCommand(ship_id="Explorer")
   Server → All Clients: ShipEvent(FIRED_LASER, Explorer)
   ```

4. **Ship hits asteroid:**
   ```
   Server → All Clients: ShipEvent(HIT_ASTEROID, Explorer, health=2)
   ```

5. **Client polls for state:**
   ```
   Client → Server: PollRequest()
   Server → Client: PollResponse([Explorer: row=5, col=45, health=2])
   ```

## Notes
- Invalid row numbers (< 1 or > 10) are silently ignored
- Invalid speed values (< 1 or > 3) are silently ignored
- Commands for non-existent ships are silently ignored