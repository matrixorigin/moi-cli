//go:build darwin || linux

package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Exercise the CLI with a private mock descriptor. No backend or login.
func TestServiceBashUploadCLI(t *testing.T) {
	if os.Getenv("MOI_CLI_UPLOAD_HELPER") == "1" {
		os.Args = append([]string{"moi-cli"}, flag.Args()...)
		flag.CommandLine = flag.NewFlagSet("moi-cli", flag.ExitOnError)
		main()
		os.Exit(0)
	}
	dir := t.TempDir()
	payload := bytes.Repeat([]byte{0, 10, 255}, 1<<20)
	if err := os.WriteFile(filepath.Join(dir, "报告 one.bin"), payload, 0600); err != nil {
		t.Fatal(err)
	}
	pair, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_DGRAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	host := os.NewFile(uintptr(pair[0]), "host")
	defer host.Close()
	child := os.NewFile(uintptr(pair[1]), "child")
	defer child.Close()
	conn, err := net.FileConn(host)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err = conn.SetDeadline(time.Now().Add(20 * time.Second)); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/bin/bash", "-c", `
set -eo pipefail
function moi-cli { "$CLI" -test.run='^TestServiceBashUploadCLI$' -- "$@"; }
file="报告 one.bin"
receipt=$(moi-cli -o file upload --yes --file "$file" --name first)
[[ "$receipt" == *id-first* ]]
mkdir -p "sub dir"
id=input
for target in "sub dir/report.bin" second.bin; do
  moi-cli file download --yes --file-id "$id" --output "$target"
  cmp "$file" "$target"
done
moi-cli file download --file-id "$id" | cmp "$file" - &
wait "$!"
if moi-cli file download --file-id denied --output second.bin; then exit 6; fi
cmp "$file" second.bin
if moi-cli file download --file-id truncated >/dev/null; then exit 7; fi
for name in left right; do
  moi-cli -o file upload --file "$file" --name "$name" | grep "id-$name" > "$name.out" &
done
wait
[[ -s left.out && -s right.out ]]
if moi-cli file upload --name denied --file "$file" ; then exit 5; fi
moi-cli file upload --file "$file" --name last
echo continued
`)
	// The logical workspace can be a symlink. The CLI opens relative files
	// in the actual working directory; no host path is sent to the server.
	alias := filepath.Join(t.TempDir(), "logical")
	if err := os.Symlink(dir, alias); err != nil {
		t.Fatal(err)
	}
	cmd.Dir = alias
	cmd.Env = []string{"MOI_CLI_UPLOAD_HELPER=1", "CLI=" + exe, "MOI_BASH_UPLOAD_FD=6", "MOI_WORKSPACE_ID=workspace", "PATH=/bin:/usr/bin"}
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	cmd.ExtraFiles = []*os.File{null, null, null, child}
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cancel()
		if cmd.ProcessState == nil {
			_ = cmd.Wait()
		}
	}()
	for i := 0; i < 10; i++ {
		data, oob := make([]byte, 4096), make([]byte, syscall.CmsgSpace(4))
		n, o, _, _, err := conn.(*net.UnixConn).ReadMsgUnix(data, oob)
		if err != nil {
			cancel()
			_ = cmd.Wait()
			t.Fatalf("receive %d: %v %s", i, err, output.String())
		}
		var req struct {
			Workspace, Name string
			DownloadID      string `json:"download_id"`
			Size            int64
		}
		if json.Unmarshal(data[:n], &req) != nil || (req.DownloadID == "" && req.Size != int64(len(payload))) || req.Workspace != "workspace" {
			t.Fatal(req)
		}
		msgs, err := syscall.ParseSocketControlMessage(oob[:o])
		if err != nil || len(msgs) != 1 {
			t.Fatal("missing upload socket")
		}
		fds, err := syscall.ParseUnixRights(&msgs[0])
		if err != nil || len(fds) != 1 {
			t.Fatal("bad upload socket")
		}
		peer := os.NewFile(uintptr(fds[0]), "receipt")
		if _, err = peer.Write([]byte{1}); err != nil {
			t.Fatal(err)
		}
		if req.DownloadID != "" {
			if req.Size != 0 || req.Name != "" || bytes.Contains(data[:n], []byte("report.bin")) {
				t.Fatal("unexpected download parameters")
			}
			switch req.DownloadID {
			case "input":
				for start := 0; start < len(payload); {
					n := min(65535, len(payload)-start)
					if err := binary.Write(peer, binary.BigEndian, uint32(n)); err != nil {
						t.Fatal(err)
					}
					if _, err := peer.Write(payload[start : start+n]); err != nil {
						t.Fatal(err)
					}
					start += n
				}
				err = binary.Write(peer, binary.BigEndian, uint32(0))
			case "denied":
				err = binary.Write(peer, binary.BigEndian, ^uint32(0))
			case "truncated":
				err = binary.Write(peer, binary.BigEndian, uint32(4096))
			default:
				t.Fatal(req.DownloadID)
			}
			peer.Close()
			if err != nil {
				t.Fatal(err)
			}
			continue
		}
		buf := make([]byte, req.Size)
		if _, err := io.ReadFull(peer, buf); err != nil || !bytes.Equal(buf, payload) {
			t.Fatal("corrupt file")
		}
		if req.Name == "denied" {
			_, err = fmt.Fprintln(peer, "null")
		} else {
			err = json.NewEncoder(peer).Encode(map[string]any{"file_id": "id-" + req.Name, "original_name": req.Name, "size": req.Size})
		}
		peer.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	if err = cmd.Wait(); err != nil || !strings.Contains(output.String(), "FileID: id-last") || !strings.HasSuffix(output.String(), "continued\n") {
		t.Fatalf("%v %s", err, output.String())
	}
}
