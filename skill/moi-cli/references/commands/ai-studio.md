# ai-studio command reference

Generated from CLI source. Do not edit. Business requirements remain server-owned.
Use `moi-cli schema DOMAIN COMMAND` for typed JSON input and `--help` for defaults.

## ai-studio chat-model-policy


## ai-studio create-sandbox-specification

- `--json-file`: Sandbox specification request JSON file (use - for stdin)

## ai-studio put-service-slot

- `--json`: Service slot request JSON
- `--json-file`: Service slot request JSON file
- `--slot-id`: Service slot ID

## ai-studio sandbox-specifications


## ai-studio service-slot-candidates


## ai-studio service-slot-logs

- `--page-size`: Operation log page size (omitted unless supplied)
- `--slot-id`: Filter operation logs by service slot ID

## ai-studio service-slots


## ai-studio set-sandbox-specification-enabled

- `--enabled`: Required: true to enable or false to disable
- `--spec-id`: Sandbox specification ID

## ai-studio update-sandbox-specification

- `--json-file`: Sandbox specification request JSON file (use - for stdin)
- `--spec-id`: Sandbox specification ID (must match the request body)

