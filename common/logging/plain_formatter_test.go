package logging

import (
	"runtime"
	"strings"
	"testing"
	"time"

	log "github.com/sirupsen/logrus"
)

func TestPlainFormatters(t *testing.T) {
	entry := &log.Entry{
		Logger:  log.New(),
		Time:    time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC),
		Level:   log.InfoLevel,
		Message: "hello",
		Data:    log.Fields{"key": "value"},
		Caller:  &runtime.Frame{File: "test.go"},
	}

	formatters := []log.Formatter{
		&PlainFormatterWithTsWithCaller{},
		&PlainFormatterWithoutTsWithCaller{},
		&PlainFormatterWithTsWithoutCaller{},
		&PlainFormatterWithoutTsWithoutCaller{},
	}
	for _, formatter := range formatters {
		out, err := formatter.Format(entry)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(out), "hello") || !strings.Contains(string(out), "key: value") {
			t.Fatalf("unexpected formatted output: %s", out)
		}
	}

	entry.Data = log.Fields{}
	out, err := (&PlainFormatterWithoutTsWithoutCaller{}).Format(entry)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), ", ") {
		t.Fatalf("unexpected fields: %s", out)
	}
}
