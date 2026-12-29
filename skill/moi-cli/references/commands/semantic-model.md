# semantic-model command reference

Generated from CLI source. Do not edit. Business requirements remain server-owned.
Use `moi-cli schema DOMAIN COMMAND` for typed JSON input and `--help` for defaults.

## semantic-model append-sources

- `--json`: JSON array of source objects; use --help or schema for source types and required fields
- `--json-file`: File containing the same source array as --json
- `--model-id`: modelID
- `--source-selections-file`: JSON file containing Catalog source selections
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model check-source-existence

- `--file-ids`: fileIDs (comma-separated)
- `--model-id`: modelID
- `--tables`: JSON array of {db_name, table_name} objects
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model cite

- `--json`: Typed request JSON
- `--json-file`: Typed request JSON file
- `--output`: Write the complete result to a new local file
- `--from`: Saved inventory, evidence result or previous source page (repeatable for citations)
- `--index`: Zero-based index in the preceding --from file. Repeat for citation or --local-read registration.
- `--request-id`: Stable ID for replay of this exact request
- `--knowledge-base-id`: Knowledge base ID; repeat to select multiple knowledge bases
- `--quote`: Exact text from one inspected passage in the preceding --from file; repeat --quote or --from/--quote. Register multiple passages with read-evidence --local-read.

## semantic-model create

- `--description`: Knowledge base description
- `--image-index-enabled`: Enable image vector index
- `--name`: knowledge base name and immutable Catalog database name
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model create-empty

- `--description`: knowledge base description
- `--embedding-dimension`: Text embedding dimension
- `--image-embedding-dimension`: Image embedding dimension
- `--image-index-enabled`: Enable image vector index
- `--name`: knowledge base name and immutable Catalog database name
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model create-entry

- `--json`: JSON for complex arguments
- `--json-file`: JSON file for complex arguments
- `--model-id`: modelID
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model create-segment

- `--json`: JSON for complex arguments
- `--json-file`: JSON file for complex arguments
- `--model-id`: modelID
- `--source-id`: sourceID
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model create-with-sources

- `--description`: Knowledge base description
- `--embedding-dimension`: Text embedding dimension
- `--files-file`: JSON file containing semantic file configuration
- `--image-embedding-dimension`: Image embedding dimension
- `--image-index-enabled`: Enable image vector index
- `--json`: JSON array of source objects; use --help or schema for source types and required fields
- `--json-file`: File containing the same source array as --json
- `--name`: knowledge base name and immutable Catalog database name
- `--source-selections-file`: JSON file containing Catalog source selections
- `--target-catalog-id`: Target Catalog ID (omit to let MOI choose)
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model create-with-spec

- `--description`: Knowledge base description
- `--files-file`: JSON file containing semantic file configuration
- `--json`: JSON creation spec with name and embedding/drawing controls; see moi-cli schema semantic-model create-with-spec
- `--json-file`: JSON file containing the creation spec
- `--tables-file`: JSON file containing semantic table definitions
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model delete

- `--model-id`: modelID
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model delete-entry

- `--entry-id`: entryID
- `--model-id`: modelID
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model delete-segment

- `--json`: JSON for complex arguments
- `--json-file`: JSON file for complex arguments
- `--model-id`: modelID
- `--segment-id`: segmentID
- `--source-id`: sourceID
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model delete-source

- `--model-id`: modelID
- `--source-id`: sourceID
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model describe-tables

- `--json`: Typed request JSON
- `--json-file`: Typed request JSON file
- `--output`: Write the complete result to a new local file
- `--request-id`: Stable ID for replay of this exact request
- `--knowledge-base-id`: Knowledge base ID; repeat to select multiple knowledge bases
- `--keyword`: One schema keyword or phrase. Repeat --keyword for more phrases.

## semantic-model export

- `--model-id`: modelID
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model find-files

- `--json`: Typed request JSON
- `--json-file`: Typed request JSON file
- `--output`: Write the complete result to a new local file
- `--request-id`: Stable ID for replay of this exact request
- `--knowledge-base-id`: Knowledge base ID; repeat to select multiple knowledge bases
- `--query`: Non-blank filename fragment (required here or as query in typed JSON)

## semantic-model get

- `--model-id`: modelID
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model get-embedding-settings

- `--model-id`: modelID
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model get-source-document

- `--model-id`: modelID
- `--query-param`: Product query parameter name=value (repeatable; pagination/filter names follow the product API)
- `--source-id`: sourceID
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model import

