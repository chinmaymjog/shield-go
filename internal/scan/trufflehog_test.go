package scan

import (
	"io"
	"os"
	"strings"
	"testing"
)

func TestFilterTrufflehogNoise(t *testing.T) {
	input := []byte(strings.Join([]string{
		"🐷🐷🐷  TruffleHog. Unearth your secrets.  🐷🐷🐷",
		`{"msg":"running source"}`,
		`{"msg":"finished scanning"}`,
		"",
		"a genuine finding or error line that must survive",
	}, "\n") + "\n")

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stderr
	os.Stderr = w
	t.Cleanup(func() { os.Stderr = orig })

	filterTrufflehogNoise(input)

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}

	want := "a genuine finding or error line that must survive\n"
	if string(out) != want {
		t.Errorf("filterTrufflehogNoise() wrote %q, want %q", out, want)
	}
}
