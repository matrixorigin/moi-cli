package commands

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	sdk "github.com/matrixorigin/moi-go-sdk/v5"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/structpb"
)

const knowledgeMarkdownGuidance = "This Markdown result locates text and has no citation indices. Use search with the same source and a focused keyword, then cite the search result's path and INDEX."

// Put usable local locators and inspection commands before potentially large
// evidence text. A model receiving a bounded tool view can then read the saved
// result without inferring its schema from a clipped preview.
type knowledgeResultSummary struct {
	Path            string                  `json:"path"`
	TableCount      any                     `json:"table_count,omitempty"`
	Available       *bool                   `json:"available,omitempty"`
	ResultPreview   map[string]any          `json:"result_preview,omitempty"`
	ReadingPath     string                  `json:"reading_path,omitempty"`
	ReadCommands    map[string][]string     `json:"read_commands,omitempty"`
	Output          map[string]any          `json:"output,omitempty"`
	ReceiptIndices  []int                   `json:"receipt_indices,omitempty"`
	NextAction      string                  `json:"next_action,omitempty"`
	Guidance        string                  `json:"guidance,omitempty"`
	LocalAnalysis   map[string]any          `json:"local_analysis,omitempty"`
	NextRead        [][]string              `json:"next_read,omitempty"`
	Accepted        *bool                   `json:"accepted,omitempty"`
	Coverage        string                  `json:"coverage,omitempty"`
	ReadingOrder    string                  `json:"reading_order,omitempty"`
	SourcePage      any                     `json:"source_page,omitempty"`
	Rerank          any                     `json:"rerank,omitempty"`
	RerankSummary   *knowledgeRerankSummary `json:"rerank_summary,omitempty"`
	EvidenceIndex   *int                    `json:"evidence_index,omitempty"`
	Metadata        map[string]string       `json:"metadata,omitempty"`
	CallID          string                  `json:"call_id"`
	Bytes           int                     `json:"bytes"`
	RowCount        any                     `json:"row_count,omitempty"`
	ChunkCount      any                     `json:"chunk_count,omitempty"`
	Routes          any                     `json:"routes,omitempty"`
	EvidencePreview string                  `json:"evidence_preview,omitempty"`
}

type knowledgeRerankSummary struct {
	Groups   int `json:"groups"`
	Degraded int `json:"degraded"`
}

type knowledgeSourceSelection struct {
	pathIndex int
	indices   []int
	quote     string
}

func addKnowledgeQuoteFlag(fs *flag.FlagSet, previous *[]string, selections *[]knowledgeSourceSelection) {
	fs.Func("quote", "Exact text from one inspected passage in the preceding --from file; repeat --quote or --from/--quote. Register multiple passages with read-evidence --local-read.", func(value string) error {
		*selections = append(*selections, knowledgeSourceSelection{pathIndex: len(*previous) - 1, quote: value})
		return nil
	})
}

