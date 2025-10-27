package driver

import (
	"errors"
	"fmt"
	"net"
	"reflect"
	"slices"
	"strconv"
	"sync"

	"github.com/edgexfoundry/go-mod-core-contracts/v4/clients/logger"
	"github.com/edgexfoundry/go-mod-core-contracts/v4/common"
	"github.com/edgexfoundry/go-mod-core-contracts/v4/dtos/requests"
	"github.com/edgexfoundry/go-mod-core-contracts/v4/models"

	"edgex-device-service-dojo/pkg/config"
	"edgex-device-service-dojo/pkg/profiling"
	"edgex-device-service-dojo/pkg/protocol"

	"github.com/edgexfoundry/device-sdk-go/v4/pkg/interfaces"
	sdkModels "github.com/edgexfoundry/device-sdk-go/v4/pkg/models"
)

type Ship struct {
	id                 string
	name               string
	row                int
	col                int
	shape              string
	speed              int
	health             int
	distanceToAsteroid int
}

type ShipDriver struct {
	// Required EdgeX structures in the device service
	sdk           interfaces.DeviceServiceSDK
	lc            logger.LoggingClient
	asyncCh       chan<- *sdkModels.AsyncValues
	serviceConfig *config.ServiceConfig

	// Related to device discovery, not used in this demonstration
	stopDiscovery   stopDiscoveryState
	stopProfileScan stopProfileScanState
	deviceCh        chan<- []sdkModels.DiscoveredDevice

	// Below are our protocol specific data structures
	serverConnection net.Conn
	shipCache        map[string]Ship
	mu               sync.Mutex // to protect our shipCache map
	pollChan         chan *protocol.PollResponse
	shipEventChan    chan *protocol.ShipEvent
}

type stopDiscoveryState struct {
	stop   bool
	locker sync.RWMutex
}

type stopProfileScanState struct {
	stop   map[string]bool
	locker sync.RWMutex
}

// Initialize performs protocol-specific initialization for the device
// service.
func (s *ShipDriver) Initialize(sdk interfaces.DeviceServiceSDK) error {

	// EdgeX SDK initialization
	s.sdk = sdk
	s.lc = sdk.LoggingClient()
	s.asyncCh = sdk.AsyncValuesChannel()
	s.deviceCh = sdk.DiscoveredDeviceChannel()
	s.serviceConfig = &config.ServiceConfig{}

	s.stopProfileScan = stopProfileScanState{stop: make(map[string]bool)}

	if err := sdk.LoadCustomConfig(s.serviceConfig, "ShipCustom"); err != nil {
		return fmt.Errorf("unable to load 'ShipCustom' custom configuration: %s", err.Error())
	}

	s.lc.Infof("Custom config is: %v", s.serviceConfig.ShipCustom)

	if err := s.serviceConfig.ShipCustom.Validate(); err != nil {
		return fmt.Errorf("'ShipCustom' custom configuration validation failed: %s", err.Error())
	}

	if err := sdk.ListenForCustomConfigChanges(
		&s.serviceConfig.ShipCustom.Writable,
		"ShipCustom/Writable", s.ProcessCustomConfigChanges); err != nil {
		return fmt.Errorf("unable to listen for changes for 'ShipCustom.Writable' custom configuration: %s", err.Error())
	}

	// Here is we start our protocol specific "initialization"
	s.lc.Info("Connecting to ship server")
	conn, err := net.Dial("udp", fmt.Sprintf("%s:%d", s.serviceConfig.ShipCustom.ShipServerAddress, s.serviceConfig.ShipCustom.ShipServerPort))

	if err != nil {
		s.lc.Errorf("Unable to connect to ship server %s:%d", s.serviceConfig.ShipCustom.ShipServerAddress, s.serviceConfig.ShipCustom.ShipServerPort)
		return fmt.Errorf("unable to connect to ship server")
	}

	s.lc.Info("Connected to ship server")

	s.serverConnection = conn

	s.pollChan = make(chan *protocol.PollResponse)
	s.shipEventChan = make(chan *protocol.ShipEvent, 10)
	s.shipCache = make(map[string]Ship)

	go protocol.ListenForEvents(s.serverConnection, s.shipEventChan, s.pollChan)
	go s.HandleShipEvents()

	return nil
}

// Start runs after the SDK has been intialized, meaning we can use SDK calls to the different services at this point.
func (s *ShipDriver) Start() error {

	ships := s.sdk.Devices()

	for _, ship := range ships {
		err := s.AddDevice(ship.Name, ship.Protocols, ship.AdminState)
		if err != nil {
			return fmt.Errorf("could not add device %s | Error: %s", ship.Name, err.Error())
		}
	}

	if s.serviceConfig.ShipCustom.ProfilePerformance {
		go profiling.MonitorMemory(s.lc)
		go profiling.StartPprofServ()
	}

	return nil
}

