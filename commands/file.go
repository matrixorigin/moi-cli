package commands

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	sdk "github.com/matrixorigin/moi-go-sdk/v5"
)

const (
	runtimeImageAnalysisCLIFileLimit = 650 * 1024
	runtimeImageAnalysisCLIQuestion  = 4096
	runtimeImageAnalysisCLITimeout   = 180 * time.Second
)

// ExecuteFileCommand uses the Product SDK for workspace files.
func ExecuteFileCommand(ctx *Context, args []string) error {
	if len(args) == 0 {
		ShowFileHelp(nil)
		return nil
	}
	switch args[0] {
	case "list":
		return runWorkspaceFileList(ctx, args[1:])
	case "upload":
		return runFileUpload(ctx, args[1:], "file upload")
	case "download":
		return runRuntimeWorkspaceFileDownload(ctx, args[1:], "file download")
	case "download-review-diff":
		return runReviewDiffDownload(ctx, args[1:], os.Stdin, os.Stdout)
	case "analyze-image":
		return runRuntimeImageAnalysis(ctx, args[1:], "file analyze-image")
	default:
		return fmt.Errorf("unknown file subcommand: %s", args[0])
	}
}

// runReviewDiffDownload streams and verifies a diff into the caller's staging file.
func runReviewDiffDownload(ctx *Context, args []string, input io.Reader, output io.Writer) error {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(os.Stderr, "Usage: moi-cli file download-review-diff")
		return nil
	}
	if len(args) != 0 {
		return errors.New("review diff transfer does not accept arguments")
	}
	var receipt struct {
		FileID string `json:"file_id"`
		Size   int64  `json:"size"`
		SHA256 string `json:"sha256"`
	}
	decoder := json.NewDecoder(io.LimitReader(input, 65537))
	if err := decoder.Decode(&receipt); err != nil {
		return errors.New("invalid review diff receipt")
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) || receipt.FileID == "" || receipt.Size < 0 || receipt.Size == int64(^uint64(0)>>1) {
		return errors.New("invalid review diff receipt")
	}
	digest, err := hex.DecodeString(receipt.SHA256)
	if err != nil || len(digest) != sha256.Size {
		return errors.New("invalid review diff receipt")
	}
	wid, err := resolveWorkspaceID(ctx, "")
	if err != nil {
		return err
	}
	stream, err := ctx.Client.Catalog(wid).DownloadWorkspaceFile(context.Background(), receipt.FileID)
	if err != nil {
		return err
	}
	hash := sha256.New()
	written, readErr := io.Copy(io.MultiWriter(output, hash), io.LimitReader(stream.Body, receipt.Size+1))
	if err := errors.Join(readErr, stream.Body.Close()); err != nil {
		return err
	}
	if written != receipt.Size || !bytes.Equal(hash.Sum(nil), digest) {
		return errors.New("invalid review diff digest or length")
	}
	// If deletion fails, the existing zero-reference collector reclaims it.
	_ = ctx.Client.Catalog(wid).DeleteWorkspaceFile(context.Background(), receipt.FileID)
	return nil
}

// ShowFileHelp prints the workspace and child-runtime file contract.
func ShowFileHelp(_ []string) {
	fmt.Fprint(os.Stderr, `Usage: file <subcommand> [options]

Workspace files use Product authentication and workspace permissions.

Subcommands:
  list        Discover IAM-visible file placements in the workspace
  upload      Upload a file and return its Catalog file ID
  download    Download a readable workspace file
  analyze-image Analyze a prepared JPEG using the workspace model

Examples:
  moi-cli -o file list --name report --extensions pdf,csv --page-size 100
  moi-cli -o file upload --file ./report.pdf
  moi-cli file download --file-id abc123 --output ./downloaded.pdf
  moi-cli file analyze-image --file ./prepared.jpg --question "What is shown?"
`)
}

