package commands

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	sdk "github.com/matrixorigin/moi-go-sdk/v5"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"gopkg.in/yaml.v3"
)

// queryParameters exposes the Product SDK's existing QueryOption contract.
// Names, values and repeated keys pass through to the SDK and product owner.
type queryParameters []sdk.QueryOption

func (parameters *queryParameters) String() string { return "" }

func (parameters *queryParameters) Set(value string) error {
	name, argument, ok := strings.Cut(value, "=")
	if !ok || name == "" {
		return fmt.Errorf("--query-param requires name=value")
	}
	*parameters = append(*parameters, sdk.WithQueryValues(name, argument))
	return nil
}

type catalogListParameters struct {
	includeStats bool
	pageSize     int
	pageToken    string
}

func (parameters catalogListParameters) options(fs *flag.FlagSet) []sdk.CatalogListOption {
	var options []sdk.CatalogListOption
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "include-stats":
			options = append(options, sdk.WithCatalogIncludeStats(parameters.includeStats))
		case "page-size":
			options = append(options, sdk.WithCatalogPageSize(parameters.pageSize))
		case "page-token":
			options = append(options, sdk.WithCatalogPageToken(parameters.pageToken))
		}
	})
	return options
}

type catalogInfoParameters struct {
	description string
}

func addCatalogInfoFlags(fs *flag.FlagSet) *catalogInfoParameters {
	parameters := &catalogInfoParameters{}
	fs.StringVar(&parameters.description, "description", "", "Resource description")
	return parameters
}

func (parameters catalogInfoParameters) options(fs *flag.FlagSet) []sdk.CatalogInfoOption {
	var options []sdk.CatalogInfoOption
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "description" {
			options = append(options, sdk.WithCatalogDescription(parameters.description))
		}
	})
	return options
}

type catalogTableLookupParameters struct {
	name         string
	dbName       string
	databaseName string
	includeStats bool
}

func addCatalogTableLookupFlags(fs *flag.FlagSet) *catalogTableLookupParameters {
	parameters := &catalogTableLookupParameters{}
	fs.StringVar(&parameters.name, "table-name", "", "Table name")
	fs.StringVar(&parameters.dbName, "db-name", "", "Database name")
	fs.StringVar(&parameters.databaseName, "database-name", "", "System database name")
	fs.BoolVar(&parameters.includeStats, "include-stats", true, "Include table statistics")
	return parameters
}

func (parameters catalogTableLookupParameters) options(fs *flag.FlagSet) []sdk.TableLookupOption {
	var options []sdk.TableLookupOption
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "include-stats":
			options = append(options, sdk.WithTableLookupIncludeStats(parameters.includeStats))
		}
	})
	return options
}

type catalogTableDataParameters struct {
	page         int
	pageSize     int
	name         string
	dbName       string
	databaseName string
	previewLines int
	includeTotal bool
}

func addCatalogTableDataFlags(fs *flag.FlagSet) *catalogTableDataParameters {
	parameters := &catalogTableDataParameters{}
	fs.IntVar(&parameters.page, "page", 0, "Page number")
	fs.IntVar(&parameters.pageSize, "page-size", 0, "Page size")
	fs.StringVar(&parameters.name, "table-name", "", "Table name")
	fs.StringVar(&parameters.dbName, "db-name", "", "Database name")
	fs.StringVar(&parameters.databaseName, "database-name", "", "System database name")
	fs.IntVar(&parameters.previewLines, "preview-lines", 0, "Preview row limit")
	fs.BoolVar(&parameters.includeTotal, "include-total", true, "Include total row count")
	return parameters
}

func (parameters catalogTableDataParameters) options(fs *flag.FlagSet) []sdk.TableDataOption {
	var options []sdk.TableDataOption
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "page":
			options = append(options, sdk.WithTableDataPage(parameters.page))
		case "page-size":
			options = append(options, sdk.WithTableDataPageSize(parameters.pageSize))
		case "preview-lines":
			options = append(options, sdk.WithTablePreviewLines(parameters.previewLines))
		case "include-total":
			options = append(options, sdk.WithTableDataIncludeTotal(parameters.includeTotal))
		}
	})
	return options
}

