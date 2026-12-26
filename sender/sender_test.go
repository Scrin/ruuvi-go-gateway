package sender

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Scrin/ruuvi-go-gateway/config"
	"github.com/eclipse/paho.mqtt.golang"
	"github.com/rigado/ble"
)

type mockAddr struct{ value string }

func (a mockAddr) String() string { return a.value }
func (a mockAddr) Bytes() []byte  { return nil }

type mockAdvertisement struct {
	addr ble.Addr
	data []byte
	rssi int
}

func (a mockAdvertisement) LocalName() string                      { return "" }
func (a mockAdvertisement) ManufacturerData() []byte               { return a.data }
func (a mockAdvertisement) ServiceData() []ble.ServiceData         { return nil }
func (a mockAdvertisement) Services() []ble.UUID                   { return nil }
func (a mockAdvertisement) OverflowService() []ble.UUID            { return nil }
func (a mockAdvertisement) TxPowerLevel() int                      { return 0 }
func (a mockAdvertisement) Connectable() bool                      { return false }
func (a mockAdvertisement) SolicitedService() []ble.UUID           { return nil }
func (a mockAdvertisement) RSSI() int                              { return a.rssi }
func (a mockAdvertisement) Addr() ble.Addr                         { return a.addr }
func (a mockAdvertisement) AddrType() uint8                        { return 0 }
func (a mockAdvertisement) Timestamp() int64                       { return 0 }
func (a mockAdvertisement) ToMap() (map[string]interface{}, error) { return nil, nil }
func (a mockAdvertisement) Data() []byte                           { return nil }
func (a mockAdvertisement) SrData() []byte                         { return nil }

type mockMQTTToken struct{ err error }

func (t mockMQTTToken) Wait() bool                     { return true }
func (t mockMQTTToken) WaitTimeout(time.Duration) bool { return true }
func (t mockMQTTToken) Done() <-chan struct{} {
	done := make(chan struct{})
	close(done)
	return done
}
func (t mockMQTTToken) Error() error { return t.err }

type mockMQTTClient struct {
	connectErr error
	publishes  []string
}

func (c *mockMQTTClient) Connect() mqtt.Token {
	return mockMQTTToken{err: c.connectErr}
}
func (c *mockMQTTClient) Publish(topic string, _ byte, _ bool, _ interface{}) mqtt.Token {
	c.publishes = append(c.publishes, topic)
	return mockMQTTToken{}
}

func TestSetupMQTTAndSend(t *testing.T) {
	oldClient := client
	oldNew := newMQTTClient
	oldMarshal := mqttJSONMarshal
	t.Cleanup(func() { client = oldClient; newMQTTClient = oldNew; mqttJSONMarshal = oldMarshal })

	_ = newMQTTClient(mqtt.NewClientOptions())

	mockClient := &mockMQTTClient{}
	newMQTTClient = func(*mqtt.ClientOptions) mqttClient { return mockClient }

	disabledTopic := ""
	SetupMQTT(config.MQTT{
		BrokerAddress: "broker",
		BrokerPort:    1883,
		ClientID:      "",
		TopicPrefix:   "ruuvi",
		LWTTopic:      &disabledTopic,
	})
	if len(mockClient.publishes) != 0 {
		t.Fatalf("disabled LWT published: %v", mockClient.publishes)
	}

	offlinePayload := "offline"
	customLWT := "status/custom"
	SetupMQTT(config.MQTT{
		BrokerUrl:         "tcp://broker:1883",
		TopicPrefix:       "ruuvi",
		LWTTopic:          &customLWT,
		LWTOnlinePayload:  "",
		LWTOfflinePayload: offlinePayload,
	})
	if len(mockClient.publishes) != 1 {
		t.Fatalf("expected one online publish, got %d", len(mockClient.publishes))
	}

	SendMQTT(config.MQTT{TopicPrefix: "ruuvi"}, mockAdvertisement{
		addr: mockAddr{"aa:bb:cc:dd:ee:ff"},
		data: []byte{0x99, 0x04, 0x05},
		rssi: -42,
	}, "11:22:33:44:55:66")
	if len(mockClient.publishes) != 2 {
		t.Fatalf("expected advertisement publish, got %d", len(mockClient.publishes))
	}

	mqttJSONMarshal = func(interface{}) ([]byte, error) {
		return nil, errors.New("marshal failed")
	}
	SendMQTT(config.MQTT{TopicPrefix: "ruuvi"}, mockAdvertisement{
		addr: mockAddr{"11:22:33:44:55:66"},
		data: []byte{0x99, 0x04},
	}, "11:22")
}

