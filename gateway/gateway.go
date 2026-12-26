package gateway

import (
	"context"
	"fmt"
	"strings"

	"github.com/Scrin/ruuvi-go-gateway/config"
	"github.com/Scrin/ruuvi-go-gateway/sender"
	"github.com/rigado/ble"
	"github.com/rigado/ble/examples/lib/dev"
	"github.com/rigado/ble/linux/hci/cmd"
	log "github.com/sirupsen/logrus"
)

var setupMQTT = sender.SetupMQTT
var setupHTTP = sender.SetupHTTP
var sendMQTT = sender.SendMQTT
var sendHTTP = sender.SendHTTP
var newDevice = dev.NewDevice
var setDefaultDevice = ble.SetDefaultDevice
var scan = ble.Scan

func Run(config config.Config) error {
	gwMac := config.GwMac
	if gwMac == "" {
		gwMac = "00:00:00:00:00:00"
	}
	useMQTT := false
	useHTTP := false
	if config.MQTT != nil && (config.MQTT.Enabled == nil || *config.MQTT.Enabled) {
		setupMQTT(*config.MQTT)
		useMQTT = true
	}
	if config.HTTP != nil && (config.HTTP.Enabled == nil || *config.HTTP.Enabled) {
		stopHTTP := setupHTTP(*config.HTTP, gwMac)
		defer stopHTTP()
		useHTTP = true
	}
	if !useMQTT && !useHTTP {
		return fmt.Errorf("neither MQTT nor HTTP is configured, check the config")
	}

	device, err := newDevice("default",
		ble.OptDeviceID(config.HciIndex),
		ble.OptScanParams(cmd.LESetScanParameters{
			LEScanType:     0, // passive scan
			LEScanInterval: 0x10,
			LEScanWindow:   0x10,
		}))
	if err != nil {
		log.WithError(err).WithFields(log.Fields{
			"hci_index": config.HciIndex,
		}).Error("Can't setup bluetooth device")
		return fmt.Errorf("can't setup bluetooth device: %w", err)
	}
	setDefaultDevice(device)
	advHandler := func(adv ble.Advertisement) {
		data := adv.ManufacturerData()
		if len(data) > 2 {
			isRuuvi := data[0] == 0x99 && data[1] == 0x04 // ruuvi company identifier
			log.WithFields(log.Fields{
				"mac":      strings.ToUpper(adv.Addr().String()),
				"rssi":     adv.RSSI(),
				"is_ruuvi": isRuuvi,
				"data":     fmt.Sprintf("%X", data),
			}).Trace("Received data from BLE adapter")
			if config.AllAdvertisements || isRuuvi {
				if useMQTT {
					sendMQTT(*config.MQTT, adv, gwMac)
				}
				if useHTTP {
					sendHTTP(*config.HTTP, adv)
				}
			}
		}
	}

	err = scan(context.Background(), true, advHandler, nil)
	if err != nil {
		log.WithError(err).Error("Failed to scan")
		return err
	}
	return nil
}