// runKnowledgeRuntime keeps JSON evidence local. --from resolves opaque IDs
// programmatically from a previous result, so the model never retypes them.
func runKnowledgeRuntime(ctx *Context, operation string, args []string) error {
	callCtx := context.Background()
	fs := flag.NewFlagSet("semantic-model "+operation, flag.ContinueOnError)
	var body proto.Message
	var localRead bool
	inlineReadIndex := -1
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: moi-cli semantic-model %s [options]\n\nKnowledge operation using workspace Product permissions.\n\nOptions:\n", operation)
		visible := flag.NewFlagSet(fs.Name(), flag.ContinueOnError)
		visible.SetOutput(os.Stderr)
		fs.VisitAll(func(value *flag.Flag) {
			if KnowledgeRuntimeFlagSupported(operation, value.Name) {
				visible.Var(value.Value, value.Name, value.Usage)
				visible.Lookup(value.Name).DefValue = value.DefValue
			}
		})
		visible.PrintDefaults()
		if operation == "find-files" {
			fmt.Fprintln(os.Stderr, "\nFind documents by a filename fragment. Example: moi-cli semantic-model find-files --knowledge-base-id 42 --query 'annual report'.")
			fmt.Fprintln(os.Stderr, "For document content, use semantic-model search. To browse sources with Product permissions, use semantic-model list-sources-page.")
		}
		if operation == "search" {
			fmt.Fprintln(os.Stderr, "With --output, use evidence_preview directly. Cite supporting passages with --from path and their original INDEX values. When present, read_commands.passage points to the first partially displayed passage; run it only if its omitted content is needed. For another passage, use its original INDEX. Citations validate source identity, not read registration. Search again for missing facts; omitted candidates do not require file inspection.")
			fmt.Fprintln(os.Stderr, "\nKeyword flags default to max_hits=8, before=2, after=1. JSON input follows SDK field defaults: include max_hits for keyword searches and explicit bounds when needed. Table bodies stay intact; neighboring source text is carried separately in source_context.")
		}
		if operation == "read-evidence" {
			fmt.Fprintln(os.Stderr, "\nRead one passage per server call with one --from and one --index. Dispatch separate Bash calls together for independent passages. Read output.passages[0].content with table_context and source_context when present, including with --output. Use read_commands.content only when the window cannot be displayed inline. With --output, use the saved path and --index 0 to continue a window with has_more. Use --local-read with multiple selectors to register complete passages already inspected.")
		}
		if operation == "list-passages" {
			fmt.Fprintln(os.Stderr, "\nBrowse indexed passages from one source. Start with --source-name NAME. Continue a saved source page with --next-from PAGE.")
			fmt.Fprintln(os.Stderr, "For a missing fact, use search in the same source. Use read-evidence for a known passage.")
		}
		if operation == "search-document" || operation == "read-document" {
			fmt.Fprintln(os.Stderr, "\nUse --from with a saved search result for one document. If it contains several documents, also pass the desired passage's --index.")
			fmt.Fprintln(os.Stderr, "\n"+knowledgeMarkdownGuidance)
		}
		fmt.Fprintln(os.Stderr, "\nTyped JSON fields for --json / --json-file:")
		fields := body.ProtoReflect().Descriptor().Fields()
		for i := range fields.Len() {
			field := fields.Get(i)
			if !knowledgeRuntimeJSONFieldSupported(operation, string(field.Name())) {
				continue
			}
			kind := field.Kind().String()
			if field.IsList() {
				kind = "array<" + kind + ">"
			}
			fmt.Fprintf(os.Stderr, "  %s: %s\n", field.Name(), kind)
			if field.Name() == "source_page" {
				selectors := field.Message().Fields()
				for j := range selectors.Len() {
					selector := selectors.Get(j)
					fmt.Fprintf(os.Stderr, "    source_page.%s: %s\n", selector.Name(), selector.Kind())
				}
			}
		}
	}
	inline := fs.String("json", "", "Typed request JSON")
	input := fs.String("json-file", "", "Typed request JSON file")
	output := fs.String("output", "", "Write the complete result to a new local file")
	var previous []string
	fs.Func("from", "Saved inventory, evidence result or previous source page (repeatable for citations)", func(path string) error {
		previous = append(previous, path)
		return nil
	})
	var selections []knowledgeSourceSelection
	var quotedSelections []knowledgeSourceSelection
	fs.Func("index", "Zero-based index in the preceding --from file. Repeat for citation or --local-read registration.", func(value string) error {
		index, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("CLI_KNOWLEDGE_INPUT_INVALID: --index expects one integer")
		}
		if index < 0 {
			return fmt.Errorf("CLI_KNOWLEDGE_INDEX_OUT_OF_RANGE: %d", index)
		}
		pathIndex := len(previous) - 1
		if pathIndex < 0 {
			return fmt.Errorf("CLI_KNOWLEDGE_INPUT_INVALID: put --index after its --from file")
		}
		if len(selections) == 0 || selections[len(selections)-1].pathIndex != pathIndex {
			selections = append(selections, knowledgeSourceSelection{pathIndex: pathIndex})
		}
		last := &selections[len(selections)-1]
		last.indices = append(last.indices, index)
		return nil
	})
	requestID := fs.String("request-id", "", "Stable ID for replay of this exact request")
	var knowledgeBaseIDs []int64
	var sourceName, nextPagePath string
	var ws *sdk.KnowledgeService
	var call func(context.Context) (*sdk.KnowledgeRuntimeResult, error)
	switch operation {
	case "find-files":
		v := &sdk.KnowledgeFindFilesRequest{}
		fs.StringVar(&v.Query, "query", "", "Non-blank filename fragment (required here or as query in typed JSON)")
		body = v
		call = func(c context.Context) (*sdk.KnowledgeRuntimeResult, error) { return ws.FindFiles(c, v) }
	case "search":
		v := &sdk.KnowledgeSearchRequest{MaxHits: 8, Before: 2, After: 1}
		fs.StringVar(&sourceName, "source-name", "", "Resolve exactly one selected source by filename query")
		fs.BoolVar(&v.FulltextOnly, "fulltext-only", false, "Use full-text index matching without embedding or vector candidates")
		fs.Func("keyword", "One retrieval phrase. Repeat --keyword for more phrases.", knowledgeKeywordFlag(&v.Keywords))
		fs.Func("max-hits", "Candidate limit per query, retrieval route and index group (default 8); merged results and neighboring passages may exceed it", func(value string) error {
			n, err := strconv.ParseInt(value, 10, 32)
			if err != nil || n < 0 {
				return fmt.Errorf("CLI_KNOWLEDGE_INPUT_INVALID: max-hits out of range")
			}
			v.MaxHits = int32(n)
			return nil
		})
		body = v
		call = func(c context.Context) (*sdk.KnowledgeRuntimeResult, error) { return ws.Search(c, v) }
	case "list-passages":
		v := &sdk.KnowledgeSearchRequest{SourcePage: new(sdk.KnowledgeSourcePage)}
		fs.StringVar(&sourceName, "source-name", "", "Resolve exactly one selected source by filename query for the first page")
		fs.StringVar(&nextPagePath, "next-from", "", "Continue from a saved source page JSON")
		fs.Func("page-size", "Enabled text passages per page (default 20, maximum 100)", knowledgePageSizeFlag(v.SourcePage))
		body = v
		call = func(c context.Context) (*sdk.KnowledgeRuntimeResult, error) { return ws.Search(c, v) }
	case "read-source":
		v := &sdk.KnowledgeSearchRequest{SourcePage: &sdk.KnowledgeSourcePage{PageSize: 100}}
		fs.StringVar(&sourceName, "source-name", "", "Resolve exactly one selected source by filename query")
		fs.Func("page-size", "Enabled text passages per page (default 100, maximum 100)", knowledgePageSizeFlag(v.SourcePage))
		body = v
		call = func(c context.Context) (*sdk.KnowledgeRuntimeResult, error) { return readKnowledgeSource(c, ws, v) }
	case "read-document":
		v := &sdk.KnowledgeReadDocumentRequest{}
		body = v
		call = func(c context.Context) (*sdk.KnowledgeRuntimeResult, error) { return ws.ReadDocument(c, v) }
	case "search-document":
		v := &sdk.KnowledgeSearchDocumentRequest{}
		fs.StringVar(&v.Query, "query", "", "Text to find within parsed Markdown")
		body = v
		call = func(c context.Context) (*sdk.KnowledgeRuntimeResult, error) { return ws.SearchDocument(c, v) }
	case "search-images":
		v := &sdk.KnowledgeSearchImagesRequest{}
		fs.StringVar(&v.QueryText, "query", "", "Description of visual evidence")
		body = v
		call = func(c context.Context) (*sdk.KnowledgeRuntimeResult, error) { return ws.SearchImages(c, v) }
	case "read-evidence":
		addKnowledgeQuoteFlag(fs, &previous, &quotedSelections)
		v := &sdk.KnowledgeReadEvidenceRequest{}
		fs.BoolVar(&localRead, "local-read", false, "Register a complete locally inspected passage; verify its digest against stored retrieval evidence")
		body = v
		call = func(c context.Context) (*sdk.KnowledgeRuntimeResult, error) { return ws.ReadEvidence(c, v) }
	case "describe-tables":
		v := &sdk.KnowledgeDescribeTablesRequest{}
		fs.Func("keyword", "One schema keyword or phrase. Repeat --keyword for more phrases.", knowledgeKeywordFlag(&v.Keywords))
		body = v
		call = func(c context.Context) (*sdk.KnowledgeRuntimeResult, error) { return ws.DescribeTables(c, v) }
	case "query":
		v := &sdk.KnowledgeQueryRequest{}
		body = v
		call = func(c context.Context) (*sdk.KnowledgeRuntimeResult, error) { return ws.Query(c, v) }
	case "cite":
		addKnowledgeQuoteFlag(fs, &previous, &quotedSelections)
		v := &sdk.KnowledgeCiteRequest{CompleteReadRequirements: true}
		body = v
		call = func(c context.Context) (*sdk.KnowledgeRuntimeResult, error) { return ws.Cite(c, v) }
	default:
		return fmt.Errorf("CLI_KNOWLEDGE_OPERATION_INVALID")
	}
	knowledgeBaseField := body.ProtoReflect().Descriptor().Fields().ByName("knowledge_base_ids")
	if knowledgeBaseField != nil {
		fs.Func("knowledge-base-id", "Knowledge base ID; repeat to select multiple knowledge bases", func(value string) error {
			id, err := strconv.ParseInt(value, 10, 64)
			if err != nil || id <= 0 {
				return fmt.Errorf("CLI_KNOWLEDGE_INPUT_INVALID: knowledge-base-id expects a positive integer")
			}
			knowledgeBaseIDs = append(knowledgeBaseIDs, id)
			return nil
		})
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		if operation == "search" || operation == "describe-tables" {
			return fmt.Errorf("CLI_KNOWLEDGE_INPUT_INVALID: unexpected positional queries; use --keyword for each query")
		}
		return fmt.Errorf("CLI_KNOWLEDGE_INPUT_INVALID: unexpected positional arguments; use --help for supported flags")
	}
	if *inline != "" && *input != "" {
		return fmt.Errorf("CLI_KNOWLEDGE_INPUT_INVALID")
	}
	if len(quotedSelections) > 0 && len(selections) > 0 {
		return &sdk.Error{Code: "CLI_KNOWLEDGE_INPUT_INVALID", Message: "Use either --index or --quote for every --from file in one command."}
	}
	if len(selections) > 0 && len(selections) != len(previous) {
		return fmt.Errorf("CLI_KNOWLEDGE_INPUT_INVALID: place one or more --index options after each --from file")
	}
	var flagErr error
	fs.Visit(func(value *flag.Flag) {
		if (value.Name == "source-name" || value.Name == "next-from") && strings.TrimSpace(value.Value.String()) == "" && flagErr == nil {
			flagErr = fmt.Errorf("CLI_KNOWLEDGE_INPUT_INVALID: %s must not be empty", value.Name)
		}
		if !KnowledgeRuntimeFlagSupported(operation, value.Name) && flagErr == nil {
			flagErr = fmt.Errorf("CLI_KNOWLEDGE_FLAG_NOT_APPLICABLE: --%s for %s", value.Name, operation)
		}
	})
	if flagErr != nil {
		return flagErr
	}
	if len(quotedSelections) > 0 {
		// 引句属于最近一个 --from，每个显式指定的文件都必须有选择。
		lastPath := -1
		for _, selection := range quotedSelections {
			if selection.pathIndex < 0 || selection.pathIndex > lastPath+1 || strings.TrimSpace(selection.quote) == "" {
				return &sdk.Error{Code: "CLI_KNOWLEDGE_INPUT_INVALID", Message: "Follow every --from file with one or more non-empty --quote values."}
			}
			lastPath = selection.pathIndex
		}
		if lastPath != len(previous)-1 {
			return &sdk.Error{Code: "CLI_KNOWLEDGE_INPUT_INVALID", Message: "Follow each --from with one or more --quote values."}
		}
	}
	if operation == "read-evidence" && !localRead && (len(previous) > 1 || len(quotedSelections) > 1 || (len(selections) == 1 && len(selections[0].indices) > 1)) {
		return &sdk.Error{Code: "CLI_KNOWLEDGE_INPUT_INVALID", Message: "Read one passage per server call with one --from and one --index or --quote. Dispatch separate Bash calls together for independent passages."}
	}
	wsID, err := resolveWorkspaceID(ctx, "")
	if err != nil {
		return err
	}
	ws = ctx.Client.Knowledge(wsID)
	raw, err := loadJSONBytes(*inline, *input)
	if err != nil {
		return err
	}
	if len(raw) > 0 {
		if search, ok := body.(*sdk.KnowledgeSearchRequest); ok {
			// Constructor defaults belong to flag-only search. JSON parameters
			// must not acquire a conflicting keyword window in source-page mode.
			search.Before, search.After = 0, 0
			maxHitsSet := false
			fs.Visit(func(value *flag.Flag) {
				if value.Name == "max-hits" {
					maxHitsSet = true
				}
			})
			if !maxHitsSet {
				search.MaxHits = 0
			}
		}
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(body); err != nil {
			return fmt.Errorf("CLI_KNOWLEDGE_INPUT_INVALID: %w", err)
		}
		var extra any
		if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
			return fmt.Errorf("CLI_KNOWLEDGE_INPUT_INVALID")
		}
	}
	if find, ok := body.(*sdk.KnowledgeFindFilesRequest); ok && strings.TrimSpace(find.GetQuery()) == "" {
		return &sdk.Error{Code: "CLI_KNOWLEDGE_INPUT_INVALID", Message: "Provide a non-blank filename fragment with --query or the JSON query field."}
	}
	if len(knowledgeBaseIDs) > 0 {
		ids := body.ProtoReflect().Mutable(knowledgeBaseField).List()
		if ids.Len() > 0 {
			return fmt.Errorf("CLI_KNOWLEDGE_INPUT_INVALID: provide knowledge base IDs as flags or in JSON")
		}
		for _, id := range knowledgeBaseIDs {
			ids.Append(protoreflect.ValueOfInt64(id))
		}
	}
	field := body.ProtoReflect().Descriptor().Fields().ByName("request_id")
	existing := body.ProtoReflect().Get(field).String()
	if *requestID != "" && existing != "" && *requestID != existing {
		return fmt.Errorf("CLI_KNOWLEDGE_REQUEST_ID_CONFLICT")
	}
	if existing == "" {
		id := *requestID
		if id == "" {
			id = "kb_" + rand.Text()
		}
		body.ProtoReflect().Set(field, protoreflect.ValueOfString(id))
	}
	if nextPagePath != "" {
		if sourceName != "" || len(raw) > 0 {
			return &sdk.Error{Code: "CLI_KNOWLEDGE_INPUT_INVALID", Message: "Use one source selector: --source-name for the first page, --next-from to continue, or a typed JSON request."}
		}
		result, err := loadKnowledgeResult(nextPagePath, "--next-from")
		if err != nil {
			return err
		}
		page, ok := result.GetOutput().AsMap()["source_page"]
		if !ok {
			return &sdk.Error{Code: "CLI_KNOWLEDGE_INPUT_INVALID", Message: "--next-from requires a saved source page. Start with --source-name NAME."}
		}
		if err := applyKnowledgeSourceContinuation(body.(*sdk.KnowledgeSearchRequest).SourcePage, page); err != nil {
			return err
		}
	}
	if sourceName != "" {
		request := body.(*sdk.KnowledgeSearchRequest)
		page := request.GetSourcePage()
		if operation == "read-source" && page == nil {
			return fmt.Errorf("CLI_KNOWLEDGE_INPUT_INVALID: read-source requires an initial source selector")
		}
		if len(previous) != 0 || len(request.FileIds) != 0 || request.SemanticModelId != 0 || request.VolumeId != "" || request.SourceName != nil || (operation == "search" && page != nil) || page.GetFileId() != "" || page.GetSemanticModelId() != 0 || page.GetCursor() != "" {
			return fmt.Errorf("CLI_KNOWLEDGE_INPUT_INVALID: source-name cannot be combined with another source selector")
		}
		if operation == "search" && len(request.KnowledgeBaseIds) > 0 {
			// Explicit knowledge bases use Product authorization. A request with a
			// verified task grant has no explicit knowledge base IDs.
			request.SourceName = &sourceName
		} else if err := selectKnowledgeNamedSource(callCtx, ws, request, sourceName); err != nil {
			return err
		}
	}
	if operation == "list-passages" {
		page := body.(*sdk.KnowledgeSearchRequest).GetSourcePage()
		if page.GetSemanticModelId() <= 0 || page.GetFileId() == "" {
			return &sdk.Error{Code: "CLI_KNOWLEDGE_INPUT_INVALID", Message: "Provide --source-name NAME for the first page or --next-from PAGE to continue. A typed request must identify the source in source_page."}
		}
	}
	if read, ok := body.(*sdk.KnowledgeReadEvidenceRequest); ok && read.LocalReads != nil && (len(previous) > 0 || len(selections) > 0 || localRead) {
		return fmt.Errorf("CLI_KNOWLEDGE_INPUT_INVALID: local_reads cannot be combined with saved-result selectors")
	}
	if len(quotedSelections) > 0 {
		reads, err := applyKnowledgeQuotes(body, previous, quotedSelections, localRead)
		if err != nil {
			return err
		}
		if len(reads) > 0 {
			call = func(c context.Context) (*sdk.KnowledgeRuntimeResult, error) {
				return registerKnowledgeReads(c, ws, body.(*sdk.KnowledgeReadEvidenceRequest).RequestId, reads)
			}
		}
	} else if len(previous) > 0 {
		if _, cite := body.(*sdk.KnowledgeCiteRequest); cite {
			for i := range previous {
				var indices []int
				if len(selections) > 0 {
					indices = selections[i].indices
				}
				if err := knowledgeRequestFromResult(body, previous[i:i+1], -1, indices, localRead); err != nil {
					return err
				}
			}
		} else if read, ok := body.(*sdk.KnowledgeReadEvidenceRequest); ok && len(selections) > 0 && (len(selections) > 1 || len(selections[0].indices) > 1) {
			var reads []knowledgeRead
			for i, selection := range selections {
				input, err := loadKnowledgeResult(previous[i], "--from")
				if err != nil {
					return err
				}
				candidates, err := knowledgeResultCandidates(read, input)
				if err != nil {
					return err
				}
				for _, n := range selection.indices {
					request := proto.Clone(read).(*sdk.KnowledgeReadEvidenceRequest)
					if err := applyKnowledgeCandidates(request, candidates, n, nil, localRead); err != nil {
						return err
					}
					reads = append(reads, knowledgeRead{index: n, request: request})
				}
			}
			call = func(c context.Context) (*sdk.KnowledgeRuntimeResult, error) {
				return registerKnowledgeReads(c, ws, read.RequestId, reads)
			}
		} else {
			index := -1
			if len(selections) > 0 {
				if len(selections) != 1 || len(selections[0].indices) != 1 {
					return fmt.Errorf("CLI_KNOWLEDGE_INPUT_INVALID: this operation accepts one --from file and one --index")
				}
				index = selections[0].indices[0]
				inlineReadIndex = index
			}
			if err := knowledgeRequestFromResult(body, previous, index, nil, localRead); err != nil {
				return err
			}
		}
	} else if localRead {
		return fmt.Errorf("CLI_KNOWLEDGE_INPUT_INVALID: --local-read requires --from and --index")
	}
	result, err := call(callCtx)
	if err != nil {
		return err
	}
	out := result.GetOutput().AsMap()
	accepted, hasSelection := out["accepted"]
	if result.GetFailed() && (operation != "cite" || !hasSelection || accepted != false) {
		return writeKnowledgeFailure(result)
	}
	var citationMetadata map[string]string
	if id := result.GetMetadata().GetFields()["citation_receipt_id"].GetStringValue(); operation == "cite" && id != "" {
		citationMetadata = map[string]string{"citation_receipt_id": id}
	}
	if operation == "cite" && accepted == true && *output == "" {
		sources, _ := out["sources"].([]any)
		locations := make([]map[string]any, 0, len(sources))
		for _, value := range sources {
			if source, ok := value.(map[string]any); ok {
				if source["type"] == "sql_table" {
					// SQL citations identify the executed query and its result artifact.
					locations = append(locations, source)
					continue
				}
				location := make(map[string]any)
				for _, key := range []string{"type", "file_name", "pages", "label", "database", "table", "start_ms", "end_ms"} {
					if value, ok := source[key]; ok {
						location[key] = value
					}
				}
				locations = append(locations, location)
			}
		}
		receipt := map[string]any{
			"call_id": result.GetCallId(),
			"output": map[string]any{
				"accepted": true, "ok": true, "selected": true,
				"source_count": len(locations), "sources": locations,
			},
		}
		if citationMetadata != nil {
			receipt["metadata"] = citationMetadata
		}
		return json.NewEncoder(os.Stdout).Encode(receipt)
	}
	data, err := (protojson.MarshalOptions{UseProtoNames: true, Indent: "  "}).Marshal(result)
	if err != nil {
		return err
	}
	incomplete := hasSelection && accepted == false
	var readFrom string
	if len(previous) == 1 {
		readFrom = previous[0]
	}
	destination := *output
	if destination == "" && (len(data) > 32<<10 || incomplete || operation == "read-source") {
		if result.GetCallId() == "" || strings.ContainsAny(result.GetCallId(), "/\\\x00") {
			return fmt.Errorf("CLI_KNOWLEDGE_RESULT_INVALID")
		}
		destination = filepath.Join("kb-results", result.GetCallId()+".json")
	}
	if destination != "" {
		if err := writeCommandResultFile(destination, data, false); err != nil {
			return err
		}
		summary := knowledgeResultSummary{Path: destination, Bytes: len(data), CallID: result.GetCallId(), Metadata: citationMetadata}
		if operation == "search-document" || operation == "read-document" {
			summary.Guidance = knowledgeMarkdownGuidance
		}
		if operation == "query" {
			out := result.GetOutput().AsMap()
			if available, ok := out["available"].(bool); ok && !available {
				summary.Available = &available
				summary.NextAction, _ = out["next_action"].(string)
				summary.ReadCommands = map[string][]string{
					"result": {"jq", "--", ".output | {available,next_action}", destination},
				}
			} else {
				summary.ResultPreview = knowledgeSQLResultPreview(out)
				summary.ReadCommands = map[string][]string{
					"result": {"jq", "--", ".output | {artifact_id,columns,rows,row_count,truncated,table_names,semantic_keys_used}", destination},
					"query":  {"jq", "--", ".output | {sql,table_names,semantic_keys_used}", destination},
				}
				if blocks, ok := out["query_blocks"].([]any); ok && len(blocks) > 0 {
					summary.ReadCommands["query_block_index"] = []string{"jq", "-c", "--", ".output.query_blocks[] | {id,cte,set_group,branch,relations}", destination}
					summary.ReadCommands["query_blocks"] = []string{"jq", "-c", "--", ".output.query_blocks[]", destination}
				}
				if repairs, ok := out["sql_repairs"].([]any); ok && len(repairs) > 0 {
					summary.ReadCommands["sql_repairs"] = []string{"jq", "-c", "--", ".output.sql_repairs[]", destination}
				}
				summary.ReadCommands["cite"] = []string{"moi-cli", "semantic-model", "cite", "--from", destination}
				summary.NextAction = "assess_requested_facts"
				summary.Guidance = "result_preview preserves complete cells; preview_complete describes only this preview, while truncated describes the SQL result. Use read_commands.result for returned rows. For long SQL, query_block_index locates CTEs and set branches; inspect only the needed output.query_blocks record by its id. Blocks describe SELECT clauses, not schema validity, inferred time units or business correctness; outer set ORDER BY/LIMIT remain in the executed sql. Use query for that exact executed SQL and provenance. If sql_repairs is available, the owner already applied those exact source edits; do not rerun a successful query to repair it again. Full data remains in path."
			}
		}
		if operation == "describe-tables" {
			if tables, ok := result.GetOutput().AsMap()["tables"].([]any); ok {
				summary.TableCount = len(tables)
			}
			entries := "[.output.tables[]?.semantic_entries[]?] | unique | .[]"
			summary.ReadCommands = map[string][]string{
				"tables":             {"jq", "--", ".output.tables | map(.name)", destination},
				"schema":             {"jq", "--", ".output.tables | map({name,columns,ddl})", destination},
				"schema_fields":      {"jq", "-c", "--", ".output.tables[] | {name,columns}", destination},
				"standard_questions": {"jq", "--", entries + " | select(.kind == \"standard_qa\") | {domain,kind,key_name,question,similar_questions,description,usage_mode}", destination},
				"business_rules":     {"jq", "--", entries + " | select(.kind == \"business_rule\")", destination},
			}
			summary.NextAction = "inspect_schema_metadata"
			summary.Guidance = "Use read_commands to inspect the exact table inventory and distinct semantic definitions without dumping every schema or long SQL. Identical definitions recur under related tables; distinct definitions with the same key remain separate. Full standard-question SQL stays in output.tables[].semantic_entries[].sql in the saved file: extract the applicable query directly. Schema metadata describes scope, not a business-value result."
		}
		if operation == "find-files" {
			summary.ReadCommands = map[string][]string{
				"files": {"jq", "--", ".output.files | to_entries[] | {index: .key, file_name: .value.file_name}", destination},
			}
			summary.NextAction = "select_source"
			summary.Guidance = "Inspect read_commands.files, then use --from with this saved local path and --index with the chosen inventory index for search or read-source. --from never accepts a document name or file ID. Inventory entries locate sources; they are not evidence."
		}
		if operation == "read-source" || ((operation == "search" || operation == "list-passages") && len(result.GetArtifacts()) > 0) {
			view, err := knowledgeReadingView(result, destination, operation == "read-source")
			if err != nil {
				return err
			}
			if err := writeCommandResultFile(destination+".txt", view.text, false); err != nil {
				return err
			}
			summary.ReadingPath, summary.ReadingOrder = destination+".txt", view.order
			summary.ReadCommands = map[string][]string{
				"content":  {"cat", "--", summary.ReadingPath},
				"evidence": {"jq", "--arg", "from", destination, "--", "[.artifacts[].data.chunks[]?] | to_entries[] | {from:$from,index:.key,file_name:.value.file_name,source_position:(.value | {page_number,chunk_index,chunk_index_scope}),content:.value.content}", destination},
			}
			if operation == "search" {
				summary.ReadingPath, summary.ReadingOrder = "", ""
				summary.ReadCommands = nil
				indices, _ := out["model_view_indices"].([]any)
				chunks, _ := out["chunks"].([]any)
				for _, value := range indices {
					index, ok := value.(float64)
					if !ok || index < 0 || index >= float64(len(chunks)) || math.Trunc(index) != index {
						continue
					}
					chunk, _ := chunks[int(index)].(map[string]any)
					if chunk["content_preview_truncated"] == true {
						summary.ReadCommands = map[string][]string{"passage": {"moi-cli", "semantic-model", "read-evidence", "--from", destination, "--index", strconv.Itoa(int(index))}}
						break
					}
				}
			} else {
				summary.Guidance = "Inspect reading_path or execute read_commands.evidence for complete passages and exact locators. Keep the original from/index when inspecting or filtering. Cite inspected supporting passages with their original --from RESULT and --index selectors, or exact --quote values. No read registration is required. source_position is document order."
			}
			if operation == "read-source" {
				summary.NextAction = "inspect_complete_source"
				if view.hasTables {
					summary.LocalAnalysis = map[string]any{
						"skill_id":           "moi.agent.momo.skill.moi-cli-semantic-model",
						"script":             "scripts/compare_passages.py",
						"base_arguments":     []string{"--source", destination, "--output", destination + ".inspection.json"},
						"required_arguments": []string{"--contains"},
					}
					summary.Guidance = "Inspect prose, prerequisites and executable examples in reading_path; filtered table matches do not replace a complete procedure. For table structure, use local_analysis with the already prepared Skill package; resolve skill_id through skills/index.json only if its path is unknown. Run its script with python3, base_arguments and the REQUIRED --contains followed by a literal source label; repeat --contains for distinct labels. Add --table-layout for table conditions, or --complete-tables for complete table statistics. Inspect matching rows AND narrative text through the returned report queries, instead of repeatedly dumping HTML or guessing JSON fields. Keep each action with its governing condition. Distinguish an incident or requested change from verified configured behavior; sequence alone does not prove success gating. The analysis retains this receipt's from/index pairs; cite only inspected supporting evidence using those pairs."
				}
			} else {
				summary.Coverage = "retrieved_passages_only"
			}
		}
		if entries, ok := result.GetOutput().AsMap()["semantic_entries"].([]any); ok && len(entries) > 0 {
			if summary.ReadCommands == nil {
				summary.ReadCommands = make(map[string][]string)
			}
			summary.ReadCommands["semantic_entries"] = []string{"jq", "--", ".output.semantic_entries[]", destination}
			summary.Guidance += " Read semantic_entries for applicable configured business rules and standard answers, including their source scope and usage_mode, before applying the retrieved passages."
		}
		if operation == "search" {
			out := result.GetOutput().AsMap()
			summary.RowCount, summary.ChunkCount, summary.Routes = out["row_count"], out["chunk_count"], out["routes"]
			// The Knowledge owner already bounds and focuses this preview. Keep
			// it visible without projecting or truncating the complete artifact.
			if preview, ok := result.GetOutput().AsMap()["model_view"].(string); ok && preview != "" {
				summary.EvidencePreview = preview
				if summary.ReadCommands == nil {
					summary.ReadCommands = make(map[string][]string)
				}
			}
		}
		if operation == "read-evidence" {
			out := result.GetOutput().AsMap()
			kind, _ := out["kind"].(string)
			if kind == "knowledge_local_read_batch" {
				reads, _ := out["reads"].([]any) // Created by registerKnowledgeReads.
				receiptIndices := make([]int, len(reads))
				for index := range reads {
					receiptIndices[index] = index
				}
				summary.ReceiptIndices = receiptIndices
				summary.Guidance = "These indices belong to this saved receipt. Choose supporting evidence with --from this path and a repeated --index for cite; input_index refers to the original retrieval file. Do not copy artifact/chunk IDs or use --local-read on a read receipt."
			}
			if _, text := out["content"].(string); text {
				summary.ReadCommands = map[string][]string{
					"content": {"jq", "--", `{index: 0} + .output`, destination},
				}
			}
		}
		if page, ok := result.GetOutput().AsMap()["source_page"]; ok {
			summary.SourcePage = page
		}
		if operation == "search" {
			return printKnowledgeSearchSummary(summary, out)
		}
		summary.Rerank = result.GetOutput().AsMap()["rerank"]
		if incomplete {
			summary.Accepted = new(bool)
			summary.NextAction = "register_inspected_sources_or_read_unseen_evidence"
			summary.Guidance = "If you already inspected complete canonical passages locally, register the supporting original indices with read-evidence --from ORIGINAL_RESULT with one --index per passage and --local-read, then repeat cite. This rejection file contains instructions, not source text; do not use --local-read on it. next_read fetches evidence that has not been inspected. Do not reduce a total's selected sources to avoid reading requirements."
			sources, ok := result.GetOutput().AsMap()["sources"].([]any)
			if !ok {
				return fmt.Errorf("CLI_KNOWLEDGE_RESULT_INVALID")
			}
			for i := range sources {
				summary.NextRead = append(summary.NextRead, []string{"moi-cli", "semantic-model", "read-evidence", "--from", destination, "--index", strconv.Itoa(i)})
			}
		}
		if operation == "read-evidence" && !localRead && !incomplete && knowledgeIsChunkRead(out) {
			if view := knowledgeReadPassageView(readFrom, out, inlineReadIndex); view != nil {
				inline := summary
				inline.Output = view
				inline.ReadCommands = nil
				encoded, err := knowledgeInlineJSON(inline)
				if err != nil {
					return err
				}
				if knowledgeInlineFits(encoded) {
					_, err = os.Stdout.Write(encoded)
					return err
				}
			}
		}
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetEscapeHTML(false)
		if err := encoder.Encode(summary); err != nil {
			return err
		}
	} else {
		if operation == "read-evidence" && knowledgeIsChunkRead(out) && !localRead {
			return printKnowledgeReadPassage(readFrom, result.GetCallId(), out, inlineReadIndex, data)
		}
		if _, err := fmt.Fprintln(os.Stdout, string(data)); err != nil {
			return err
		}
	}
	if incomplete {
		return fmt.Errorf("CLI_KNOWLEDGE_EVIDENCE_INCOMPLETE")
	}
	return nil
}

