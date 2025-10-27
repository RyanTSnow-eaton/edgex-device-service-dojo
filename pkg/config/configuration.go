package config

// Example structured custom configuration types. Must be wrapped with an outer struct with
// single element that matches the top level custom configuration element in your configuration.yaml file,
// 'SimpleCustom' in this example.
type ServiceConfig struct {
	ShipCustom ShipCustomConfig
}

// SimpleCustomConfig is example of service's custom structured configuration that is specified in the service's
// configuration.yaml file and Configuration Provider (aka Consul), if enabled.
type ShipCustomConfig struct {
	ShipServerAddress  string
	ShipServerPort     int64
	ProfilePerformance bool
	AllowedShapes      []string
	Writable           ShipWritable
}

// SimpleWritable defines the service's custom configuration writable section, i.e. can be updated from Consul
type ShipWritable struct {
	MaxShips int64
}

// UpdateFromRaw updates the service's full configuration from raw data received from
// the Service Provider.
func (sw *ServiceConfig) UpdateFromRaw(rawConfig interface{}) bool {
	configuration, ok := rawConfig.(*ServiceConfig)
	if !ok {
		return false //errors.New("unable to cast raw config to type 'ServiceConfig'")
	}

	*sw = *configuration

	return true
}

// Validate ensures your custom configuration has proper values.
// Example of validating the sample custom configuration
func (scc *ShipCustomConfig) Validate() error {
	return nil
}