func (s *ShipDriver) HandleShipEvents() {
	for event := range s.shipEventChan {
		s.lc.Debugf("New Ship Event: %s", event.String())
		s.asyncCh <- s.asyncUpdate(event)
	}
}

// HandleReadCommands triggers a protocol Read operation for the specified device.
func (s *ShipDriver) HandleReadCommands(deviceName string, protocols map[string]models.ProtocolProperties, reqs []sdkModels.CommandRequest) (res []*sdkModels.CommandValue, err error) {
	s.lc.Debugf("ShipDriver.HandleReadCommands: protocols: %v resource: %v attributes: %v", protocols, reqs[0].DeviceResourceName, reqs[0].Attributes)
	s.mu.Lock()
	defer s.mu.Unlock()

	queryId := protocols["ship"]["id"].(string)
	queryShip := s.shipCache[queryId]

	res = make([]*sdkModels.CommandValue, 0)
	for _, req := range reqs {

		if req.Attributes["poll"].(bool) {
			s.PollShips()
		}

		var cv *sdkModels.CommandValue
		switch req.DeviceResourceName {
		case "row":
			cv, err = sdkModels.NewCommandValue("row", common.ValueTypeInt32, int32(queryShip.row))
			if err != nil {
				return nil, fmt.Errorf("unable to parse row for ship %s:%s", queryId, err.Error())
			}
		case "col":
			cv, err = sdkModels.NewCommandValue("col", common.ValueTypeInt32, int32(queryShip.col))
			if err != nil {
				return nil, fmt.Errorf("unable to parse col for ship %s:%s", queryId, err.Error())
			}
		case "health":
			cv, err = sdkModels.NewCommandValue("health", common.ValueTypeInt32, int32(queryShip.health))
			if err != nil {
				return nil, fmt.Errorf("unable to parse health for ship %s:%s", queryId, err.Error())
			}
		case "distanceFromAsteroid":
			cv, err = sdkModels.NewCommandValue("distanceFromAsteroid", common.ValueTypeInt32, int32(queryShip.distanceToAsteroid))
			if err != nil {
				return nil, fmt.Errorf("unable to parse distanceFromAsteroid for ship %s:%s", queryId, err.Error())
			}
		}

		res = append(res, cv)
	}
	return res, nil
}

// HandleWriteCommands passes a slice of CommandRequest struct each representing
// a ResourceOperation for a specific device resource.
// Since the commands are actuation commands, params provide parameters for the individual
// command.
func (s *ShipDriver) HandleWriteCommands(deviceName string, protocols map[string]models.ProtocolProperties, reqs []sdkModels.CommandRequest,
	params []*sdkModels.CommandValue) error {

	shipId := protocols["ship"]["id"].(string)

	for i, r := range reqs {
		s.lc.Debugf("ShipDriver.HandleWriteCommands: protocols: %v, resource: %v, parameters: %v, attributes: %v", protocols, reqs[i].DeviceResourceName, params[i], reqs[i].Attributes)
		switch r.DeviceResourceName {
		case "laser":
			fire, err := params[i].BoolValue()
			if err != nil {
				err = fmt.Errorf("ShipDriver.HandleWriteCommands; the data type of parameter should be Boolean, parameter: %s", params[0].String())
				return err
			}
			if fire {
				protocol.FireLaser(s.serverConnection, shipId)
			}
		case "row":
			newRow, err := params[i].Int32Value()
			if err != nil {
				err = fmt.Errorf("ShipDriver.HandleWriteCommands; the data type of parameter should be Int32, parameter: %s", params[i].String())
				return err
			}

			protocol.ChangeRow(s.serverConnection, shipId, int(newRow))
			s.mu.Lock()
			ship := s.shipCache[shipId]
			ship.row = int(newRow)
			s.shipCache[shipId] = ship
			s.mu.Unlock()
		}
	}

	return nil
}

// Stop the protocol-specific DS code to shutdown gracefully, or
// if the force parameter is 'true', immediately. The driver is responsible
// for closing any in-use channels, including the channel used to send async
// readings (if supported).
func (s *ShipDriver) Stop(force bool) error {
	// Then Logging Client might not be initialized
	if s.lc != nil {
		s.lc.Debugf("ShipDriver.Stop called: force=%v", force)
	}
	return nil
}