func printKnowledgeSearchSummary(summary knowledgeResultSummary, output map[string]any) error {
	if rankings, ok := output["rerank"].([]any); ok && len(rankings) > 0 {
		rankingSummary := knowledgeRerankSummary{Groups: len(rankings)}
		for _, value := range rankings {
			ranking, _ := value.(map[string]any)
			if ranking["status"] == "degraded" {
				rankingSummary.Degraded++
			}
		}
		summary.RerankSummary = &rankingSummary
	}
	encoded, err := knowledgeInlineJSON(summary)
	if err != nil {
		return err
	}
	if knowledgeInlineFits(encoded) {
		_, err = os.Stdout.Write(encoded)
		return err
	}
	// Print a locator when the outer Bash encoding cannot carry the full preview.
	// The saved receipt already contains every original passage and ranking outcome.
	fallback := knowledgeResultSummary{Path: summary.Path, CallID: summary.CallID, Bytes: summary.Bytes}
	if chunks, _ := output["chunks"].([]any); len(chunks) > 0 {
		index := 0
		if indices, _ := output["model_view_indices"].([]any); len(indices) > 0 {
			if first, ok := indices[0].(float64); ok && first >= 0 && first < float64(len(chunks)) && math.Trunc(first) == first {
				index = int(first)
			}
		}
		fallback.EvidenceIndex = &index
		fallback.Guidance = "Read the saved evidence with moi-cli semantic-model read-evidence using --from path and --index evidence_index."
	}
	if _, ok := summary.ReadCommands["semantic_entries"]; ok {
		fallback.Guidance += " The saved result's output.semantic_entries contains applicable knowledge rules."
	}
	encoded, err = knowledgeInlineJSON(fallback)
	if err != nil {
		return err
	}
	if !knowledgeInlineFits(encoded) {
		fallback.Path = ""
		fallback.Guidance = "Use the original --output path. " + fallback.Guidance
		encoded, err = knowledgeInlineJSON(fallback)
		if err != nil {
			return err
		}
	}
	_, err = os.Stdout.Write(encoded)
	return err
}