func loadJSONBytes(inline, file string) ([]byte, error) {
	if file == "-" {
		return io.ReadAll(os.Stdin)
	}
	if file != "" {
		return os.ReadFile(file)
	}
	if inline != "" {
		return []byte(inline), nil
	}
	return nil, nil
}

const jsonWhitespace = " \t\n\r"

func requireJSONBytes(command, inline, file string) ([]byte, error) {
	return requireJSONBytesFor(command, inline, file, jsonBody)
}

func requireJSONBytesFor(command, inline, file string, kind jsonInputKind) ([]byte, error) {
	raw, err := loadJSONBytes(inline, file)
	if err != nil {
		return nil, err
	}
	if len(bytes.Trim(raw, jsonWhitespace)) == 0 {
		return nil, &LocalInputError{Code: CodeJSONInputRequired, command: command, jsonKind: kind}
	}
	return raw, nil
}

func optionalJSONBytes(inline, file string) ([]byte, error) {
	raw, err := loadJSONBytes(inline, file)
	if err != nil {
		return nil, err
	}
	if len(bytes.Trim(raw, jsonWhitespace)) == 0 {
		return []byte("{}"), nil
	}
	return raw, nil
}

func unmarshalJSONUseNumber(data []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		if err == nil {
			return fmt.Errorf("multiple JSON values")
		}
		return err
	}
	return nil
}

// unmarshalProductJSON preserves protobuf JSON values, including explicit null.
// Unknown input fields remain ignored, as with the ordinary CLI JSON loader.
func unmarshalProductJSON(data []byte, target proto.Message) error {
	return (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(data, target)
}

func loadJSONFile[T any](path string) (T, error) {
	return decodeJSONFile[T](loadJSONBytes("", path))
}

func loadRequiredJSONFile[T any](path, command string) (T, error) {
	return decodeJSONFile[T](requireJSONBytesFor(command, "", path, jsonFile))
}

func decodeJSONFile[T any](data []byte, err error) (T, error) {
	var value T
	if err != nil {
		return value, err
	}
	err = json.Unmarshal(data, &value)
	return value, err
}

// resolveDSLYAMLInput resolves a --dsl-yaml flag value into YAML content.
// Supported forms: inline YAML (passed through unchanged), "@<path>" for an
// explicit file, "@-" for stdin, and a bare value that names an existing file.
// A bare value that parses as a YAML mapping keeps the inline form; a bare
// value that neither parses as a YAML mapping nor names an existing file is
// rejected locally with the mistaken input echoed, instead of reaching the
// server as a malformed document.
func resolveDSLYAMLInput(value string) (string, error) {
	if strings.HasPrefix(value, "@") {
		target := strings.TrimPrefix(value, "@")
		var data []byte
		var err error
		if target == "-" {
			data, err = io.ReadAll(os.Stdin)
		} else {
			data, err = os.ReadFile(target)
		}
		if err != nil {
			return "", fmt.Errorf("--dsl-yaml file input %q cannot be read: %w", target, err)
		}
		return string(data), nil
	}
	isInline, yamlErr := parsesAsYAMLMapping(value)
	if value == "" || isInline {
		return value, nil
	}
	if info, err := os.Stat(value); err == nil && !info.IsDir() {
		data, err := os.ReadFile(value)
		if err != nil {
			return "", fmt.Errorf("--dsl-yaml file input %q cannot be read: %w", value, err)
		}
		return string(data), nil
	}
	preview := echoFlagInput(value)
	if yamlErr != nil {
		return "", fmt.Errorf("--dsl-yaml value is neither inline YAML (parse error: %v) nor a readable file: %s (pass inline YAML, @path, or @- for stdin)", yamlErr, preview)
	}
	return "", fmt.Errorf("--dsl-yaml value is neither inline YAML nor a readable file: %s (pass inline YAML, @path, or @- for stdin)", preview)
}

// echoFlagInput renders a flag value in error messages. Quoting escapes
// newlines so multiline input stays on one line, and long input is truncated;
// short single-line values such as mistyped paths echo in full.
func echoFlagInput(value string) string {
	const limit = 400
	quoted := fmt.Sprintf("%q", value)
	if len(quoted) > limit {
		return quoted[:limit-3] + "..."
	}
	return quoted
}

// parsesAsYAMLMapping reports whether value parses as a YAML document whose
// root is a mapping. Workflow DSL is always a mapping document, so scalar or
// sequence parses are not treated as inline workflow YAML. The parse error is
// returned alongside so callers can surface it when the input is rejected.
func parsesAsYAMLMapping(value string) (bool, error) {
	var document any
	if err := yaml.Unmarshal([]byte(value), &document); err != nil {
		return false, err
	}
	_, ok := document.(map[string]any)
	return ok, nil
}

func splitCSV(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// parseIntCSV parses a comma-separated integer flag and rejects malformed entries
// instead of silently dropping them.
func parseIntCSV(flagName, s string) ([]int, error) {
	parts := splitCSV(s)
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil, fmt.Errorf("--%s: %q is not an integer", flagName, p)
		}
		out = append(out, n)
	}
	return out, nil
}

