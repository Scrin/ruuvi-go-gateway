package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReadConfig(t *testing.T) {
	dir := t.TempDir()
	valid := filepath.Join(dir, "config.yml")
	if err := os.WriteFile(valid, []byte(`
gw_mac: "AA:BB"
all_advertisements: true
hci_index: 2
mqtt:
  enabled: true
  broker_url: tcp://broker:1883
  broker_port: 1883
  client_id: test
  username: user
  password: pass
  topic_prefix: ruuvi
  lwt_topic: ""
  lwt_online_payload: online
  lwt_offline_payload: offline
http:
  enabled: false
  url: http://example.test
  interval: 5s
  username: user
  password: pass
logging:
  type: json
  level: debug
  timestamps: false
  with_caller: true
debug: true
`), 0o600); err != nil {
		t.Fatal(err)
	}

	conf, err := ReadConfig(valid, false)
	if err != nil {
		t.Fatal(err)
	}
	if conf.GwMac != "AA:BB" || conf.HciIndex != 2 || !conf.AllAdvertisements || !conf.Debug {
		t.Fatalf("unexpected config: %+v", conf)
	}
	if conf.HTTP == nil || conf.HTTP.Interval != 5*time.Second {
		t.Fatalf("unexpected HTTP config: %+v", conf.HTTP)
	}
	if conf.MQTT == nil || conf.MQTT.TopicPrefix != "ruuvi" {
		t.Fatalf("unexpected MQTT config: %+v", conf.MQTT)
	}

	strict, err := ReadConfig(valid, true)
	if err != nil || strict.MQTT == nil {
		t.Fatalf("strict config failed: conf=%+v err=%v", strict, err)
	}
}

func TestReadConfigErrors(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.yml")
	if _, err := ReadConfig(missing, false); err == nil {
		t.Fatal("expected missing config error")
	}

	dir := t.TempDir()
	if _, err := ReadConfig(dir, false); err == nil {
		t.Fatal("expected open/decode error")
	}

	invalid := filepath.Join(dir, "invalid.yml")
	if err := os.WriteFile(invalid, []byte("mqtt: ["), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadConfig(invalid, false); err == nil {
		t.Fatal("expected YAML decode error")
	}

	unknown := filepath.Join(dir, "unknown.yml")
	if err := os.WriteFile(unknown, []byte("unknown_field: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadConfig(unknown, true); err == nil {
		t.Fatal("expected strict unknown-field error")
	}

	loop := filepath.Join(dir, "loop")
	if err := os.Symlink(loop, loop); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadConfig(loop, false); err == nil {
		t.Fatal("expected open error")
	}
}