func TestSetupMQTTConnectError(t *testing.T) {
	oldNew := newMQTTClient
	t.Cleanup(func() { newMQTTClient = oldNew })

	newMQTTClient = func(*mqtt.ClientOptions) mqttClient {
		return &mockMQTTClient{connectErr: errors.New("connect failed")}
	}
	defer func() {
		if recover() == nil {
			t.Fatal("expected connect panic")
		}
	}()
	SetupMQTT(config.MQTT{})
}

func TestSetupHTTPAndSend(t *testing.T) {
	requestReceived := make(chan *http.Request, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(strings.NewReader(string(body)))
		select {
		case requestReceived <- r:
		default:
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	stop := SetupHTTP(config.HTTP{
		URL:      server.URL,
		Interval: 100 * time.Millisecond,
		Username: "user",
		Password: "pass",
	}, "11:22")
	defer stop()

	SendHTTP(config.HTTP{}, mockAdvertisement{
		addr: mockAddr{"aa:bb:cc:dd:ee:ff"},
		data: []byte{0x99, 0x04},
		rssi: -30,
	})

	lock.Lock()
	tag, ok := tags["AA:BB:CC:DD:EE:FF"]
	lock.Unlock()
	if !ok || tag.Rssi != -30 {
		t.Fatalf("unexpected tags: %+v", tags)
	}
	select {
	case req := <-requestReceived:
		username, password, ok := req.BasicAuth()
		if req.Method != http.MethodPost || !ok || username != "user" || password != "pass" {
			t.Fatalf("unexpected request: method=%s auth=%q/%q present=%v", req.Method, username, password, ok)
		}
		body, err := io.ReadAll(req.Body)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(body), `"gw_mac":"11:22"`) ||
			!strings.Contains(string(body), `"AA:BB:CC:DD:EE:FF"`) {
			t.Fatalf("unexpected HTTP payload: %s", body)
		}
	case <-time.After(time.Second):
		t.Fatal("HTTP batch was not sent")
	}
}

func TestHTTPErrorPaths(t *testing.T) {
	oldMarshal := jsonMarshal
	oldRequest := newRequest
	oldReadAll := readAll
	t.Cleanup(func() {
		jsonMarshal = oldMarshal
		newRequest = oldRequest
		readAll = oldReadAll
	})

	conf := config.HTTP{URL: "://bad"}
	client := &http.Client{}
	gwMac := "gw"
	jsonMarshal = func(interface{}) ([]byte, error) {
		return nil, errors.New("marshal failed")
	}
	sendHTTPBatch(context.Background(), conf, gwMac, client, jsonMarshal, newRequest, readAll)

	jsonMarshal = oldMarshal
	newRequest = func(string, string, io.Reader) (*http.Request, error) {
		return nil, errors.New("request failed")
	}
	sendHTTPBatch(context.Background(), conf, gwMac, client, jsonMarshal, newRequest, readAll)

	newRequest = oldRequest
	readAll = func(io.Reader) ([]byte, error) { return nil, errors.New("read failed") }
	transport := roundTripperFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusNoContent, Body: io.NopCloser(strings.NewReader(""))}, nil
	})
	sendHTTPBatch(context.Background(), config.HTTP{URL: "http://example.test"}, gwMac,
		&http.Client{Transport: transport}, jsonMarshal, newRequest, readAll)

	readAll = oldReadAll
	failedTransport := roundTripperFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("request failed")
	})
	sendHTTPBatch(context.Background(), config.HTTP{URL: "http://example.test"}, gwMac,
		&http.Client{Transport: failedTransport}, jsonMarshal, newRequest, readAll)
}

func TestSendHTTPBatchCancellation(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	transport := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		close(started)
		select {
		case <-req.Context().Done():
			return nil, req.Context().Err()
		case <-release:
			return nil, errors.New("released test request")
		}
	})
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		sendHTTPBatch(ctx, config.HTTP{URL: "http://example.test"}, "gw",
			&http.Client{Transport: transport}, jsonMarshal, newRequest, readAll)
	}()

	select {
	case <-started:
	case <-time.After(time.Second):
		close(release)
		<-finished
		t.Fatal("HTTP request did not start")
	}

	cancel()
	select {
	case <-finished:
	case <-time.After(time.Second):
		close(release)
		<-finished
		t.Fatal("HTTP request did not stop after cancellation")
	}
}

func TestStopHTTPCancelsInFlightRequest(t *testing.T) {
	requestReceived := make(chan struct{})
	releaseHandler := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		close(requestReceived)
		<-releaseHandler
	}))
	defer server.Close()
	defer close(releaseHandler)

	stop := SetupHTTP(config.HTTP{URL: server.URL, Interval: time.Second}, "gw")
	select {
	case <-requestReceived:
	case <-time.After(2 * time.Second):
		stop()
		t.Fatal("HTTP request was not sent")
	}

	stopped := make(chan struct{})
	go func() {
		stop()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("stopping HTTP sender waited for the request timeout")
	}
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}