const knowledgeReadPassagesKind = "knowledge_read_passages"

func knowledgeReadPassageView(path string, output map[string]any, inputIndex int) map[string]any {
	content, hasContent := output["content"].(string)
	hasMore, hasWindow := output["has_more"].(bool)
	if !hasContent || !hasWindow {
		return nil
	}
	passage := map[string]any{"content": content, "has_more": hasMore}
	if inputIndex >= 0 {
		passage["input_index"] = inputIndex
	}
	for _, key := range []string{"cursor", "part_index", "markdown_file_id", "artifact_id", "chunk_id", "file_id", "semantic_model_id", "content_chars", "page_number", "table_context", "source_context"} {
		if value, ok := output[key]; ok {
			passage[key] = value
		}
	}
	if hasMore {
		passage["next_cursor"] = output["next_cursor"]
	}
	view := map[string]any{"kind": knowledgeReadPassagesKind, "passages": []map[string]any{passage}}
	if path != "" {
		view["from"] = path
	}
	if fileName, ok := output["file_name"].(string); ok && fileName != "" {
		view["file_name"] = fileName
	}
	return view
}

func printKnowledgeReadPassage(path, callID string, output map[string]any, inputIndex int, fullResult []byte) error {
	encoder := json.NewEncoder(os.Stdout)
	// The Bash result encodes stdout again. Keep HTML table characters literal here.
	encoder.SetEscapeHTML(false)
	view := knowledgeReadPassageView(path, output, inputIndex)
	if view == nil {
		// Other evidence types can carry structured output outside the text window.
		return encoder.Encode(json.RawMessage(fullResult))
	}
	visible := map[string]any{"call_id": callID, "output": view}
	encoded, err := knowledgeInlineJSON(visible)
	if err != nil {
		return err
	}
	if knowledgeInlineFits(encoded) {
		_, err = os.Stdout.Write(encoded)
		return err
	}
	// A row may exceed the inline budget on its own. Keep its full receipt
	// available instead of clipping cells or changing citation provenance.
	directory := filepath.Dir(path)
	file, err := os.CreateTemp(directory, "knowledge-read-*.json")
	if err != nil {
		return err
	}
	name := file.Name()
	if _, err := file.Write(fullResult); err != nil {
		return errors.Join(err, file.Close(), os.Remove(name))
	}
	if err := file.Close(); err != nil {
		return err
	}
	textPath := name + ".txt"
	content, _ := output["content"].(string)
	context, _ := output["table_context"].(string)
	nearby, err := knowledgeSourceContextText(output["source_context"])
	if err != nil {
		return err
	}
	if err := writeCommandResultFile(textPath, []byte(nearby+context+content), false); err != nil {
		return err
	}
	return encoder.Encode(knowledgeResultSummary{
		Path: name, ReadingPath: textPath, CallID: callID, Bytes: len(fullResult),
		ReadCommands: map[string][]string{"content": {"cat", "--", textPath}},
		Guidance:     "Complete evidence is saved in reading_path. Inspect the needed content before citing this receipt with --index 0.",
	})
}

