package gateway

import (
	"context"
	"errors"
	"testing"

	"github.com/Scrin/ruuvi-go-gateway/config"
	"github.com/rigado/ble"
)

type gatewayAddr string

func (a gatewayAddr) String() string { return string(a) }
func (a gatewayAddr) Bytes() []byte  { return nil }

type gatewayAdvertisement struct {
	addr ble.Addr
	data []byte
	rssi int
}

func (a gatewayAdvertisement) LocalName() string                      { return "" }
func (a gatewayAdvertisement) ManufacturerData() []byte               { return a.data }
func (a gatewayAdvertisement) ServiceData() []ble.ServiceData         { return nil }
func (a gatewayAdvertisement) Services() []ble.UUID                   { return nil }
func (a gatewayAdvertisement) OverflowService() []ble.UUID            { return nil }
func (a gatewayAdvertisement) TxPowerLevel() int                      { return 0 }
func (a gatewayAdvertisement) Connectable() bool                      { return false }
func (a gatewayAdvertisement) SolicitedService() []ble.UUID           { return nil }
func (a gatewayAdvertisement) RSSI() int                              { return a.rssi }
func (a gatewayAdvertisement) Addr() ble.Addr                         { return a.addr }
func (a gatewayAdvertisement) AddrType() uint8                        { return 0 }
func (a gatewayAdvertisement) Timestamp() int64                       { return 0 }
func (a gatewayAdvertisement) ToMap() (map[string]interface{}, error) { return nil, nil }
func (a gatewayAdvertisement) Data() []byte                           { return nil }
func (a gatewayAdvertisement) SrData() []byte                         { return nil }

type gatewayDevice struct{}

func (*gatewayDevice) AddService(*ble.Service) error                      { return nil }
func (*gatewayDevice) RemoveAllServices() error                           { return nil }
func (*gatewayDevice) SetServices([]*ble.Service) error                   { return nil }
func (*gatewayDevice) Stop() error                                        { return nil }
func (*gatewayDevice) Advertise(context.Context, ble.Advertisement) error { return nil }
func (*gatewayDevice) AdvertiseNameAndServices(context.Context, string, ...ble.UUID) error {
	return nil
}
func (*gatewayDevice) AdvertiseMfgData(context.Context, uint16, []byte) error       { return nil }
func (*gatewayDevice) AdvertiseServiceData16(context.Context, uint16, []byte) error { return nil }
func (*gatewayDevice) AdvertiseIBeaconData(context.Context, []byte) error           { return nil }
func (*gatewayDevice) AdvertiseIBeacon(context.Context, ble.UUID, uint16, uint16, int8) error {
	return nil
}
func (*gatewayDevice) AdvertiseRaw([]byte, []byte, ble.AdvertisingParameters) error { return nil }
func (*gatewayDevice) StopAdvertising() error                                       { return nil }
func (*gatewayDevice) Scan(context.Context, bool, ble.AdvHandler) error             { return nil }
func (*gatewayDevice) NonblockingScan(bool, ble.AdvHandler) error                   { return nil }
func (*gatewayDevice) StopScan() error                                              { return nil }
func (*gatewayDevice) Dial(context.Context, ble.Addr) (ble.Client, error)           { return nil, nil }
func (*gatewayDevice) Address() ble.Addr                                            { return gatewayAddr("00:00:00:00:00:00") }
func (*gatewayDevice) SendVendorSpecificCommand(uint16, uint8, interface{}) error   { return nil }

func TestRunNoSender(t *testing.T) {
	if err := Run(config.Config{}); err == nil {
		t.Fatal("expected no sender error")
	}
}

func TestRunDeviceError(t *testing.T) {
	oldNew := newDevice
	oldSetup := setupMQTT
	t.Cleanup(func() { newDevice = oldNew; setupMQTT = oldSetup })
	enabled := true
	setupMQTT = func(config.MQTT) {}
	newDevice = func(string, ...ble.Option) (ble.Device, error) {
		return nil, errors.New("device failed")
	}
	err := Run(config.Config{MQTT: &config.MQTT{Enabled: &enabled}})
	if err == nil {
		t.Fatal("expected device error")
	}
}