func parseInt64CSV(s string) ([]int64, error) {
	parts := splitCSV(s)
	out := make([]int64, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.ParseInt(p, 10, 64)
		if err != nil {
			return nil, errors.New("CLI_INVALID_INT64_CSV")
		}
		out = append(out, n)
	}
	return out, nil
}

func writeStream(r io.Reader, outPath string) error {
	var w io.Writer = os.Stdout
	if outPath != "" {
		f, err := os.Create(outPath)
		if err != nil {
			return err
		}
		defer f.Close()
		w = f
	}
	_, err := io.Copy(w, r)
	return err
}

func providerBackendService(ctx *Context, workspaceID, kind string) *sdk.ProviderBackendService {
	models := ctx.Client.Models(workspaceID)
	switch strings.ToLower(kind) {
	case "embedding":
		return models.EmbeddingBackends()
	case "parser":
		return models.ParserBackends()
	default:
		return models.LLMBackends()
	}
}

// silence unused in some build tags / empty domains
var (
	_ = bytes.NewReader
	_ = fmt.Sprintf
)

func setSDKCommandUsage(fs *flag.FlagSet) {
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: moi-cli %s [options]\n\nOptions:\n", fs.Name())
		fs.PrintDefaults()
	}
}

// runWorkspaceRequest resolves the command's scope after flag parsing and keeps
// SDK errors intact. Nil results represent writes with no printable payload.
func runWorkspaceRequest(ctx *Context, fs *flag.FlagSet, args []string, workspaceID *string, invoke func(string) (any, error)) error {
	setSDKCommandUsage(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	wid, err := resolveWorkspaceID(ctx, *workspaceID)
	if err != nil {
		return err
	}
	result, err := invoke(wid)
	if err != nil || result == nil {
		return err
	}
	return printJSONOrTable(ctx, result, func() error { return printJSON(result) })
}

// flag reports an unknown option as a parser error. Keep the removed option out
// of FlagSet so it is never advertised or recognized as a supported option.
func parseNamedTableFlags(flags *flag.FlagSet, args []string, replacement string) error {
	return parseRemovedTableFlag(flags, args, "table-ids", replacement)
}

func parseRemovedTableFlag(flags *flag.FlagSet, args []string, removed, replacement string) error {
	return parseRemovedTableFlags(flags, args, replacement, removed)
}

func parseRemovedTableFlags(flags *flag.FlagSet, args []string, replacement string, removed ...string) error {
	output := flags.Output()
	var diagnostics bytes.Buffer
	flags.SetOutput(&diagnostics)
	err := flags.Parse(args)
	flags.SetOutput(output)
	for _, name := range removed {
		if err != nil && err.Error() == "flag provided but not defined: -"+name {
			return fmt.Errorf("--%s is no longer supported. Use %s", name, replacement)
		}
	}
	_, _ = diagnostics.WriteTo(output)
	return err
}
