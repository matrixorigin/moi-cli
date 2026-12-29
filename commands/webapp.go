package commands

import (
	"context"
	"flag"
	"fmt"
	"os"
)

func ExecuteWebappCommand(ctx *Context, args []string) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		ShowWebappHelp(nil)
		return nil
	}
	switch args[0] {
	case "current":
		return runWebappCurrent(ctx, args[1:])
	default:
		return fmt.Errorf("unknown webapp operation %q; use webapp current for public page metadata or open the publication in a browser", args[0])
	}
}

func runWebappCurrent(ctx *Context, args []string) error {
	fs := flag.NewFlagSet("webapp current", flag.ContinueOnError)
	workspace := fs.String("workspace-id", "", "Publication workspace ID (default: from config)")
	link := fs.String("link-id", "", "Link ID from the public publication URL")
	setSDKCommandUsage(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments")
	}
	wid, err := resolveWorkspaceID(ctx, *workspace)
	if err != nil {
		return err
	}
	result, err := ctx.Client.Webapp().Current(context.Background(), wid, *link)
	if err != nil {
		return err
	}
	return printJSON(result)
}

// ShowWebappHelp prints usage without creating a client.
func ShowWebappHelp(_ []string) {
	fmt.Fprintln(os.Stderr, "Usage: moi-cli webapp current [--workspace-id <workspace>] --link-id <link>\n\nRead the public page without credentials. Open the publication in a browser for member access or chat.")
}