func knowledgeInlineJSON(value any) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func knowledgeInlineFits(encoded []byte) bool {
	// Bash wraps stdout in JSON. Reserve space for its status and metadata
	// within Astra's 8000-character generic tool result budget.
	wrapped, err := json.Marshal(string(encoded))
	return err == nil && utf8.RuneCount(wrapped) <= 7000
}

// Keep small aggregate values ahead of the potentially long SQL and its local
// readers. A preview never clips a cell or alters the complete saved result.
func knowledgeSQLResultPreview(output map[string]any) map[string]any {
	preview := map[string]any{
		"artifact_id": output["artifact_id"], "row_count": output["row_count"],
		"truncated": output["truncated"] == true, "preview_complete": false,
	}
	const budget = 2048
	fits := func() bool {
		raw, err := json.Marshal(preview)
		return err == nil && len(raw) <= budget
	}
	preview["columns"] = output["columns"]
	if !fits() {
		delete(preview, "columns")
		return preview
	}
	rows, ok := output["rows"].([]any)
	if !ok {
		return preview
	}
	selected := make([]any, 0)
	preview["rows"] = selected
	for _, row := range rows {
		preview["rows"] = append(selected, row)
		if !fits() {
			preview["rows"] = selected
			return preview
		}
		selected = preview["rows"].([]any)
	}
	preview["preview_complete"] = true
	return preview
}