func TestRunSuccessAndAdvertisementBranches(t *testing.T) {
	oldSetupMQTT, oldSetupHTTP := setupMQTT, setupHTTP
	oldSendMQTT, oldSendHTTP := sendMQTT, sendHTTP
	oldNew, oldSet, oldScan := newDevice, setDefaultDevice, scan
	t.Cleanup(func() {
		setupMQTT, setupHTTP = oldSetupMQTT, oldSetupHTTP
		sendMQTT, sendHTTP = oldSendMQTT, oldSendHTTP
		newDevice, setDefaultDevice, scan = oldNew, oldSet, oldScan
	})

	mqttSetupCalls, httpSetupCalls := 0, 0
	mqttSendCalls, httpSendCalls := 0, 0
	setupMQTT = func(config.MQTT) { mqttSetupCalls++ }
	setupHTTP = func(config.HTTP, string) func() {
		httpSetupCalls++
		return func() {}
	}
	sendMQTT = func(config.MQTT, ble.Advertisement, string) { mqttSendCalls++ }
	sendHTTP = func(config.HTTP, ble.Advertisement) { httpSendCalls++ }
	newDevice = func(string, ...ble.Option) (ble.Device, error) { return &gatewayDevice{}, nil }
	setDefaultDevice = func(ble.Device) {}

	enabled := true
	disabled := false
	scan = func(_ context.Context, _ bool, handler ble.AdvHandler, _ ble.AdvFilter) error {
		handler(gatewayAdvertisement{addr: gatewayAddr("AA:BB"), data: []byte{0x99, 0x04, 0x05}, rssi: -20})
		handler(gatewayAdvertisement{addr: gatewayAddr("CC:DD"), data: []byte{0x01, 0x02}, rssi: -30})
		handler(gatewayAdvertisement{addr: gatewayAddr("EE:FF"), data: []byte{0x01}, rssi: -40})
		return nil
	}
	err := Run(config.Config{
		GwMac:             "GW",
		MQTT:              &config.MQTT{Enabled: &enabled},
		HTTP:              &config.HTTP{Enabled: &enabled},
		AllAdvertisements: false,
		HciIndex:          1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if mqttSetupCalls != 1 || httpSetupCalls != 1 || mqttSendCalls != 1 || httpSendCalls != 1 {
		t.Fatalf("unexpected calls mqttSetup=%d httpSetup=%d mqttSend=%d httpSend=%d",
			mqttSetupCalls, httpSetupCalls, mqttSendCalls, httpSendCalls)
	}

	mqttSendCalls, httpSendCalls = 0, 0
	scan = func(_ context.Context, _ bool, handler ble.AdvHandler, _ ble.AdvFilter) error {
		handler(gatewayAdvertisement{addr: gatewayAddr("AA:BB"), data: []byte{0x01, 0x02, 0x03}, rssi: -20})
		return nil
	}
	err = Run(config.Config{
		MQTT:              &config.MQTT{Enabled: &disabled},
		HTTP:              &config.HTTP{Enabled: &enabled},
		AllAdvertisements: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if httpSendCalls != 1 || mqttSendCalls != 0 {
		t.Fatalf("unexpected all-advertisement sends mqtt=%d http=%d", mqttSendCalls, httpSendCalls)
	}
}

func TestRunScanError(t *testing.T) {
	oldNew, oldSet, oldScan := newDevice, setDefaultDevice, scan
	oldSetup := setupMQTT
	t.Cleanup(func() { newDevice, setDefaultDevice, scan = oldNew, oldSet, oldScan; setupMQTT = oldSetup })
	enabled := true
	setupMQTT = func(config.MQTT) {}
	newDevice = func(string, ...ble.Option) (ble.Device, error) { return &gatewayDevice{}, nil }
	setDefaultDevice = func(ble.Device) {}
	scan = func(context.Context, bool, ble.AdvHandler, ble.AdvFilter) error {
		return errors.New("scan failed")
	}
	err := Run(config.Config{MQTT: &config.MQTT{Enabled: &enabled}})
	if err == nil {
		t.Fatal("expected scan error")
	}
}
