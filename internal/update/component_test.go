package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestComponentFilenameForOS(t *testing.T) {
	for _, test := range []struct {
		goos string
		want string
	}{
		{goos: "windows", want: "astra.exe"},
		{goos: "darwin", want: "astra"},
		{goos: "linux", want: "astra"},
	} {
		if got := componentFilenameForOS("astra", test.goos); got != test.want {
			t.Fatalf("GOOS=%s: got %q, want %q", test.goos, got, test.want)
		}
	}
}

func TestExtractMemberWindowsExecutable(t *testing.T) {
	archive := writeComponentArchive(t, "astra.exe")
	dir := t.TempDir()
	if err := extractMember(archive, dir, "astra", "astra.exe"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "astra.exe"))
	if err != nil || string(data) != "binary" {
		t.Fatalf("data=%q err=%v", data, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "astra-LICENSE")); err != nil {
		t.Fatal(err)
	}
}

func TestExtractMemberRejectsBareExecutableForWindows(t *testing.T) {
	archive := writeComponentArchive(t, "astra")
	err := extractMember(archive, t.TempDir(), "astra", "astra.exe")
	if err == nil || !strings.Contains(err.Error(), "ARCHIVE_MEMBER") {
		t.Fatalf("err=%v", err)
	}
}

func TestArchiveBodyUsesPlatformComponentFilename(t *testing.T) {
	data := archiveBody(t, "astra", "probe")
	compressed, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer compressed.Close()
	header, err := tar.NewReader(compressed).Next()
	if err != nil {
		t.Fatal(err)
	}
	if want := componentFilename("astra"); header.Name != want {
		t.Fatalf("member=%q, want %q", header.Name, want)
	}
}

func writeComponentArchive(t *testing.T, memberName string) string {
	t.Helper()
	var data bytes.Buffer
	gz := gzip.NewWriter(&data)
	tw := tar.NewWriter(gz)
	for _, member := range []struct {
		name string
		body string
	}{
		{name: memberName, body: "binary"},
		{name: "LICENSE", body: "license"},
	} {
		if err := tw.WriteHeader(&tar.Header{
			Name:     member.name,
			Mode:     0600,
			Size:     int64(len(member.body)),
			Typeflag: tar.TypeReg,
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(member.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "component.tar.gz")
	if err := os.WriteFile(path, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}
