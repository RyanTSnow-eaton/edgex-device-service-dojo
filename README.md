# EdgeX Device Service Dojo

A simple fun example of how to use the EdgeX golang based Device Service SDK

You can find the device service SDK here: https://github.com/edgexfoundry/device-sdk-go

## Useful resources:
EdgeX documentation: https://docs.edgexfoundry.org/4.0/

EdgeX core services documentation: https://docs.edgexfoundry.org/4.0/microservices/core/Ch-CoreServices/

EdgeX device services documentation: https://docs.edgexfoundry.org/4.0/microservices/device/DeviceService/

Template device service (what this code is based from): https://github.com/edgexfoundry/device-sdk-go/tree/main/example


## For debugging golang, install delve:
`go install github.com/go-delve/delve/cmd/dlv@latest`

## Start-up

To run the game server application (default's to running on `0.0.0.0:8888`, but can be changed by modifying line 267):
`go run ./cmd/server/main.go`

Once the server is running, you can run the example client via:
`go run ./cmd/client/main.go`

For the device service, first startup EdgeX:
`docker compose -f ./util/docker-compose.yml`

Then move into the `./cmd/device-ship` directory, and run the command:
`EDGEX_SECURITY_SECRET_STORE=false go run . -cp=keeper.http://localhost:59890 --registry -o -d`