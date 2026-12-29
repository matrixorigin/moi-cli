//go:build darwin || linux

package commands

import (
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"os"
	"syscall"
	"time"

	sdk "github.com/matrixorigin/moi-go-sdk/v5"
)

// ExecuteBashFileUpload shares the public file flags and receipt formatter.
// Descriptor 6 is a per-process-tree transport, not a credential or a URL.
func ExecuteBashFileUpload(ctx *Context, args []string, timeout time.Duration) error {
	return uploadFile(ctx, args, "file upload", func(workspace, name string, file *os.File) (*sdk.UploadFileResult, error) {
		return sendBashFile(6, workspace, name, file, timeout)
	})
}

func sendBashFile(fd int, workspace, name string, file *os.File, timeout time.Duration) (*sdk.UploadFileResult, error) {
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, &LocalInputError{Code: "CLI_FILE_NOT_REGULAR"}
	}
	conn, err := openBashTransfer(fd, map[string]any{"workspace": workspace, "name": name, "size": info.Size()}, timeout)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if _, err = io.CopyN(conn, file, info.Size()); err != nil {
		return nil, err
	}
	var receipt sdk.UploadFileResult
	if err = json.NewDecoder(io.LimitReader(conn, 16<<10)).Decode(&receipt); err != nil {
		return nil, err
	}
	if receipt.FileId == "" || receipt.Size != info.Size() {
		return nil, &sdk.Error{Code: "ErrRuntimeArtifactUploadDenied", Message: "Bash file upload did not return a valid receipt"}
	}
	return &receipt, nil
}

func ExecuteBashFileDownload(ctx *Context, args []string, timeout time.Duration) error {
	return downloadFile(ctx, args, "file download", func(workspace, id string) (io.ReadCloser, error) {
		conn, err := openBashTransfer(6, map[string]any{"workspace": workspace, "download_id": id}, timeout)
		if err != nil {
			return nil, err
		}
		stream := &bashDownloadStream{ReadCloser: conn}
		// Check the initial status before writeStream creates or truncates a path.
		if err := stream.next(); err != nil {
			conn.Close()
			return nil, err
		}
		return stream, nil
	})
}

// Each positive length prefixes raw bytes. Zero commits a complete stream,
// while a denial or a missing terminator must never appear as successful EOF.
type bashDownloadStream struct {
	io.ReadCloser
	remaining uint32
	done      bool
}

func (s *bashDownloadStream) next() error {
	var header [4]byte
	if _, err := io.ReadFull(s.ReadCloser, header[:]); err != nil {
		return io.ErrUnexpectedEOF
	}
	s.remaining = binary.BigEndian.Uint32(header[:])
	if s.remaining > 64<<10 {
		return &sdk.Error{Code: "ErrWorkspaceFileDownloadFailed", Message: "Bash file download failed"}
	}
	s.done = s.remaining == 0
	return nil
}

func (s *bashDownloadStream) Read(p []byte) (int, error) {
	if s.remaining == 0 && !s.done {
		if err := s.next(); err != nil {
			return 0, err
		}
	}
	if s.done {
		return 0, io.EOF
	}
	n, err := s.ReadCloser.Read(p[:min(len(p), int(s.remaining))])
	s.remaining -= uint32(n)
	if err == io.EOF {
		err = io.ErrUnexpectedEOF
	}
	return n, err
}

func openBashTransfer(fd int, fields map[string]any, timeout time.Duration) (net.Conn, error) {
	if typ, err := syscall.GetsockoptInt(fd, syscall.SOL_SOCKET, syscall.SO_TYPE); err != nil || typ != syscall.SOCK_DGRAM {
		return nil, &sdk.Error{Code: "ErrRuntimeArtifactUploadUnavailable", Message: "Bash file transfer channel is unavailable"}
	}
	header, err := json.Marshal(fields)
	if err != nil {
		return nil, err
	}
	// Each invocation gets its own reply stream, including concurrent children.
	pair, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		return nil, err
	}
	// Keep the sender's copy alive until the executor has received the
	// descriptor. Otherwise Darwin may reclaim an in-flight socket.
	peer := os.NewFile(uintptr(pair[1]), "upload-peer")
	defer peer.Close()
	local := os.NewFile(uintptr(pair[0]), "upload-client")
	defer local.Close()
	conn, err := net.FileConn(local)
	if err != nil {
		return nil, err
	}
	accepted := false
	defer func() {
		if !accepted {
			conn.Close()
		}
	}()
	err = syscall.Sendmsg(fd, header, syscall.UnixRights(pair[1]), nil, 0)
	if err != nil {
		return nil, err
	}
	if timeout > 0 {
		if err := conn.SetDeadline(time.Now().Add(timeout)); err != nil {
			return nil, err
		}
	}
	var ready [1]byte
	if _, err = io.ReadFull(conn, ready[:]); err != nil {
		return nil, err
	}
	if err = peer.Close(); err != nil {
		return nil, err
	}
	switch ready[0] {
	case 1:
	case 2:
		return nil, &LocalInputError{Code: "CLI_FILE_TOO_LARGE"}
	default:
		return nil, &sdk.Error{Code: "ErrRuntimeArtifactUploadDenied", Message: "Invalid Bash file request"}
	}
	accepted = true
	return conn, nil
}
