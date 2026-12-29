# workspace-member command reference

Generated from CLI source. Do not edit. Business requirements remain server-owned.
Use `moi-cli schema DOMAIN COMMAND` for typed JSON input and `--help` for defaults.

## workspace-member accept-invitation

- `--invitation-id`: Pending invitation ID
- `--workspace-id`: Workspace ID (default: from config)

## workspace-member audit-log-overview

- `--scope`: Member scope: self (default) or workspace
- `--workspace-id`: Workspace ID (default: from config)

## workspace-member audit-logs

- `--end-time`: End time (RFC3339)
- `--method`: HTTP method
- `--page`: Page number
- `--page-size`: Page size
- `--result`: Audit result
- `--scope`: Member scope: self (default) or workspace
- `--start-time`: Start time (RFC3339)
- `--status-code`: HTTP status code
- `--workspace-id`: Workspace ID (default: from config)

## workspace-member create-user-tag

- `--name`: name
- `--workspace-id`: Workspace ID (default: from config)

## workspace-member current-principal

- `--workspace-id`: Workspace ID (default: from config)

## workspace-member delete

- `--user-id`: userID
- `--workspace-id`: Workspace ID (default: from config)

## workspace-member delete-user-tag

- `--tag-id`: tagID
- `--workspace-id`: Workspace ID (default: from config)

## workspace-member invite

- `--auto-accept`: Use --auto-accept or --auto-accept=false to override the server default (GitHub always seats existing users)
- `--default-role-id`: defaultRoleID
- `--description`: Member description
- `--email`: Invitee email address
- `--github-login`: Invitee GitHub username
- `--mobile-number`: Invitee mainland China mobile number
- `--name`: name
- `--role-ids`: Comma-separated assigned role IDs
- `--sso-account`: Exact enterprise SSO account (use only one contact)
- `--tag`: User tag id=value (repeatable)
- `--workspace-id`: Workspace ID (default: from config)

## workspace-member member

- `--user-id`: userID
- `--workspace-id`: Workspace ID (default: from config)

## workspace-member members

- `--filter`: Member filter name=value1,value2 (repeatable)
- `--page`: Page number
- `--page-size`: Page size
- `--workspace-id`: Workspace ID (default: from config)

## workspace-member resolve-invitation-sso-account

- `--sso-account`: Exact enterprise SSO account
- `--workspace-id`: Workspace ID (default: from config)

## workspace-member update

- `--description`: description
- `--name`: name
- `--tag`: User tag id=value (repeatable)
- `--user-id`: userID
- `--workspace-id`: Workspace ID (default: from config)

## workspace-member update-status

- `--action`: action
- `--user-id`: userID
- `--workspace-id`: Workspace ID (default: from config)

## workspace-member update-user-tag

- `--name`: name
- `--tag-id`: tagID
- `--workspace-id`: Workspace ID (default: from config)

## workspace-member user-tags

- `--workspace-id`: Workspace ID (default: from config)

