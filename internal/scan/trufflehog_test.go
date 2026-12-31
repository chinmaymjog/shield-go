package scan

import (
	"io"
	"os"
	"path/filepath"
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

// trufflehog's report carries the credential. Only the detector and location
// may reach the terminal, also when the report cannot be parsed.
func TestRunTrufflehogNeverPrintsTheCredential(t *testing.T) {
	const secret = "s3cret-value-that-must-not-appear"
	scanDir := t.TempDir()
	finding := `{"SourceMetadata":{"Data":{"Filesystem":{"file":"` + filepath.Join(scanDir, "config.env") +
		`","line":2}}},"DetectorName":"Github","Raw":"` + secret + `","RawV2":"` + secret +
		`","ExtraData":{"token":"` + secret + `"}}`

	for name, c := range map[string]struct{ report, want string }{
		"finding":    {finding, "verified Github credential in config.env, line 2"},
		"unreadable": {"Raw result: " + secret, "could not read trufflehog's report"},
	} {
		t.Run(name, func(t *testing.T) {
			fake := filepath.Join(t.TempDir(), "trufflehog")
			script := "#!/bin/sh\ncat <<'EOF'\n" + c.report + "\nEOF\nexit 183\n"
			if err := os.WriteFile(fake, []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}

			r, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			stdout, stderr := os.Stdout, os.Stderr
			os.Stdout, os.Stderr = w, w
			t.Cleanup(func() { os.Stdout, os.Stderr = stdout, stderr })

			ok, err := runTrufflehog(fake, scanDir)
			os.Stdout, os.Stderr = stdout, stderr
			w.Close()
			out, readErr := io.ReadAll(r)
			if readErr != nil {
				t.Fatal(readErr)
			}

			if ok || err != nil {
				t.Errorf("runTrufflehog() = %v, %v; want a block", ok, err)
			}
			if strings.Contains(string(out), secret) {
				t.Errorf("output leaked the credential: %q", out)
			}
			if !strings.Contains(string(out), c.want) {
				t.Errorf("output = %q, want it to contain %q", out, c.want)
			}
		})
	}
}
