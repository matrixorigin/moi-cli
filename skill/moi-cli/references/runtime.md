# Prepared MOI runtime

Use the injected `bin/moi-cli` and read the workspace `README.md` and `context.json`. The sandbox supplies the user’s UC runtime PAT, the MOI endpoint, and the originating workspace. To select a Role for a workspace, use `moi-cli config set-role <workspace-id> <role-id>`. Use `moi-cli config unset-role <workspace-id>` to let MOI resolve the user’s default Role.

List visible workspaces with the global JSON flag before the domain:

```sh
moi-cli -o -no-interactive workspace list
```

Use `--workspace-id` when the command targets a different workspace. MOI checks the user's membership and permissions in that workspace.
