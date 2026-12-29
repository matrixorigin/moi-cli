package commands

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/matrixorigin/matrixflow/sdk/cli/internal/terminal"
)

const runnerStatusHelp = `phase is the stored registration state. For live status, run moi-cli agent executor-health
in the same workspace. Require astra_reachable=true before checking connected=true and
ready=true for the matching edge_agent_id. False fields may be omitted.
An online runner is not automatically selected. Chat text and runner refresh cannot switch
an existing headless session. For a new session use moi-cli agent a2a with a new messageId, no
contextId and params.metadata.preferred_edge_agent_id set to the runner's edge_agent_id.`

func runnerStatusResult(ctx *Context, err error) error {
	interactive := err == nil && ctx != nil && !ctx.OutputJSON && !ctx.NoInteractive && !ctx.PreflightOnly
	if err == flag.ErrHelp || (interactive && terminal.HintsEnabled() && terminal.IsTerminal(os.Stdout.Fd())) {
		fmt.Fprintln(os.Stderr, runnerStatusHelp)
	}
	return err
}

func ExecuteRunnerCommand(ctx *Context, args []string) error {
	if len(args) == 0 {
		ShowRunnerHelp(nil)
		return nil
	}
	switch args[0] {
	case "create":
		return runRunnerCreate(ctx, args[1:])
	case "list":
		return runnerStatusResult(ctx, runRunnerList(ctx, args[1:]))
	case "get":
		return runnerStatusResult(ctx, runRunnerGet(ctx, args[1:]))
	case "refresh":
		return runRunnerRefresh(ctx, args[1:])
	case "delete":
		return runRunnerDelete(ctx, args[1:])
	default:
		return fmt.Errorf("unknown runner subcommand: %s", args[0])
	}
}

func ShowRunnerHelp(_ []string) {
	fmt.Fprintln(os.Stderr, `Usage: moi-cli runner <subcommand> [options]
create, list, get, refresh, delete

Create and refresh return a one-time connect_cmd. Get and list do not issue credentials.
Use --workspace-id for the workspace and --runner-id for an existing runner.`)
	fmt.Fprintln(os.Stderr, runnerStatusHelp)
}

func runRunnerCreate(ctx *Context, args []string) error {
	fs := flag.NewFlagSet("runner create", flag.ContinueOnError)
	workspaceID := fs.String("workspace-id", "", "Workspace ID (default: from config)")
	name := fs.String("name", "", "Runner name")
	return runWorkspaceRequest(ctx, fs, args, workspaceID, func(wid string) (any, error) {
		service := ctx.Client.Runners(wid)
		return service.Create(context.Background(), *name)
	})
}

func runRunnerList(ctx *Context, args []string) error {
	fs := flag.NewFlagSet("runner list", flag.ContinueOnError)
	workspaceID := fs.String("workspace-id", "", "Workspace ID (default: from config)")
	return runWorkspaceRequest(ctx, fs, args, workspaceID, func(wid string) (any, error) {
		service := ctx.Client.Runners(wid)
		return service.List(context.Background())
	})
}

func runRunnerGet(ctx *Context, args []string) error {
	fs := flag.NewFlagSet("runner get", flag.ContinueOnError)
	workspaceID := fs.String("workspace-id", "", "Workspace ID (default: from config)")
	id := fs.String("runner-id", "", "Runner ID")
	return runWorkspaceRequest(ctx, fs, args, workspaceID, func(wid string) (any, error) {
		service := ctx.Client.Runners(wid)
		return service.Get(context.Background(), *id)
	})
}

func runRunnerRefresh(ctx *Context, args []string) error {
	fs := flag.NewFlagSet("runner refresh", flag.ContinueOnError)
	workspaceID := fs.String("workspace-id", "", "Workspace ID (default: from config)")
	id := fs.String("runner-id", "", "Runner ID")
	return runWorkspaceRequest(ctx, fs, args, workspaceID, func(wid string) (any, error) {
		service := ctx.Client.Runners(wid)
		return service.Refresh(context.Background(), *id)
	})
}

func runRunnerDelete(ctx *Context, args []string) error {
	fs := flag.NewFlagSet("runner delete", flag.ContinueOnError)
	workspaceID := fs.String("workspace-id", "", "Workspace ID (default: from config)")
	id := fs.String("runner-id", "", "Runner ID")
	return runWorkspaceRequest(ctx, fs, args, workspaceID, func(wid string) (any, error) {
		service := ctx.Client.Runners(wid)
		return nil, service.Delete(context.Background(), *id)
	})
}