// AddDevice is a callback function that is invoked
// when a new Device associated with this Device Service is added
func (s *ShipDriver) AddDevice(deviceName string, protocols map[string]models.ProtocolProperties, adminState models.AdminState) error {

	shipId := protocols["ship"]["id"].(string)

	if _, ok := s.shipCache[shipId]; ok {
		s.lc.Warnf("shipid %s already exists, no-op call update instead", shipId)
		return nil
	}

	if len(s.shipCache) >= int(s.serviceConfig.ShipCustom.Writable.MaxShips) {
		return errors.New("max number of ships already registered")
	}

	s.lc.Infof("a new Device is added: %s", deviceName)

	speed, err := parseToInt(protocols["ship"]["speed"])
	if err != nil {
		return fmt.Errorf("could not parse speed to integer")
	}

	row, err := parseToInt(protocols["ship"]["startingRow"])
	if err != nil {
		return fmt.Errorf("could not parse starting row to integer")
	}

	newShip := Ship{
		health: 3,
		speed:  int(speed),
		shape:  protocols["ship"]["shape"].(string),
		col:    0,
		name:   deviceName,
		row:    row,
		id:     protocols["ship"]["id"].(string),
	}

	s.lc.Infof("Adding Ship!")
	protocol.AddShip(s.serverConnection, newShip.id, newShip.row, newShip.shape, newShip.speed)

	s.mu.Lock()
	defer s.mu.Unlock()

	s.shipCache[newShip.id] = newShip

	return nil
}

// UpdateDevice is a callback function that is invoked
// when a Device associated with this Device Service is updated
func (s *ShipDriver) UpdateDevice(deviceName string, protocols map[string]models.ProtocolProperties, adminState models.AdminState) error {
	s.lc.Debugf("Device %s is updated", deviceName)
	return nil
}

// RemoveDevice is a callback function that is invoked
// when a Device associated with this Device Service is removed
func (s *ShipDriver) RemoveDevice(deviceName string, protocols map[string]models.ProtocolProperties) error {
	s.lc.Debugf("Device %s is removed", deviceName)
	return nil
}

func (s *ShipDriver) ValidateDevice(device models.Device) error {

	_, ok := device.Protocols["ship"]
	if !ok {
		return errors.New("missing 'ship' protocol information")
	}

	shape, ok := device.Protocols["ship"]["shape"].(string)
	if !ok {
		return errors.New("shape must be a string")
	}

	if len(shape) > 1 {
		return errors.New("shape must be a single character")
	}

	if !slices.Contains(s.serviceConfig.ShipCustom.AllowedShapes, shape) {
		return fmt.Errorf("shape %s is not allowed, must be %s", shape, s.serviceConfig.ShipCustom.AllowedShapes)
	}

	return nil
}

func (s *ShipDriver) asyncUpdate(event *protocol.ShipEvent) *sdkModels.AsyncValues {

	s.mu.Lock()
	defer s.mu.Unlock()
	var ship Ship

	for _, cacheShip := range s.shipCache {
		// using edgex device name, not ship id, as our keys in our ship cache, need to match on the ID per protocol spec
		if cacheShip.id == event.ShipId {
			cacheShip.col = int(event.Column)
			cacheShip.health = int(event.Health)
			cacheShip.row = int(event.Row)
			cacheShip.distanceToAsteroid = int(event.DistanceToClosestAsteroid)
			ship = cacheShip
			break
		}
	}

	s.shipCache[ship.id] = ship

	updateValues := make([]*sdkModels.CommandValue, 0)
	rowUpdate, err := sdkModels.NewCommandValue("row", common.ValueTypeInt32, int32(ship.row))
	if err != nil {
		s.lc.Error("Failed to async update row")
	}
	updateValues = append(updateValues, rowUpdate)

	colUpdate, err := sdkModels.NewCommandValue("col", common.ValueTypeInt32, int32(ship.col))
	if err != nil {
		s.lc.Error("Failed to async update col")
	}
	updateValues = append(updateValues, colUpdate)

	distanceFromAsteroidUpdate, err := sdkModels.NewCommandValue("distanceFromAsteroid", common.ValueTypeInt32, int32(ship.distanceToAsteroid))
	if err != nil {
		s.lc.Error("Failed to async update distanceFromAsteroid")
	}
	updateValues = append(updateValues, distanceFromAsteroidUpdate)

	health, err := sdkModels.NewCommandValue("health", common.ValueTypeInt32, int32(ship.health))
	if err != nil {
		s.lc.Error("Failed to async update health")
	}
	updateValues = append(updateValues, health)

	asyncUpdate := &sdkModels.AsyncValues{
		DeviceName:    ship.name,
		SourceName:    "asyncUpdate",
		CommandValues: updateValues,
	}

	return asyncUpdate
}