- `--json`: JSON for complex arguments
- `--json-file`: JSON file for complex arguments
- `--model-id`: modelID
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model import-model

- `--json`: json
- `--json-file`: json-file
- `--workspace-id`: workspace-id

## semantic-model import-models

- `--json`: json
- `--json-file`: json-file
- `--workspace-id`: workspace-id

## semantic-model list

- `--query-param`: Product query parameter name=value (repeatable; pagination/filter names follow the product API)
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model list-entries

- `--model-id`: modelID
- `--query-param`: Product query parameter name=value (repeatable; pagination/filter names follow the product API)
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model list-passages

- `--json`: Typed request JSON
- `--json-file`: Typed request JSON file
- `--output`: Write the complete result to a new local file
- `--request-id`: Stable ID for replay of this exact request
- `--knowledge-base-id`: Knowledge base ID; repeat to select multiple knowledge bases
- `--source-name`: Resolve exactly one selected source by filename query for the first page
- `--next-from`: Continue from a saved source page JSON
- `--page-size`: Enabled text passages per page (default 20, maximum 100)

## semantic-model list-referencing-agents

- `--cursor`: Cursor from the previous page
- `--limit`: Page size (omit to use the product default)
- `--model-id`: Knowledge base ID
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model list-source-jobs

- `--model-id`: modelID
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model list-sources

- `--enabled`: Filter by effective enabled state: true or false
- `--include-display-status`: Include source display status
- `--model-id`: modelID
- `--search`: Search source names or table names
- `--sort`: Sort by updated_desc or updated_asc
- `--source-type`: Filter by source type: file or table
- `--status`: Filter by ingest status: completed, processing, or failed
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model list-sources-page

- `--enabled`: Filter by effective enabled state: true or false
- `--include-display-status`: Include source display status
- `--model-id`: modelID
- `--page`: page
- `--page-size`: pageSize
- `--search`: Search source names or table names
- `--sort`: Sort by updated_desc or updated_asc
- `--source-type`: Filter by source type: file or table
- `--status`: Filter by ingest status: completed, processing, or failed
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model list-tags

- `--query-param`: Product query parameter name=value (repeatable; pagination/filter names follow the product API)
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model preview-artifact

- `--file-id`: file-id
- `--model-id`: model-id
- `--output`: output
- `--workspace-id`: workspace-id

## semantic-model preview-model-source-selection-counts

- `--json`: JSON for complex arguments
- `--json-file`: JSON file for complex arguments
- `--model-id`: modelID
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model preview-source-file

- `--file-id`: file-id
- `--model-id`: model-id
- `--output`: output
- `--workspace-id`: workspace-id

## semantic-model preview-source-selection-counts

- `--json`: JSON for complex arguments
- `--json-file`: JSON file for complex arguments
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model query

- `--json`: Typed request JSON
- `--json-file`: Typed request JSON file
- `--output`: Write the complete result to a new local file
- `--request-id`: Stable ID for replay of this exact request
- `--knowledge-base-id`: Knowledge base ID; repeat to select multiple knowledge bases

## semantic-model read-document

- `--json`: Typed request JSON
- `--json-file`: Typed request JSON file
- `--output`: Write the complete result to a new local file
- `--from`: Saved inventory, evidence result or previous source page (repeatable for citations)
- `--index`: Zero-based index in the preceding --from file. Repeat for citation or --local-read registration.
- `--request-id`: Stable ID for replay of this exact request
- `--knowledge-base-id`: Knowledge base ID; repeat to select multiple knowledge bases

## semantic-model read-evidence

- `--json`: Typed request JSON
- `--json-file`: Typed request JSON file
- `--output`: Write the complete result to a new local file
- `--from`: Saved inventory, evidence result or previous source page (repeatable for citations)
- `--index`: Zero-based index in the preceding --from file. Repeat for citation or --local-read registration.
- `--request-id`: Stable ID for replay of this exact request
- `--knowledge-base-id`: Knowledge base ID; repeat to select multiple knowledge bases
- `--local-read`: Register a complete locally inspected passage; verify its digest against stored retrieval evidence
- `--quote`: Exact text from one inspected passage in the preceding --from file; repeat --quote or --from/--quote. Register multiple passages with read-evidence --local-read.

## semantic-model read-source

- `--json`: Typed request JSON
- `--json-file`: Typed request JSON file
- `--output`: Write the complete result to a new local file
- `--from`: Saved inventory, evidence result or previous source page (repeatable for citations)
- `--index`: Zero-based index in the preceding --from file. Repeat for citation or --local-read registration.
- `--request-id`: Stable ID for replay of this exact request
- `--knowledge-base-id`: Knowledge base ID; repeat to select multiple knowledge bases
- `--source-name`: Resolve exactly one selected source by filename query
- `--page-size`: Enabled text passages per page (default 100, maximum 100)

