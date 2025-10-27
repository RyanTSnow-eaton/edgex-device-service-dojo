package driver

import (
	"edgex-device-service-dojo/pkg/config"
	shipMock "edgex-device-service-dojo/pkg/mocks"
	"errors"
	"testing"

	sdkMocks "github.com/edgexfoundry/device-sdk-go/v4/pkg/interfaces/mocks"
	sdkModels "github.com/edgexfoundry/device-sdk-go/v4/pkg/models"
	"github.com/edgexfoundry/go-mod-core-contracts/v4/clients/logger"
	"github.com/edgexfoundry/go-mod-core-contracts/v4/models"
	"github.com/stretchr/testify/mock"
)

func setupServiceMock(t *testing.T, serviceConfig config.ServiceConfig) *ShipDriver {
	t.Helper()

	mockSdk := new(sdkMocks.DeviceServiceSDK)
	mockLogger := logger.NewMockClient()

	mockSdk.On("LoggingClient", mock.Anything).Return(mockLogger)
	mockSdk.On("AsyncValuesChannel").Return(make(chan *sdkModels.AsyncValues))
	mockSdk.On("DiscoveredDeviceChannel").Return(make(chan []sdkModels.DiscoveredDevice))
	mockSdk.On("ListenForCustomConfigChanges", mock.Anything, mock.Anything, mock.Anything).Return(nil)

	mockSdk.On("LoadCustomConfig", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		configPtr := args.Get(0).(*config.ServiceConfig)
		*configPtr = serviceConfig
	}).Return(nil)

	mockService := &ShipDriver{
		shipCache: make(map[string]Ship),
	}

	mockService.Initialize(mockSdk)
	mockService.serverConnection = shipMock.NewMockShipServerConn()

	return mockService
}

func TestValidateDevice(t *testing.T) {
	tests := []struct {
		name        string
		wantErr     bool
		device      models.Device
		expectedErr error
	}{
		{
			name:    "test missing ship protocol",
			wantErr: true,
			device: models.Device{
				Name: "test-ship-1",
			},
			expectedErr: errors.New("missing 'ship' protocol information"),
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name,
			func(t *testing.T) {
				mockService := setupServiceMock(t, config.ServiceConfig{
					ShipCustom: config.ShipCustomConfig{
						Writable: config.ShipWritable{
							MaxShips: 4,
						},
						AllowedShapes: []string{">", "H", ")"},
					},
				})

				err := mockService.ValidateDevice(tt.device)

				if tt.wantErr {
					if err == nil {
						t.Error("validate device failed to validate an invalid device expected error got nil")
					}
					if err.Error() != tt.expectedErr.Error() {
						t.Errorf("did not get expected error, wanted %s, got %s", tt.expectedErr, err)
					}
				} else if err != nil {
					t.Errorf("validate device failed to validate a valid device %s", err.Error())
				}
			},
		)
	}
}

func TestAddDevice(t *testing.T) {
	tests := []struct {
		name        string
		wantErr     bool
		device      models.Device
		expectedErr error
	}{
		{
			name:    "test missing ship protocol",
			wantErr: true,
			device: models.Device{
				Name: "test-ship-1",
				Protocols: map[string]models.ProtocolProperties{
					"ship": {
						"startingRow": 5,
						"id":          "test-ship",
						"speed":       1,
						"shape":       "H",
					},
				},
			},
			expectedErr: errors.New("missing 'ship' protocol information"),
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name,
			func(t *testing.T) {
				mockService := setupServiceMock(t, config.ServiceConfig{
					ShipCustom: config.ShipCustomConfig{
						Writable: config.ShipWritable{
							MaxShips: 4,
						},
						AllowedShapes: []string{">", "H", ")"},
					},
				})

				shipId := tt.device.Protocols["ship"]["id"].(string)

				mockService.AddDevice(tt.device.Name, tt.device.Protocols, tt.device.AdminState)

				mockConnection := mockService.serverConnection.(*shipMock.MockShipServerConn)

				if tt.wantErr {
				} else {
					// Check that our mock connection actually got our ship request
					ship, ok := mockConnection.GetShip(shipId)
					if !ok {
						t.Error("ship was not added at all")
					}

					if ship.Row != tt.device.Protocols["ship"]["startingRow"] {
						t.Error("ship starting row not correct for newly added ship")
					}
				}
			},
		)
	}
}