func parseToInt(value interface{}) (int, error) {
	switch v := value.(type) {
	case int:
		return v, nil
	case int32:
		return int(v), nil
	case int64:
		return int(v), nil
	case float64:
		return int(v), nil
	case string:
		parsed, err := strconv.Atoi(v)
		if err != nil {
			return 0, fmt.Errorf("could not parse string '%s' to integer: %w", v, err)
		}
		return parsed, nil
	default:
		return 0, fmt.Errorf("unsupported type %T for integer conversion", v)
	}
}

// Polls the server and updates our local ship cache, caller expected to lock ship cache
func (s *ShipDriver) PollShips() {
	protocol.PollPositions(s.serverConnection)
	pollResp := <-s.pollChan

	s.lc.Infof("Got poll response: %s", pollResp.String())

	for _, newShipData := range pollResp.Ships {
		if updateShip, ok := s.shipCache[newShipData.ShipId]; ok {
			updateShip.health = int(newShipData.Health)
			updateShip.col = int(newShipData.Column)
			updateShip.row = int(newShipData.Row)
			updateShip.distanceToAsteroid = int(newShipData.DistanceToClosestAsteroid)
			s.shipCache[newShipData.ShipId] = updateShip
		}
	}
}

// Functions related to device discovery, unused in this demo, but needed for the protocol driver interface
func (s *ShipDriver) ProfileScan(payload requests.ProfileScanRequest) (models.DeviceProfile, error) {
	return models.DeviceProfile{}, nil
}

func (s *ShipDriver) StopDeviceDiscovery(options map[string]any) {
	s.lc.Debugf("StopDeviceDiscovery called: options=%v", options)
	s.setStopDeviceDiscovery(true)
}

func (s *ShipDriver) StopProfileScan(device string, options map[string]any) {
	s.lc.Debugf("StopProfileScan called: options=%v", options)
	s.setStopProfileScan(device, true)
}

func (s *ShipDriver) getStopDeviceDiscovery() bool {
	s.stopDiscovery.locker.RLock()
	defer s.stopDiscovery.locker.RUnlock()
	return s.stopDiscovery.stop
}

func (s *ShipDriver) setStopDeviceDiscovery(stop bool) {
	s.stopDiscovery.locker.Lock()
	defer s.stopDiscovery.locker.Unlock()
	s.stopDiscovery.stop = stop
	s.lc.Debugf("set stopDeviceDiscovery to %v", stop)
}

func (s *ShipDriver) getStopProfileScan(device string) bool {
	s.stopProfileScan.locker.RLock()
	defer s.stopProfileScan.locker.RUnlock()
	return s.stopProfileScan.stop[device]
}

func (s *ShipDriver) setStopProfileScan(device string, stop bool) {
	s.stopProfileScan.locker.Lock()
	defer s.stopProfileScan.locker.Unlock()
	s.stopProfileScan.stop[device] = stop
	s.lc.Debugf("set stopProfileScan to %v", stop)
}

// Discover triggers protocol specific device discovery, which is an asynchronous operation.
// Devices found as part of this discovery operation are written to the channel devices.
func (s *ShipDriver) Discover() error {

	// TODO - Protocol specific code that would "listen" for a new device, the following go
	// code is the glue needed to actually register the device with the device service.

	proto := make(map[string]models.ProtocolProperties)
	proto["ship"] = map[string]any{"Address": "Ship02", "Port": 301}

	device2 := sdkModels.DiscoveredDevice{
		Name:        "Ship-Device02",
		Protocols:   proto,
		Description: "found by discovery",
		Labels:      []string{"auto-discovery"},
	}

	res := []sdkModels.DiscoveredDevice{device2}
	s.deviceCh <- res
	return nil
}

// ProcessCustomConfigChanges ...
func (s *ShipDriver) ProcessCustomConfigChanges(rawWritableConfig interface{}) {
	updated, ok := rawWritableConfig.(*config.ShipWritable)
	if !ok {
		s.lc.Error("unable to process custom config updates: Can not cast raw config to type 'ShipWritable'")
		return
	}

	s.lc.Info("Received configuration updates for 'ShipCustom.Writable' section")

	previous := s.serviceConfig.ShipCustom.Writable
	s.serviceConfig.ShipCustom.Writable = *updated

	if reflect.DeepEqual(previous, *updated) {
		s.lc.Info("No changes detected")
		return
	}

	// Now check to determine what changed.
	// In this example we only have the one writable setting,
	// so the check is not really need but left here as an example.
	// Since this setting is pulled from configuration each time it is need, no extra processing is required.
	// This may not be true for all settings, such as external host connection info, which
	// may require re-establishing the connection to the external host for example.
	// if previous.DiscoverSleepDurationSecs != updated.DiscoverSleepDurationSecs {
	// 	s.lc.Infof("DiscoverSleepDurationSecs changed to: %d", updated.DiscoverSleepDurationSecs)
	// }
}
