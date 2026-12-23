package sender

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Scrin/ruuvi-go-gateway/config"
	"github.com/rigado/ble"
	log "github.com/sirupsen/logrus"
)

type httpMessage struct {
	Data httpMessageData `json:"data"`
}

type httpMessageData struct {
	Coordinates string                    `json:"coordinates"`
	Timestamp   string                    `json:"timestamp"`
	Nonce       string                    `json:"nonce"`
	GwMac       string                    `json:"gw_mac"`
	Tags        map[string]httpMessageTag `json:"tags"`
}

type httpMessageTag struct {
	Rssi      int    `json:"rssi"`
	Timestamp int64  `json:"timestamp"`
	Data      string `json:"data"`
}

var lock sync.Mutex
var tags map[string]httpMessageTag = make(map[string]httpMessageTag)
var jsonMarshal = json.Marshal
var newRequest = http.NewRequest
var readAll = io.ReadAll

func SetupHTTP(conf config.HTTP, gwMac string) func() {
	ctx, cancel := context.WithCancel(context.Background())
	done := startHTTP(ctx, conf, gwMac)
	return func() {
		cancel()
		<-done
	}
}

func startHTTP(ctx context.Context, conf config.HTTP, gwMac string) <-chan struct{} {
	log.WithFields(log.Fields{
		"url":      conf.URL,
		"interval": conf.Interval,
	}).Info("Starting HTTP")

	httpClient := &http.Client{
		Timeout: conf.Interval,
	}
	marshal := jsonMarshal
	makeRequest := newRequest
	readResponse := readAll
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(conf.Interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				sendHTTPBatch(ctx, conf, gwMac, httpClient, marshal, makeRequest, readResponse)
			}
		}
	}()
	return done
}

func sendHTTPBatch(
	ctx context.Context,
	conf config.HTTP,
	gwMac string,
	client *http.Client,
	marshal func(interface{}) ([]byte, error),
	makeRequest func(string, string, io.Reader) (*http.Request, error),
	readResponse func(io.Reader) ([]byte, error),
) {
	msg := httpMessage{Data: httpMessageData{
		Coordinates: "",
		Timestamp:   fmt.Sprint(time.Now().Unix()),
		Nonce:       "",
		GwMac:       gwMac,
		Tags:        tags,
	}}
	lock.Lock()
	data, err := marshal(msg)
	lock.Unlock()
	if err != nil {
		log.WithError(err).Error("Failed to serialize data")
		return
	}
	req, err := makeRequest("POST", conf.URL, strings.NewReader(string(data)))
	if err != nil {
		log.WithError(err).Error("Failed create a POST request")
		return
	}
	req = req.WithContext(ctx)
	if conf.Username != "" {
		req.SetBasicAuth(conf.Username, conf.Password)
	}

	resp, err := client.Do(req)
	if err != nil {
		log.WithError(err).Error("Failed POST data")
		return
	}
	readResponse(resp.Body)
	resp.Body.Close()
}

func SendHTTP(conf config.HTTP, adv ble.Advertisement) {
	mac := strings.ToUpper(adv.Addr().String())
	data := adv.ManufacturerData()
	flags := []byte{0x00} // the actual advertisement flags don't seem to be available, so just use zero
	tag := httpMessageTag{
		Rssi:      adv.RSSI(),
		Timestamp: time.Now().Unix(),
		Data:      fmt.Sprintf("0201%X%XFF%X", flags, len(data)+1, data),
	}
	lock.Lock()
	tags[mac] = tag
	lock.Unlock()
}