func runWorkspaceFileList(ctx *Context, args []string) error {
	fs := flag.NewFlagSet("file list", flag.ContinueOnError)
	workspaceID := fs.String("workspace-id", "", "Workspace ID (default: from config or MOI_WORKSPACE_ID)")
	name := fs.String("name", "", "File name fragment")
	fileIDs := fs.String("file-ids", "", "Comma-separated File IDs")
	extensions := fs.String("extensions", "", "Comma-separated file extensions without dots")
	pageSize := fs.Int("page-size", 100, "Page size (1-100)")
	pageToken := fs.String("page-token", "", "Next page token")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "Usage: moi-cli file list [options]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *pageSize <= 0 || *pageSize > 100 {
		return fmt.Errorf("--page-size must be between 1 and 100")
	}
	wid, err := resolveWorkspaceID(ctx, *workspaceID)
	if err != nil {
		return err
	}
	opts := []sdk.QueryOption{sdk.WithPageSize(*pageSize)}
	if *pageToken != "" {
		opts = append(opts, sdk.WithPageToken(*pageToken))
	}
	if *name != "" {
		opts = append(opts, sdk.WithQueryParam("filter_file_name_fuzzy", *name))
	}
	for _, filter := range []struct {
		key, raw  string
		extension bool
	}{
		{key: "filter_file_id", raw: *fileIDs}, {key: "filter_file_ext", raw: *extensions, extension: true},
	} {
		if filter.raw == "" {
			continue
		}
		for _, raw := range strings.Split(filter.raw, ",") {
			value := strings.TrimSpace(raw)
			if value == "" || (filter.extension && strings.HasPrefix(value, ".")) {
				return fmt.Errorf("invalid value %q for %s", raw, filter.key)
			}
			opts = append(opts, sdk.WithQueryValues(filter.key, value))
		}
	}
	result, err := ctx.Client.Catalog(wid).ListWorkspaceFiles(context.Background(), opts...)
	if err != nil {
		return err
	}
	// Keep items present even for an empty list so the skill's JSON consumer
	// can iterate it without inventing a separate empty-result protocol.
	if result.Items == nil {
		result.Items = []*sdk.WorkspaceFilePlacement{}
	}
	return printJSONOrTable(ctx, struct {
		Items         []*sdk.WorkspaceFilePlacement `json:"items"`
		Total         int64                         `json:"total"`
		NextPageToken string                        `json:"next_page_token,omitempty"`
	}{Items: result.Items, Total: result.Total, NextPageToken: result.NextPageToken}, func() error {
		for _, file := range result.Items {
			if _, err := fmt.Fprintf(os.Stdout, "%d\t%s\t%s\t%s\t%d\n", file.VolumeId, file.FileId, file.FileName, file.FilePath, file.Size); err != nil {
				return err
			}
		}
		if result.NextPageToken != "" {
			_, err = fmt.Fprintf(os.Stdout, "NextPageToken: %s\n", result.NextPageToken)
		}
		return err
	})
}

func runFileUpload(ctx *Context, args []string, commandName string) error {
	return uploadFile(ctx, args, commandName, func(wid, filename string, file *os.File) (*sdk.UploadFileResult, error) {
		return ctx.Client.Catalog(wid).UploadPrivate(context.Background(), filename, file)
	})
}

func uploadFile(ctx *Context, args []string, commandName string, upload func(string, string, *os.File) (*sdk.UploadFileResult, error)) error {
	fs := flag.NewFlagSet(commandName, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	workspaceID := fs.String("workspace-id", "", "Workspace ID (default: from config or MOI_WORKSPACE_ID)")
	filePath := fs.String("file", "", "Local file path to upload")
	name := fs.String("name", "", "Override filename (optional)")
	publishArtifact := fs.Bool("publish-artifact", false, "Old publication flag; use the built-in attachment tool after upload")
	_ = fs.Bool("yes", false, "Accepted for sandbox command compatibility")
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: moi-cli %s --file <path> [--name <filename>] [--workspace-id <id>] [--publish-artifact]\n", commandName)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *publishArtifact {
		return &sdk.Error{Code: "CLI_ATTACHMENT_TOOL_REQUIRED", Message: "Upload the file without --publish-artifact, then pass the returned file_id to attach_catalog_file."}
	}
	if *filePath == "" {
		return fmt.Errorf("--file is required")
	}
	wid, err := resolveWorkspaceID(ctx, *workspaceID)
	if err != nil {
		return err
	}
	file, err := os.Open(*filePath)
	if err != nil {
		return err
	}
	defer file.Close()
	filename := *name
	if filename == "" {
		filename = filepath.Base(*filePath)
	}
	result, err := upload(wid, filename, file)
	if err != nil {
		return err
	}
	return printJSONOrTable(ctx, result, func() error {
		_, err := fmt.Fprintf(os.Stdout, "FileID: %s\nOriginalName: %s\nSize: %d\nMD5: %s\n", result.GetFileId(), result.GetOriginalName(), result.GetSize(), result.GetMd5())
		return err
	})
}