## semantic-model reconcile-source-jobs

- `--model-id`: modelID
- `--retry-source-row-id`: Retry this failed knowledge source row ID (omit to reconcile without retry)
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model reembed-segments

- `--json`: JSON for complex arguments
- `--json-file`: JSON file for complex arguments
- `--model-id`: modelID
- `--source-id`: sourceID
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model search

- `--json`: Typed request JSON
- `--json-file`: Typed request JSON file
- `--output`: Write the complete result to a new local file
- `--from`: Saved inventory, evidence result or previous source page (repeatable for citations)
- `--index`: Zero-based index in the preceding --from file. Repeat for citation or --local-read registration.
- `--request-id`: Stable ID for replay of this exact request
- `--knowledge-base-id`: Knowledge base ID; repeat to select multiple knowledge bases
- `--source-name`: Resolve exactly one selected source by filename query
- `--fulltext-only`: Use full-text index matching without embedding or vector candidates
- `--keyword`: One retrieval phrase. Repeat --keyword for more phrases.
- `--max-hits`: Candidate limit per query, retrieval route and index group (default 8); merged results and neighboring passages may exceed it

## semantic-model search-document

- `--json`: Typed request JSON
- `--json-file`: Typed request JSON file
- `--output`: Write the complete result to a new local file
- `--from`: Saved inventory, evidence result or previous source page (repeatable for citations)
- `--index`: Zero-based index in the preceding --from file. Repeat for citation or --local-read registration.
- `--request-id`: Stable ID for replay of this exact request
- `--knowledge-base-id`: Knowledge base ID; repeat to select multiple knowledge bases
- `--query`: Text to find within parsed Markdown

## semantic-model search-images

- `--json`: Typed request JSON
- `--json-file`: Typed request JSON file
- `--output`: Write the complete result to a new local file
- `--request-id`: Stable ID for replay of this exact request
- `--knowledge-base-id`: Knowledge base ID; repeat to select multiple knowledge bases
- `--query`: Description of visual evidence

## semantic-model submit-embedding-update

- `--json`: Update request with request_id and text or image settings
- `--json-file`: Update request JSON file
- `--model-id`: modelID
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model update

- `--description`: Knowledge base description
- `--files-file`: JSON file containing semantic file configuration
- `--model-id`: modelID
- `--name`: existing immutable knowledge base and Catalog database name (rename unsupported)
- `--tables-file`: JSON file containing semantic table definitions
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model update-entry

- `--entry-id`: entryID
- `--json`: JSON for complex arguments
- `--json-file`: JSON file for complex arguments
- `--model-id`: modelID
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model update-segment

- `--json`: JSON for complex arguments
- `--json-file`: JSON file for complex arguments
- `--model-id`: modelID
- `--segment-id`: segmentID
- `--source-id`: sourceID
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model update-segment-enabled

- `--enabled`: enabled
- `--json`: JSON for complex arguments
- `--json-file`: JSON file for complex arguments
- `--model-id`: modelID
- `--segment-id`: segmentID
- `--source-id`: sourceID
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model update-source-governance

- `--clear-expires-at`: Clear expiry (exclusive with --expires-at)
- `--enabled`: Enable or disable the source; omission preserves its state
- `--expires-at`: Expiry as Unix seconds; omission preserves the current expiry
- `--force-enabled-after-expiry`: Allow or disallow use after expiry; omission preserves the current setting
- `--model-id`: modelID
- `--source-id`: sourceID
- `--tags`: JSON string array of replacement tags; [] clears tags
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model upload-local-file

- `--file-path`: Local file path (repeat only for connector uploads)
- `--filename`: filename
- `--json`: JSON for complex arguments
- `--json-file`: JSON file for complex arguments
- `--max-upload-bytes`: Total byte limit for file-path input
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model upload-model-local-file

- `--file-path`: Local file path (repeat only for connector uploads)
- `--filename`: filename
- `--json`: JSON for complex arguments
- `--json-file`: JSON file for complex arguments
- `--max-upload-bytes`: Total byte limit for file-path input
- `--model-id`: modelID
- `--workspace-id`: Workspace ID (default: from config)

## semantic-model validate

- `--model-id`: modelID
- `--workspace-id`: Workspace ID (default: from config)

