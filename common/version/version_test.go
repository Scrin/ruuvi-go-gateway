package version

import (
	"io"
	"os"
	"testing"
)

func TestPrint(t *testing.T) {
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	t.Cleanup(func() { os.Stdout = old })

	Version = "test-version"
	Print()
	w.Close()
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != "Version: test-version\n" {
		t.Fatalf("unexpected output: %q", string(out))
	}
}