type knowledgeCandidate struct {
	ArtifactID  string
	Chunk       map[string]any
	ReadReceipt bool
	SQLResult   bool
}

func loadKnowledgeResult(path, flag string) (*sdk.KnowledgeRuntimeResult, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, &sdk.Error{
				Code:    "CLI_KNOWLEDGE_LOCAL_RESULT_NOT_FOUND",
				Message: "Pass the path to an existing saved local result JSON. Use the path returned by --output.",
				Details: map[string]any{"path": path, "flag": flag, "expected": "saved_local_result_path"},
			}
		}
		return nil, err
	}
	result := &sdk.KnowledgeRuntimeResult{}
	if err = protojson.Unmarshal(raw, result); err != nil || result.GetFailed() {
		return nil, fmt.Errorf("CLI_KNOWLEDGE_RESULT_INVALID: %v", err)
	}
	return result, nil
}

func knowledgeResultCandidates(body proto.Message, result *sdk.KnowledgeRuntimeResult) ([]knowledgeCandidate, error) {
	var candidates []knowledgeCandidate
	_, cite := body.(*sdk.KnowledgeCiteRequest)
	if cite {
		output := result.GetOutput().AsMap()
		id, _ := output["artifact_id"].(string)
		sql, _ := output["sql"].(string)
		_, columns := output["columns"].([]any)
		_, rows := output["rows"].([]any)
		rows = rows || (output["rows"] == nil && output["row_count"] == float64(0))
		if id != "" && sql != "" && columns && rows {
			// SQL evidence is the whole owner-issued query result, not a
			// passage or row index. The gateway still validates this task's
			// durable artifact identity before accepting the citation.
			candidates = append(candidates, knowledgeCandidate{ArtifactID: id, SQLResult: true})
			return candidates, nil
		}
	}
	reads, err := knowledgeResultReads(result.GetOutput().AsMap())
	if err != nil {
		return nil, err
	}
	if reads != nil {
		for _, read := range reads {
			id, _ := read["artifact_id"].(string)
			chunkID, _ := read["chunk_id"].(string)
			if _, _, err := knowledgeResultSourceIdentity(read); err != nil || id == "" || chunkID == "" {
				return nil, fmt.Errorf("CLI_KNOWLEDGE_RESULT_INVALID")
			}
			candidates = append(candidates, knowledgeCandidate{ArtifactID: id, Chunk: read, ReadReceipt: true})
		}
		return candidates, nil
	}
	for _, artifact := range result.GetArtifacts() {
		value := artifact.AsMap()
		data, _ := value["data"].(map[string]any)
		chunks, _ := data["chunks"].([]any)
		for _, raw := range chunks {
			chunk, ok := raw.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("CLI_KNOWLEDGE_RESULT_INVALID")
			}
			id, _ := value["artifact_id"].(string)
			candidates = append(candidates, knowledgeCandidate{ArtifactID: id, Chunk: chunk})
		}
	}
	if files, ok := result.GetOutput().AsMap()["files"].([]any); ok {
		for _, raw := range files {
			file, ok := raw.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("CLI_KNOWLEDGE_RESULT_INVALID")
			}
			candidates = append(candidates, knowledgeCandidate{Chunk: file})
		}
	}
	if _, read := body.(*sdk.KnowledgeReadEvidenceRequest); read {
		// Citation repair receipts carry the owner's exact next read, with
		// the same provenance and cursor as the original reader contract.
		if sources, ok := result.GetOutput().AsMap()["sources"].([]any); ok {
			for _, raw := range sources {
				source, _ := raw.(map[string]any)
				next, _ := source["next_call"].(map[string]any)
				args, ok := next["arguments"].(map[string]any)
				if !ok || (next["tool_id"] != "read_artifact" && next["tool_id"] != "read_artifact_page") {
					return nil, fmt.Errorf("CLI_KNOWLEDGE_RESULT_INVALID")
				}
				id, _ := args["artifact_id"].(string)
				candidates = append(candidates, knowledgeCandidate{ArtifactID: id, Chunk: args})
			}
		}
	}
	if cite && len(candidates) == 0 {
		return nil, &sdk.Error{Code: "CLI_KNOWLEDGE_RESULT_MISSING_RETRIEVAL", Message: "This saved result has no citable passages. Search the same source for evidence, then cite the search result's path and INDEX."}
	}
	return candidates, nil
}

func knowledgeQuoteIndex(candidates []knowledgeCandidate, path, quote string) (int, *sdk.Error) {
	var matches []int
	for i, item := range candidates {
		content, canonical := item.Chunk["content"].(string)
		if canonical && !item.ReadReceipt && item.ArtifactID != "" && strings.Contains(content, quote) {
			matches = append(matches, i)
		}
	}
	if len(matches) == 0 {
		return -1, &sdk.Error{Code: "CLI_KNOWLEDGE_QUOTE_NOT_FOUND", Message: "The exact quote does not occur in a canonical passage in this saved result. Inspect reading_path and use the original index or copy the supporting text without changing it.", Details: map[string]any{"quote": quote, "paths": []string{path}}}
	}
	if len(matches) > 1 {
		return -1, &sdk.Error{Code: "CLI_KNOWLEDGE_QUOTE_AMBIGUOUS", Message: "The quote occurs in multiple passages. Use a more distinctive exact quote or an explicit inspected from/index locator; no passage was selected.", Details: map[string]any{"quote": quote, "paths": []string{path}, "candidate_indices": matches}}
	}
	return matches[0], nil
}

func applyKnowledgeQuotes(body proto.Message, paths []string, selections []knowledgeSourceSelection, localRead bool) ([]knowledgeRead, error) {
	cache := make(map[string][]knowledgeCandidate)
	var reads []knowledgeRead
	var issues []*sdk.Error
	read, isRead := body.(*sdk.KnowledgeReadEvidenceRequest)
	for position, selection := range selections {
		path := paths[selection.pathIndex]
		candidates, loaded := cache[path]
		if !loaded {
			result, err := loadKnowledgeResult(path, "--from")
			if err != nil {
				return nil, err
			}
			candidates, err = knowledgeResultCandidates(body, result)
			if err != nil {
				return nil, err
			}
			cache[path] = candidates
		}
		index, issue := knowledgeQuoteIndex(candidates, path, selection.quote)
		if issue != nil {
			issue.Details["selection"] = position + 1
			issue.Message = fmt.Sprintf("Quote %d in %s: %s", position+1, path, issue.Message)
			if choices, ambiguous := issue.Details["candidate_indices"]; ambiguous {
				issue.Message += fmt.Sprintf(" Candidate indices: %v.", choices)
			}
			issues = append(issues, issue)
			continue
		}
		target := body
		if isRead && len(selections) > 1 {
			request := proto.Clone(read).(*sdk.KnowledgeReadEvidenceRequest)
			target = request
			reads = append(reads, knowledgeRead{index: index, request: request})
		}
		if err := applyKnowledgeCandidates(target, candidates, index, []int{index}, localRead); err != nil {
			return nil, err
		}
	}
	if len(issues) == 1 {
		return nil, issues[0]
	}
	if len(issues) > 1 {
		messages := make([]string, len(issues))
		for i, issue := range issues {
			messages[i] = issue.Message
		}
		return nil, &sdk.Error{Code: "CLI_KNOWLEDGE_INPUT_INVALID", Message: strings.Join(messages, "\n"), Details: map[string]any{"issues": issues}}
	}
	return reads, nil
}

