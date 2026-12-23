package logging

import (
	"testing"

	"github.com/Scrin/ruuvi-go-gateway/config"
	log "github.com/sirupsen/logrus"
)

func boolPtr(v bool) *bool { return &v }

func TestSetupCombinations(t *testing.T) {
	types := []string{"", "simple", "structured", "json"}
	levels := []string{"", "trace", "debug", "info", "warn", "error", "fatal", "panic"}
	for _, typ := range types {
		for _, level := range levels {
			for _, timestamps := range []*bool{nil, boolPtr(true), boolPtr(false)} {
				for _, caller := range []bool{false, true} {
					Setup(config.Logging{Type: typ, Level: level, Timestamps: timestamps, WithCaller: caller})
				}
			}
		}
	}
}

func TestSetupInvalidValues(t *testing.T) {
	oldExit := log.StandardLogger().ExitFunc
	log.StandardLogger().ExitFunc = func(int) { panic("fatal") }
	t.Cleanup(func() { log.StandardLogger().ExitFunc = oldExit })

	for _, conf := range []config.Logging{
		{Type: "invalid"},
		{Level: "invalid"},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatal("expected fatal panic")
				}
			}()
			Setup(conf)
		}()
	}
}
