package main

import (
	"edgex-device-service-dojo/pkg/driver"

	"github.com/edgexfoundry/device-sdk-go/v4"
	"github.com/edgexfoundry/device-sdk-go/v4/pkg/startup"
)

const (
	serviceName string = "device-ship"
)

func main() {
	sd := driver.ShipDriver{}
	startup.Bootstrap(serviceName, device.Version, &sd)
}