func runRuntimeWorkspaceFileDownload(ctx *Context, args []string, commandName string) error {
	return downloadFile(ctx, args, commandName, func(workspace, id string) (io.ReadCloser, error) {
		stream, err := ctx.Client.Catalog(workspace).DownloadWorkspaceFile(context.Background(), id)
		if err != nil {
			return nil, err
		}
		return stream.Body, nil
	})
}

func downloadFile(ctx *Context, args []string, commandName string, open func(string, string) (io.ReadCloser, error)) error {
	fs := flag.NewFlagSet(commandName, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	workspaceID := fs.String("workspace-id", "", "Workspace ID (default: from config or MOI_WORKSPACE_ID)")
	fileID := fs.String("file-id", "", "File ID to download")
	outPath := fs.String("output", "", "Output file path (default stdout)")
	_ = fs.Bool("yes", false, "Accepted for sandbox command compatibility")
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: moi-cli %s --file-id <id> [--output <path>] [--workspace-id <id>]\n", commandName)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *fileID == "" {
		return fmt.Errorf("--file-id is required")
	}
	wid, err := resolveWorkspaceID(ctx, *workspaceID)
	if err != nil {
		return err
	}
	stream, err := open(wid, *fileID)
	if err != nil {
		return err
	}
	defer stream.Close()
	return writeStream(stream, *outPath)
}

func runRuntimeImageAnalysis(ctx *Context, args []string, commandName string) error {
	fs := flag.NewFlagSet(commandName, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	workspaceID := fs.String("workspace-id", "", "Workspace ID (default: from config or MOI_WORKSPACE_ID)")
	filePath := fs.String("file", "", "Prepared local JPEG image")
	question := fs.String("question", "", "Image analysis question")
	_ = fs.Bool("yes", false, "Accepted for sandbox command compatibility")
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: moi-cli %s --file <prepared.jpg> --question <question> [--workspace-id <id>]\n", commandName)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *filePath == "" {
		return fmt.Errorf("--file is required")
	}
	preparedQuestion := strings.TrimSpace(*question)
	if !utf8.ValidString(preparedQuestion) || preparedQuestion == "" || utf8.RuneCountInString(preparedQuestion) > runtimeImageAnalysisCLIQuestion {
		return fmt.Errorf("question must be valid UTF-8, nonempty, and at most %d characters", runtimeImageAnalysisCLIQuestion)
	}
	wid, err := resolveWorkspaceID(ctx, *workspaceID)
	if err != nil {
		return err
	}
	file, err := os.Open(*filePath)
	if err != nil {
		return err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, runtimeImageAnalysisCLIFileLimit+1))
	if err != nil {
		return fmt.Errorf("read prepared image: %w", err)
	}
	if len(data) == 0 || len(data) > runtimeImageAnalysisCLIFileLimit {
		return fmt.Errorf("prepared image must be nonempty and at most %d KiB", runtimeImageAnalysisCLIFileLimit/1024)
	}
	requestCtx, cancel := context.WithTimeout(context.Background(), runtimeImageAnalysisCLITimeout)
	defer cancel()
	result, err := ctx.Client.Catalog(wid).AnalyzeRuntimeImage(requestCtx, filepath.Base(*filePath), bytes.NewReader(data), preparedQuestion)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]string{"answer": result.GetAnswer()})
}