func knowledgeRequestFromResult(body proto.Message, paths []string, index int, indices []int, localRead bool) error {
	_, readDocument := body.(*sdk.KnowledgeReadDocumentRequest)
	_, searchDocument := body.(*sdk.KnowledgeSearchDocumentRequest)
	markdown := readDocument || searchDocument
	if markdown && len(paths) != 1 {
		return &sdk.Error{Code: "CLI_KNOWLEDGE_INPUT_INVALID", Message: "Use one --from file to select a parsed Markdown document."}
	}
	var candidates []knowledgeCandidate
	for _, path := range paths {
		result, err := loadKnowledgeResult(path, "--from")
		if err != nil {
			return err
		}
		if request, ok := body.(*sdk.KnowledgeSearchRequest); ok && request.SourcePage != nil {
			if rawPage, present := result.GetOutput().AsMap()["source_page"]; present {
				if len(paths) != 1 || index != -1 || request.SourcePage.Cursor != "" || request.SourcePage.FileId != "" || request.SourcePage.SemanticModelId != 0 {
					return fmt.Errorf("CLI_KNOWLEDGE_INPUT_INVALID: continue with --from PAGE only; do not combine its source and cursor with other selectors")
				}
				return applyKnowledgeSourceContinuation(request.SourcePage, rawPage)
			}
			if index < 0 {
				return &sdk.Error{Code: "CLI_KNOWLEDGE_INPUT_INVALID", Message: "For the first page, select a source with --from RESULT --index N. For a continuation, pass the saved source page with --from PAGE."}
			}
		}
		items, err := knowledgeResultCandidates(body, result)
		if err != nil {
			return err
		}
		candidates = append(candidates, items...)
	}
	if markdown && index < 0 {
		var err error
		index, err = uniqueKnowledgeMarkdownIndex(candidates)
		if err != nil {
			return err
		}
	}
	return applyKnowledgeCandidates(body, candidates, index, indices, localRead)
}

func uniqueKnowledgeMarkdownIndex(candidates []knowledgeCandidate) (int, error) {
	selected := -1
	var fileID, locator string
	ambiguous := false
	for index, candidate := range candidates {
		if id, _ := candidate.Chunk["file_id"].(string); id != "" {
			ambiguous = ambiguous || (fileID != "" && fileID != id)
			fileID = id
		}
		if id, _ := candidate.Chunk["markdown_file_id"].(string); id != "" {
			ambiguous = ambiguous || (locator != "" && locator != id)
			locator, selected = id, index
		}
	}
	if selected < 0 {
		return -1, knowledgeMissingMarkdownLocator()
	}
	if ambiguous {
		return -1, &sdk.Error{Code: "CLI_KNOWLEDGE_SOURCE_SELECTION_REQUIRED", Message: "The saved result identifies multiple documents. Pass --index for a passage from the desired document."}
	}
	return selected, nil
}

func knowledgeMissingMarkdownLocator() error {
	return &sdk.Error{Code: "CLI_KNOWLEDGE_RESULT_MISSING_MARKDOWN_LOCATOR", Message: "The saved result has no Markdown locator for the selected document. Run a scoped search for that source, then use the saved search result."}
}

func applyKnowledgeSourceContinuation(request *sdk.KnowledgeSourcePage, rawPage any) error {
	page, ok := rawPage.(map[string]any)
	if !ok {
		return fmt.Errorf("CLI_KNOWLEDGE_RESULT_INVALID: missing source page")
	}
	fileID, modelID, err := knowledgeResultSourceIdentity(page)
	if err != nil {
		return err
	}
	hasMore, valid := page["has_more"].(bool)
	if !valid {
		return fmt.Errorf("CLI_KNOWLEDGE_RESULT_INVALID: missing continuation status")
	}
	if !hasMore {
		return fmt.Errorf("CLI_KNOWLEDGE_SOURCE_COMPLETE: this source page has no continuation")
	}
	cursor, ok := page["next_cursor"].(string)
	if !ok || cursor == "" {
		return fmt.Errorf("CLI_KNOWLEDGE_RESULT_INVALID: missing continuation cursor")
	}
	request.FileId, request.SemanticModelId, request.Cursor = fileID, modelID, cursor
	return nil
}

func applyKnowledgeCandidates(body proto.Message, candidates []knowledgeCandidate, index int, indices []int, localRead bool) error {
	selectItem := func(i int) (knowledgeCandidate, error) {
		if i < 0 || i >= len(candidates) {
			return knowledgeCandidate{}, fmt.Errorf("CLI_KNOWLEDGE_INDEX_OUT_OF_RANGE: %d", i)
		}
		return candidates[i], nil
	}
	switch v := body.(type) {
	case *sdk.KnowledgeSearchRequest:
		item, err := selectItem(index)
		if err != nil {
			return err
		}
		return applyKnowledgeSearchSource(v, item.Chunk)
	case *sdk.KnowledgeReadEvidenceRequest:
		item, err := selectItem(index)
		if err != nil {
			return err
		}
		if item.ArtifactID == "" {
			return fmt.Errorf("CLI_KNOWLEDGE_RESULT_MISSING_RETRIEVAL: search this file with --from and --index first")
		}
		v.ArtifactId = item.ArtifactID
		if item.ReadReceipt {
			if localRead {
				return fmt.Errorf("CLI_KNOWLEDGE_INPUT_INVALID: --local-read requires complete canonical passage content, not a read receipt")
			}
			if v.Cursor == nil {
				if item.Chunk["has_more"] != true {
					return fmt.Errorf("CLI_KNOWLEDGE_SOURCE_COMPLETE: this read receipt has no continuation")
				}
				cursor, ok := item.Chunk["next_cursor"].(float64)
				if !ok || cursor < 0 || math.Trunc(cursor) != cursor {
					return fmt.Errorf("CLI_KNOWLEDGE_RESULT_INVALID")
				}
				v.Cursor = structpb.NewNumberValue(cursor)
			}
		}
		if part, ok := item.Chunk["part_index"].(float64); ok {
			if part < 0 || part > math.MaxInt32 || math.Trunc(part) != part {
				return fmt.Errorf("CLI_KNOWLEDGE_RESULT_INVALID")
			}
			n := int32(part)
			v.PartIndex = &n
		}
		if v.PartIndex != nil {
			if localRead {
				return fmt.Errorf("CLI_KNOWLEDGE_INPUT_INVALID: local read cannot use part_index")
			}
			return nil
		}
		v.ChunkId, _ = item.Chunk["chunk_id"].(string)
		v.FileId, _ = item.Chunk["file_id"].(string)
		if id, ok := item.Chunk["semantic_model_id"].(float64); ok {
			n := int64(id)
			v.SemanticModelId = &n
		}
		if localRead {
			content, ok := item.Chunk["content"].(string)
			if !ok || v.Cursor != nil || v.LimitChars != 0 {
				return fmt.Errorf("CLI_KNOWLEDGE_INPUT_INVALID: local read requires complete saved passage content and no pagination")
			}
			digest := sha256.Sum256([]byte(content))
			expected := hex.EncodeToString(digest[:])
			if v.LocalContentSha256 != "" && v.LocalContentSha256 != expected {
				return fmt.Errorf("CLI_KNOWLEDGE_INPUT_INVALID: local content digest conflicts with saved passage")
			}
			v.LocalContentSha256 = expected
		}
		if cursor, ok := item.Chunk["cursor"]; ok && v.Cursor == nil && !localRead {
			v.Cursor, err = structpb.NewValue(cursor)
			if err != nil {
				return err
			}
		}
	case *sdk.KnowledgeReadDocumentRequest:
		item, err := selectItem(index)
		if err != nil {
			return err
		}
		v.MarkdownFileId, _ = item.Chunk["markdown_file_id"].(string)
		if v.MarkdownFileId == "" {
			return knowledgeMissingMarkdownLocator()
		}
	case *sdk.KnowledgeSearchDocumentRequest:
		item, err := selectItem(index)
		if err != nil {
			return err
		}
		v.MarkdownFileId, _ = item.Chunk["markdown_file_id"].(string)
		if v.MarkdownFileId == "" {
			return knowledgeMissingMarkdownLocator()
		}
	case *sdk.KnowledgeCiteRequest:
		if len(indices) == 0 {
			if len(candidates) == 0 || slices.ContainsFunc(candidates, func(item knowledgeCandidate) bool { return !item.SQLResult }) {
				return fmt.Errorf("CLI_KNOWLEDGE_INPUT_INVALID: passage citations require --quote or --index")
			}
			for i := range candidates {
				indices = append(indices, i)
			}
		}
		for _, n := range indices {
			item, err := selectItem(n)
			if err != nil {
				return err
			}
			if item.ArtifactID == "" {
				return fmt.Errorf("CLI_KNOWLEDGE_RESULT_MISSING_RETRIEVAL: search this file with --from and --index first")
			}
			source := map[string]any{"type": "rag_chunk", "artifact_id": item.ArtifactID}
			if item.SQLResult {
				source["type"] = "sql_result"
			}
			for _, key := range []string{"chunk_id", "file_id", "semantic_model_id"} {
				if x, ok := item.Chunk[key]; ok {
					source[key] = x
				}
			}
			pb, err := structpb.NewStruct(source)
			if err != nil {
				return err
			}
			v.Sources = append(v.Sources, pb)
		}
	default:
		return fmt.Errorf("CLI_KNOWLEDGE_FROM_UNSUPPORTED")
	}
	return nil
}

