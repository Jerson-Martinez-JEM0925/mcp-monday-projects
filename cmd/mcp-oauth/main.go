package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/jersonmartinez/mcp-monday-projects/internal/oauth"
)

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Getenv, os.Stdin, os.Stdout, os.Stderr))
}

// run executes one subcommand and returns the process exit code.
func run(ctx context.Context, args []string, getenv func(string) string, in io.Reader, out, errOut io.Writer) int {
	if len(args) < 1 {
		usage(errOut)
		return 2
	}
	command, flags := args[0], args[1:]
	if command == "help" || command == "-h" || command == "--help" {
		usage(out)
		return 0
	}
	cfg, err := oauth.ConfigFromEnv(getenv)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	switch command {
	case "login":
		opts := oauth.LoginOptions{OpenBrowser: true, In: in, Out: out}
		for _, f := range flags {
			switch f {
			case "--manual":
				opts.Manual = true
			case "--no-browser":
				opts.OpenBrowser = false
			default:
				fmt.Fprintf(errOut, "unknown login flag %q\n", f)
				return 2
			}
		}
		token, err := oauth.LoginWithOptions(ctx, cfg, opts)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		fmt.Fprintf(out, "OAuth authorization completed. Token file: %s\n", cfg.TokenFile)
		fmt.Fprintf(out, "Expires at: %s\n", token.ExpiresAt.Format(time.RFC3339))
	case "refresh":
		token, err := oauth.RefreshFile(ctx, cfg)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		fmt.Fprintf(out, "OAuth token refreshed. Expires at: %s\n", token.ExpiresAt.Format(time.RFC3339))
	case "status":
		st := oauth.TokenStatus(cfg.TokenFile, time.Now())
		if len(flags) == 1 && flags[0] == "--json" {
			_ = json.NewEncoder(out).Encode(st)
		} else if len(flags) > 0 {
			fmt.Fprintf(errOut, "unknown status flag %q\n", flags[0])
			return 2
		} else if st.Authorized {
			fmt.Fprintf(out, "Authorized: yes\nExpires at: %s\nExpired: %t\nRegion: %s\nScopes: %v\n",
				st.ExpiresAt.Format(time.RFC3339), st.Expired, st.Region, st.Scopes)
		} else {
			fmt.Fprintf(out, "Authorized: no\nReason: %s\n", st.Error)
		}
		if !st.Authorized || st.Expired {
			return 1
		}
	case "logout":
		token, err := oauth.LoadToken(cfg.TokenFile)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		if err := oauth.Revoke(ctx, cfg, token); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		if err := os.Remove(cfg.TokenFile); err != nil && !os.IsNotExist(err) {
			fmt.Fprintln(errOut, err)
			return 1
		}
		fmt.Fprintln(out, "OAuth authorization revoked and local token file removed.")
	default:
		usage(errOut)
		return 2
	}
	return 0
}

func usage(w io.Writer) {
	fmt.Fprintln(w, `usage: mcp-monday-oauth <command> [flags]

commands:
  login [--manual] [--no-browser]   authorize in the browser and store the token
  refresh                           refresh the stored token when it expires soon
  status [--json]                   show token metadata (never the token); exit 1 if missing or expired
  logout                            revoke the authorization and delete the token file

--manual reads the redirected URL from stdin instead of listening locally;
use it when the browser runs on another machine.`)
}
