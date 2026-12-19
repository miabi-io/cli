// Copyright (c) 2026 Jonas Kaninda.
//
// This file is part of Miabi.
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package cmd is the cobra command tree for the miabi CLI; all HTTP work goes through internal/api.
package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/miabi-io/cli/internal/api"
	"github.com/miabi-io/cli/internal/config"
	"github.com/miabi-io/cli/internal/ui"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

// version is overridden at build time via -ldflags.
var version = "dev"

var (
	flagContext   string
	flagServer    string
	flagURL       string // deprecated alias of --server
	flagToken     string
	flagCA        string
	flagInsecure  bool
	flagWorkspace string
	flagJSON      bool
	flagOutput    string
	flagNoColor   bool
	flagVerbose   bool
)

func serverFlag() string { return firstNonEmpty(flagServer, flagURL) }

var rootCmd = &cobra.Command{
	Use:   "miabi",
	Short: "Command-line client for Miabi, the open-source platform for building and operating your own cloud",
	Long: "miabi drives a Miabi server through its /api/v1 HTTP API, and installs and manages\n" +
		"Miabi hosts with `miabi system`.\n\n" +
		"Authenticate with MIABI_SERVER + MIABI_TOKEN (or `miabi login`), pick a workspace\n" +
		"with `miabi workspace switch`, and bind a default app with `miabi use <app>` so\n" +
		"app commands need no argument.",
	Example: "  miabi use web                      # bind a default app\n" +
		"  miabi apps deploy --tag $GIT_SHA --wait\n" +
		"  miabi apps logs                    # live logs of the bound app\n" +
		"  miabi apps deployments             # deploy history (by number)",
	SilenceUsage:  true,
	SilenceErrors: true,
	PersistentPreRun: func(_ *cobra.Command, _ []string) {
		if flagJSON && flagOutput == "table" {
			flagOutput = "json"
		}
		if flagNoColor || structured() {
			ui.SetColor(false)
		}
	},
}

// Execute runs the CLI, mapping any error to a non-zero exit code.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		ui.Fail("%s", err)
		os.Exit(1)
	}
}

func init() {
	api.Version = version
	rootCmd.Version = version
	pf := rootCmd.PersistentFlags()
	pf.StringVar(&flagContext, "context", "", "config context to use (env MIABI_CONTEXT; default: current)")
	pf.StringVar(&flagServer, "server", "", "Miabi server URL (env MIABI_SERVER)")
	pf.StringVar(&flagURL, "url", "", "deprecated: use --server")
	_ = pf.MarkDeprecated("url", "use --server instead")
	pf.StringVar(&flagToken, "token", "", "API token (env MIABI_TOKEN)")
	pf.StringVar(&flagCA, "certificate-authority", "", "path to a CA bundle to trust (env MIABI_CA)")
	pf.BoolVar(&flagInsecure, "insecure-skip-tls-verify", false, "skip TLS verification (env MIABI_INSECURE_SKIP_TLS_VERIFY)")
	pf.StringVarP(&flagWorkspace, "workspace", "w", "", "workspace name or id (default: active/bound)")
	pf.StringVarP(&flagOutput, "output", "o", "table", "output format: table | wide | json | yaml")
	pf.BoolVar(&flagJSON, "json", false, "shorthand for --output json")
	pf.BoolVar(&flagNoColor, "no-color", false, "disable colored output")
	pf.BoolVar(&flagVerbose, "verbose", false, "log HTTP requests to stderr")
}

func newClient() (*api.Client, *config.Effective, error) {
	eff, err := config.Resolve(config.Flags{
		Context: flagContext, Server: serverFlag(), Token: flagToken, CA: flagCA, InsecureSkip: flagInsecure,
	})
	if err != nil {
		return nil, nil, err
	}
	// TLS skipping persists in a context, so warn on every use; stderr, and never in structured output.
	if eff.InsecureSkip && !structured() {
		ui.Warn("TLS verification disabled for %s — this connection can be intercepted.", eff.URL)
	}
	c, err := api.New(api.Options{
		BaseURL: eff.URL, Token: eff.Token, CAFile: eff.CA, InsecureSkip: eff.InsecureSkip, Verbose: flagVerbose,
	})
	if err != nil {
		return nil, nil, err
	}
	return c, eff, nil
}

// bindContext is the context a workspace or app binding is saved in: the one this call ran against.
func bindContext(f *config.File, eff *config.Effective) (*config.Context, error) {
	if eff.Context == "" && f.Selected(flagContext) != nil {
		return nil, fmt.Errorf("the server in use is not the one of context %q — pass --context to choose where to save this",
			f.SelectedName(flagContext))
	}
	return f.EnsureSelected(flagContext), nil
}

func savedWorkspace(eff *config.Effective) string {
	if eff.Workspace == nil {
		return ""
	}
	if eff.Workspace.Name != "" {
		return eff.Workspace.Name
	}
	if eff.Workspace.ID != 0 {
		// Older config without a saved name: resolve by id.
		return strconv.FormatUint(uint64(eff.Workspace.ID), 10)
	}
	return ""
}

// workspaceRef falls back from --workspace to the saved one, a bound token's own, then the sole workspace.
func workspaceRef(ctx context.Context, c *api.Client, eff *config.Effective) (string, error) {
	fallback := savedWorkspace(eff)
	if flagWorkspace == "" && fallback == "" {
		if me, err := c.Me(ctx); err == nil && me.Auth.WorkspaceID != nil {
			fallback = strconv.FormatUint(uint64(*me.Auth.WorkspaceID), 10)
		}
	}
	return c.ResolveWorkspaceName(ctx, flagWorkspace, fallback)
}

func itoa(n int) string { return strconv.Itoa(n) }

// readFileOrStdin trims the trailing newline so `echo secret | … -` yields the value without a stray \n.
func readFileOrStdin(path string) (string, error) {
	var (
		b   []byte
		err error
	)
	if path == "-" {
		b, err = io.ReadAll(os.Stdin)
	} else {
		b, err = os.ReadFile(path)
	}
	if err != nil {
		return "", err
	}
	return strings.TrimRight(string(b), "\n"), nil
}

func structured() bool { return flagJSON || flagOutput == "json" || flagOutput == "yaml" }

func wide() bool { return flagOutput == "wide" }

func emit(v any) error {
	if flagOutput == "yaml" {
		return yaml.NewEncoder(os.Stdout).Encode(v)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// resolveAppRef needs no request: the server resolves a name, uid or id in the path.
func resolveAppRef(eff *config.Effective, ref string) (string, error) {
	if ref == "" && eff.App != nil {
		if eff.App.Name != "" {
			ref = eff.App.Name
		} else if eff.App.ID != 0 {
			ref = strconv.FormatUint(uint64(eff.App.ID), 10)
		}
	}
	if ref == "" {
		return "", fmt.Errorf("no application specified — pass it as the first argument, or bind a default with `miabi use <app>`")
	}
	return ref, nil
}

func appArg(args []string) string {
	if len(args) > 0 {
		return args[0]
	}
	return ""
}

func completeApps(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	ctx := context.Background()
	c, eff, err := newClient()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	ws, err := workspaceRef(ctx, c, eff)
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	apps, err := c.Apps(ctx, ws)
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var out []string
	for _, a := range apps {
		if toComplete == "" || strings.HasPrefix(a.Name, toComplete) {
			out = append(out, a.Name)
		}
	}
	return out, cobra.ShellCompDirectiveNoFileComp
}
