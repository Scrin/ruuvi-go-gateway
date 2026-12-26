package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Scrin/ruuvi-go-gateway/config"
	log "github.com/sirupsen/logrus"
)

func TestRunVersion(t *testing.T) {
	if err := run([]string{"-version"}); err != nil {
		t.Fatal(err)
	}
}

func TestRunMissingConfig(t *testing.T) {
	if err := run([]string{"-config", filepath.Join(t.TempDir(), "missing.yml")}); err == nil {
		t.Fatal("expected missing config error")
	}
}

func TestRunInvalidFlag(t *testing.T) {
	if err := run([]string{"-unknown"}); err == nil {
		t.Fatal("expected flag error")
	}
}

func TestRunNoSender(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(path, []byte("gw_mac: test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"-config", path}); err == nil {
		t.Fatal("expected gateway error")
	}
}

func TestRunSuccess(t *testing.T) {
	oldRead, oldSetup, oldPrint, oldGateway := readConfig, setupLogging, printVersion, runGateway
	t.Cleanup(func() {
		readConfig, setupLogging, printVersion, runGateway = oldRead, oldSetup, oldPrint, oldGateway
	})
	readConfig = func(string, bool) (config.Config, error) { return config.Config{}, nil }
	setupLogging = func(config.Logging) {}
	printVersion = func() {}
	runGateway = func(config.Config) error { return nil }

	if err := run([]string{"-config", "config.yml"}); err != nil {
		t.Fatal(err)
	}
}

func TestMain(t *testing.T) {
	oldArgs := os.Args
	t.Cleanup(func() { os.Args = oldArgs })

	os.Args = []string{"ruuvi-go-gateway", "-version"}
	main()
}

func TestMainFatal(t *testing.T) {
	oldArgs := os.Args
	oldExit := log.StandardLogger().ExitFunc
	t.Cleanup(func() {
		os.Args = oldArgs
		log.StandardLogger().ExitFunc = oldExit
	})

	log.StandardLogger().ExitFunc = func(int) { panic("fatal") }
	os.Args = []string{"ruuvi-go-gateway", "-config", filepath.Join(t.TempDir(), "missing.yml")}
	defer func() {
		if recover() == nil {
			t.Fatal("expected fatal panic")
		}
	}()
	main()
}
