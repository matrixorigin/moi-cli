# Connect Codex to MOI

[中文使用指南](USAGE.md)

## 1. Prepare your local tools

Install Codex and Git, and make sure your Git account can read the repository. Obtain a compatible MOI CLI from your MOI environment administrator. Codex uses `$HOME/.local/bin/moi-cli-dev` by default. Set `MOI_DEV_CLI_BIN` for the Codex terminal if your binary lives elsewhere.

```sh
"${MOI_DEV_CLI_BIN:-$HOME/.local/bin/moi-cli-dev}" --version
```

Find your MOI Product API endpoint, including its deployment path prefix. For Astra authentication, put `astra` on the Codex terminal's `PATH` or set `MOI_ASTRA_BINARY` to its absolute path.

## 2. Install the Skill

Send this message to Codex.

```text
Use $skill-installer with --method git to install this Skill:
https://github.com/matrixorigin/matrixflow/tree/5.4.0-dev/sdk/cli/skill/codex/moi-cli
```

Open a new conversation after installation. The installer normally puts the Skill in `~/.codex/skills/moi-cli`. If the installer reports that the destination exists, check the installed version and back it up outside the skills directory before updating.

## 3. Connect and verify

```text
$moi-cli Check the local CLI executable and its version, then check Astra sign-in for my MOI environment.
```

If Astra requires sign-in, run the following command in your local terminal and sign in to the intended environment.

```sh
"${MOI_ASTRA_BINARY:-astra}" login
```

Replace the endpoint placeholder and send:

```text
$moi-cli Using my Astra sign-in, list my workspaces at <MOI Product API endpoint> and let me choose one. Then list the selected workspace's Catalog as a read-only connection check.
```

For PAT-based operations, configure the PAT locally and tell Codex to use the PAT channel. Keep credentials out of chat. See [connection checks](moi-cli/references/contracts/environment-preflight.md) for details.

## 4. Try a task

Use these prompts in the conversation where you selected your workspace.

```text
$moi-cli List the tables under <database> in the selected workspace.
$moi-cli Read the first 10 rows of <database>.<table> using SELECT only. Return the column names and rows.
$moi-cli Find the most recent existing execution of <workflow name or ID> and show its status, node results, and downloadable files.
```

See [domains and recipes](moi-cli/references/domains/index.md) for more tasks.

| Symptom | Check |
| --- | --- |
| Codex cannot find the Skill | Check the installation directory and open a new conversation. |
| CLI or Astra cannot be found | Check the path variables and executable permissions in the Codex terminal. |
| Workspace is missing | Check the endpoint, account, and workspace membership. |
| An operation is denied | Check the assigned role and permissions on the target resource. |