// knowledgeResultReads recognizes only the owner's chunk-read receipts and
// the CLI's explicit batch envelope. Receipt positions are local to this file;
// input_index describes the original selection and is never a new selector.
func knowledgeResultReads(output map[string]any) ([]map[string]any, error) {
	kind, _ := output["kind"].(string)
	if kind == knowledgeReadPassagesKind {
		entries, ok := output["passages"].([]any)
		if !ok || len(entries) == 0 {
			return nil, fmt.Errorf("CLI_KNOWLEDGE_RESULT_INVALID")
		}
		reads := make([]map[string]any, 0, len(entries))
		for _, entry := range entries {
			read, _ := entry.(map[string]any)
			if !knowledgeIsChunkRead(read) {
				return nil, fmt.Errorf("CLI_KNOWLEDGE_RESULT_INVALID")
			}
			reads = append(reads, read)
		}
		return reads, nil
	}
	if kind == "knowledge_read_batch" || kind == "knowledge_local_read_batch" {
		entries, ok := output["reads"].([]any)
		if !ok || len(entries) == 0 {
			return nil, fmt.Errorf("CLI_KNOWLEDGE_RESULT_INVALID")
		}
		reads := make([]map[string]any, 0, len(entries))
		for _, entry := range entries {
			entry, _ := entry.(map[string]any)
			read, _ := entry["output"].(map[string]any)
			if !knowledgeIsChunkRead(read) {
				return nil, fmt.Errorf("CLI_KNOWLEDGE_RESULT_INVALID")
			}
			reads = append(reads, read)
		}
		return reads, nil
	}
	if knowledgeIsChunkRead(output) {
		return []map[string]any{output}, nil
	}
	return nil, nil
}

func knowledgeIsChunkRead(output map[string]any) bool {
	if output["kind"] == "rag_local_evidence_read" {
		return true
	}
	_, window := output["has_more"].(bool)
	return window && output["chunk_id"] != nil && output["artifact_id"] != nil
}

type knowledgeRead struct {
	index   int
	request *sdk.KnowledgeReadEvidenceRequest
}

func registerKnowledgeReads(ctx context.Context, service *sdk.KnowledgeService, requestID string, reads []knowledgeRead) (*sdk.KnowledgeRuntimeResult, error) {
	var receipts []any
	request := &sdk.KnowledgeReadEvidenceRequest{RequestId: requestID}
	for _, read := range reads {
		v := read.request
		request.LocalReads = append(request.LocalReads, &sdk.KnowledgeLocalEvidenceRead{ArtifactId: v.ArtifactId, ChunkId: v.ChunkId, FileId: v.FileId, SemanticModelId: v.SemanticModelId, LocalContentSha256: v.LocalContentSha256})
	}
	result, err := service.ReadEvidence(ctx, request)
	if err != nil || result.GetFailed() {
		return result, err
	}
	ownerOutput := result.GetOutput().AsMap()
	ownerReads, ok := ownerOutput["reads"].([]any)
	if !ok || ownerOutput["kind"] != "rag_local_evidence_read_batch" || len(ownerReads) != len(reads) {
		return nil, fmt.Errorf("CLI_KNOWLEDGE_RESULT_INVALID: incomplete batch receipt")
	}
	for position, output := range ownerReads {
		receipt, ok := output.(map[string]any)
		requested := reads[position].request
		if !ok || receipt["kind"] != "rag_local_evidence_read" || receipt["artifact_id"] != requested.ArtifactId || receipt["chunk_id"] != requested.ChunkId || receipt["content_sha256"] != requested.LocalContentSha256 {
			return nil, fmt.Errorf("CLI_KNOWLEDGE_RESULT_INVALID: batch receipt changed requested evidence")
		}
		fileID, modelID, err := knowledgeResultSourceIdentity(receipt)
		if err != nil || (requested.FileId != "" && requested.FileId != fileID) || (requested.SemanticModelId != nil && requested.GetSemanticModelId() != modelID) {
			return nil, fmt.Errorf("CLI_KNOWLEDGE_RESULT_INVALID: batch receipt changed source identity")
		}
		receipts = append(receipts, map[string]any{"input_index": reads[position].index, "call_id": result.CallId, "output": output})
	}
	body, err := structpb.NewStruct(map[string]any{"kind": "knowledge_local_read_batch", "reads": receipts})
	if err != nil {
		return nil, err
	}
	result.Output = body
	return result, nil
}

func knowledgeResultSourceIdentity(source map[string]any) (string, int64, error) {
	fileID, _ := source["file_id"].(string)
	modelID, ok := source["semantic_model_id"].(float64)
	if fileID == "" || !ok || modelID <= 0 || modelID >= float64(math.MaxInt64) || math.Trunc(modelID) != modelID {
		return "", 0, fmt.Errorf("CLI_KNOWLEDGE_RESULT_INVALID: missing source identity")
	}
	return fileID, int64(modelID), nil
}

func knowledgeKeywordFlag(keywords *[]string) func(string) error {
	return func(value string) error {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("CLI_KNOWLEDGE_INPUT_INVALID: --keyword expects a non-empty phrase")
		}
		*keywords = append(*keywords, value)
		return nil
	}
}

func knowledgePageSizeFlag(page *sdk.KnowledgeSourcePage) func(string) error {
	return func(value string) error {
		n, err := strconv.ParseInt(value, 10, 32)
		if err != nil || n < 0 {
			return fmt.Errorf("CLI_KNOWLEDGE_INPUT_INVALID: invalid page-size")
		}
		page.PageSize = int32(n)
		return nil
	}
}

// KnowledgeRuntimeFlagSupported is shared by execution, help and the reference
// generator. Other flags are declared only in their operation's own FlagSet.
func KnowledgeRuntimeFlagSupported(operation, name string) bool {
	switch name {
	case "quote":
		return operation == "read-evidence" || operation == "cite"
	case "local-read":
		return operation == "read-evidence"
	case "from", "index":
		switch operation {
		case "read-evidence", "cite":
			return true
		case "search", "read-source", "read-document", "search-document":
			return true
		default:
			return false
		}
	}
	return true
}

func knowledgeRuntimeJSONFieldSupported(operation, name string) bool {
	if operation == "list-passages" || operation == "read-source" {
		return name == "request_id" || name == "source_page" || name == "knowledge_base_ids"
	}
	return true
}
