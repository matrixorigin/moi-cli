package update

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	helperEnvironment = "MOI_UPDATE_TEST_HELPER"
	helperMagic       = "\nMOI_UPDATE_TEST_HELPER_V1\n"
)

type helperSpec struct {
	Version        string `json:"version,omitempty"`
	Protocol       string `json:"protocol,omitempty"`
	Skill          string `json:"skill,omitempty"`
	VersionStderr  string `json:"version_stderr,omitempty"`
	VersionExit    int    `json:"version_exit,omitzero"`
	VersionDelayMS int    `json:"version_delay_ms,omitzero"`
}

var (
	helperVersionPattern = regexp.MustCompile(`--version\) echo '([^']*)';;`)
	helperProtoPattern   = regexp.MustCompile(`--moi-update-protocol\) echo '([^']*)';;`)
	helperSkillPattern   = regexp.MustCompile(`echo '(skill [^']*)' >`)
	helperStderrPattern  = regexp.MustCompile(`echo '([^']*)' >&2`)
	helperSleepPattern   = regexp.MustCompile(`sleep ([0-9]+)`)
	helperBinaryOnce     sync.Once
	helperBinary         []byte
	helperBinaryErr      error
)

// TestMain also serves archives containing this native test executable. A
// per-archive JSON trailer preserves independent component versions and probe
// failures without shell scripts or environment-dependent version state.
func TestMain(m *testing.M) {
	if os.Getenv(helperEnvironment) == "1" && len(os.Args) > 1 {
		switch os.Args[1] {
		case "--version", "--moi-update-protocol", "skill":
			os.Exit(runNativeHelper())
		}
	}
	os.Exit(m.Run())
}

func testComponentPayload(t *testing.T, script string) string {
	t.Helper()
	if runtime.GOOS != "windows" || !strings.HasPrefix(script, "#!/bin/sh") {
		return script
	}
	return nativeHelperFromScript(t, script)
}

func writeScriptExecutable(t *testing.T, dir, name, script string) {
	t.Helper()
	path := filepath.Join(dir, componentFilename(name))
	if err := os.WriteFile(path, []byte(testComponentPayload(t, script)), 0o755); err != nil {
		t.Fatal(err)
	}
}

func nativeHelperFromScript(t *testing.T, script string) string {
	t.Helper()
	var spec helperSpec
	if match := helperVersionPattern.FindStringSubmatch(script); len(match) == 2 {
		spec.Version = match[1]
	}
	if match := helperProtoPattern.FindStringSubmatch(script); len(match) == 2 {
		spec.Protocol = match[1]
	}
	if match := helperSkillPattern.FindStringSubmatch(script); len(match) == 2 {
		spec.Skill = match[1]
	}
	if match := helperStderrPattern.FindStringSubmatch(script); len(match) == 2 {
		spec.VersionStderr = match[1] + "\n"
		spec.VersionExit = 1
	}
	if match := helperSleepPattern.FindStringSubmatch(script); len(match) == 2 {
		if _, err := fmt.Sscanf(match[1], "%d", &spec.VersionDelayMS); err != nil {
			t.Fatal(err)
		}
		spec.VersionDelayMS *= 1000
	}
	if spec.Version == "" && spec.VersionDelayMS == 0 && strings.Contains(script, "exit 1") {
		spec.VersionExit = 1
	}
	if spec.Version == "" && spec.VersionExit == 0 && spec.VersionDelayMS == 0 {
		t.Fatalf("unsupported native helper script: %q", script)
	}
	return nativeHelperExecutable(t, spec)
}

func nativeHelperExecutable(t *testing.T, spec helperSpec) string {
	t.Helper()
	t.Setenv(helperEnvironment, "1")
	helperBinaryOnce.Do(func() {
		helperBinary, helperBinaryErr = os.ReadFile(os.Args[0])
	})
	if helperBinaryErr != nil {
		t.Fatal(helperBinaryErr)
	}
	metadata, err := json.Marshal(spec)
	if err != nil {
		t.Fatal(err)
	}
	var payload bytes.Buffer
	payload.Grow(len(helperBinary) + len(metadata) + 3*len(helperMagic) + 8)
	payload.Write(helperBinary)
	payload.WriteString(helperMagic)
	payload.Write(metadata)
	payload.WriteString(helperMagic)
	var size [8]byte
	binary.BigEndian.PutUint64(size[:], uint64(len(metadata)))
	payload.Write(size[:])
	payload.WriteString(helperMagic)
	return payload.String()
}

func readNativeHelperSpec() (helperSpec, error) {
	var spec helperSpec
	data, err := os.ReadFile(os.Args[0])
	if err != nil {
		return spec, err
	}
	footer := len(data) - 2*len(helperMagic) - 8
	if footer < len(helperMagic) || !bytes.HasSuffix(data, []byte(helperMagic)) ||
		!bytes.Equal(data[footer:footer+len(helperMagic)], []byte(helperMagic)) {
		return spec, fmt.Errorf("native helper trailer is missing")
	}
	size := binary.BigEndian.Uint64(data[footer+len(helperMagic) : footer+len(helperMagic)+8])
	start := footer - int(size)
	if start < len(helperMagic) || start > footer ||
		!bytes.Equal(data[start-len(helperMagic):start], []byte(helperMagic)) {
		return spec, fmt.Errorf("native helper trailer is invalid")
	}
	if err := json.Unmarshal(data[start:footer], &spec); err != nil {
		return spec, err
	}
	return spec, nil
}

func runNativeHelper() int {
	spec, err := readNativeHelperSpec()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	args := os.Args[1:]
	switch args[0] {
	case "--version":
		if spec.VersionDelayMS > 0 {
			time.Sleep(time.Duration(spec.VersionDelayMS) * time.Millisecond)
		}
		if spec.VersionStderr != "" {
			fmt.Fprint(os.Stderr, spec.VersionStderr)
		}
		if spec.VersionExit != 0 {
			return spec.VersionExit
		}
		if spec.Version == "" {
			return 2
		}
		fmt.Println(spec.Version)
	case "--moi-update-protocol":
		if spec.Protocol == "" {
			return 2
		}
		fmt.Println(spec.Protocol)
	case "skill":
		if spec.Skill == "" || len(args) != 4 || args[1] != "export" || args[2] != "--dir" {
			return 2
		}
		if err := os.MkdirAll(args[3], 0o755); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		if err := os.WriteFile(filepath.Join(args[3], "SKILL.md"), []byte(spec.Skill), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	default:
		return 2
	}
	return 0
}

func TestNativeHelperVersionProbe(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows native helper probe")
	}
	payload := nativeHelperExecutable(t, helperSpec{Version: "astra 1.2.3", Protocol: Protocol})
	path := filepath.Join(t.TempDir(), "astra.exe")
	if err := os.WriteFile(path, []byte(payload), 0o755); err != nil {
		t.Fatal(err)
	}
	output, err := exec.CommandContext(t.Context(), path, "--version").Output()
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(output)) != "astra 1.2.3" {
		t.Fatalf("output=%q", output)
	}
}
