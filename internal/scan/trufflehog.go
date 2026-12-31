package scan

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// noisyTrufflehogLine matches trufflehog stderr lines with no actionable
// info: the ASCII-art banner and the routine "running source"/"finished
// scanning" status lines. Trufflehog has no flag to lower its own
// verbosity, so these are filtered out by hand.
var noisyTrufflehogLine = regexp.MustCompile(`🐷|running source|finished scanning`)

// runTrufflehog runs `trufflehog filesystem` against the staged-file
// snapshot — trufflehog has no staged-diff mode, so scanDir stands in for
// "only what's about to be committed".
//
// trufflehog's own report includes the credential in full, so its stdout is
// never passed through: it is read as JSON and reported by printFindings.
func runTrufflehog(binPath, scanDir string) (bool, error) {
	cmd := exec.Command(binPath, "filesystem", scanDir, "--only-verified", "--no-update", "--fail", "--json")

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	ok, err := runPasses(cmd)
	filterTrufflehogNoise(stderr.Bytes())
	printFindings(stdout.Bytes(), scanDir)
	return ok, err
}

// trufflehogFinding holds the only fields of a trufflehog result that are safe
// to print. The others (Raw, RawV2, ExtraData, ...) can carry the credential.
type trufflehogFinding struct {
	DetectorName   string
	SourceMetadata struct {
		Data struct {
			Filesystem struct {
				File string `json:"file"`
				Line int    `json:"line"`
			}
		}
	}
}

// printFindings reports each result in trufflehog's JSON output as a detector
// and a location relative to scanDir. Output it cannot read is not echoed.
func printFindings(raw []byte, scanDir string) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	for {
		var f trufflehogFinding
		if err := dec.Decode(&f); errors.Is(err, io.EOF) {
			return
		} else if err != nil {
			fmt.Fprintln(os.Stderr, "sievehook: could not read trufflehog's report; it is not shown because it may contain the credential")
			return
		}
		at := f.SourceMetadata.Data.Filesystem
		name, err := filepath.Rel(scanDir, at.File)
		if err != nil {
			name = at.File
		}
		fmt.Fprintf(os.Stderr, "trufflehog: verified %s credential in %s, line %d\n", f.DetectorName, name, at.Line)
	}
}

// filterTrufflehogNoise prints raw's lines to stderr, dropping banner/status
// noise. Anything else (a genuine finding detail, error, or warning) is left
// intact.
func filterTrufflehogNoise(raw []byte) {
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	for scanner.Scan() {
		line := scanner.Text()
		if strings.TrimSpace(line) == "" || noisyTrufflehogLine.MatchString(line) {
			continue
		}
		fmt.Fprintln(os.Stderr, line)
	}
}
