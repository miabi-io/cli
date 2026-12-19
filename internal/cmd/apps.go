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

package cmd

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/miabi-io/cli/internal/api"
	"github.com/miabi-io/cli/internal/config"
	"github.com/miabi-io/cli/internal/ui"
	"github.com/spf13/cobra"
)

var (
	appCreateImage       string
	appCreateTag         string
	appCreateGitRepo     string
	appCreateGitRef      string
	appCreateBuildMethod string
	appCreateBuild       buildFlags
	appCreatePort        int
	appCreateNode        string
	appCreateLocation    string
	appCreateUse         bool
	appCreateCommand     string
	appCreateEntrypoint  string
	appRmYes             bool
)

func init() {
	addSortFlag(appLsCmd, "name", "status", "node", "last_deployed_at", "created_at")
	f := appCreateCmd.Flags()
	f.StringVar(&appCreateImage, "image", "", "container image (image source, e.g. miabi/guestbook)")
	f.StringVar(&appCreateTag, "tag", "", "image tag (image source; default: latest)")
	f.StringVar(&appCreateGitRepo, "git-repo", "", "git clone URL (git source)")
	f.StringVar(&appCreateGitRef, "git-ref", "", "git branch/ref (git source)")
	f.StringVar(&appCreateBuildMethod, "build-method", "", "git build method: auto | dockerfile | buildpack")
	appCreateBuild.register(f)
	f.IntVar(&appCreatePort, "port", 0, "primary container port")
	f.StringVar(&appCreateCommand, "command", "", "override the image CMD (space-separated args)")
	f.StringVar(&appCreateEntrypoint, "entrypoint", "", `override the image ENTRYPOINT (space-separated); --entrypoint "" clears it`)
	f.StringVar(&appCreateNode, "node", "", nodeFlagHelp)
	f.StringVar(&appCreateLocation, "location", "", locationFlagHelp)
	f.BoolVar(&appCreateUse, "use", false, "bind the new app as the current app (like `miabi use`)")

	appRmCmd.Flags().BoolVarP(&appRmYes, "yes", "y", false, "skip the confirmation prompt")

	appInvalidateCacheCmd.ValidArgsFunction = completeApps

	appCmd.AddCommand(appLsCmd, appCreateCmd, appRmCmd, appStartCmd, appStopCmd, appRestartCmd, appInvalidateCacheCmd)
	rootCmd.AddCommand(appCmd)
}

var appCmd = &cobra.Command{
	Use:     "app",
	Aliases: []string{"apps", "application", "applications"},
	Short:   "Manage applications",
	Long: "Everything application-scoped: list, create, deploy, logs, status, releases,\n" +
		"rollback, env, and lifecycle (start/stop/restart). Each verb takes the app as\n" +
		"its first argument, or uses the one bound by `miabi use`.",
	Example: "  miabi apps ls\n" +
		"  miabi apps create web --image miabi/guestbook\n" +
		"  miabi apps deploy web --tag $GIT_SHA --wait\n" +
		"  miabi apps logs web\n" +
		"  miabi apps restart web\n" +
		"  miabi apps rm web",
}

var appInvalidateCacheCmd = &cobra.Command{
	Use:     "invalidate-cache [app]",
	Aliases: []string{"invalidate-build-cache"},
	Short:   "Invalidate the application's build cache",
	Long: "Names a new build cache generation, so the next build — a deploy or a pipeline\n" +
		"run — rebuilds every layer and repopulates the cache. Nothing is deleted, and a\n" +
		"build already in flight is unaffected.",
	Example: "  miabi apps invalidate-cache web",
	Args:    cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := context.Background()
		c, eff, err := newClient()
		if err != nil {
			return err
		}
		ws, err := workspaceRef(ctx, c, eff)
		if err != nil {
			return err
		}
		appRef, err := resolveAppRef(eff, appArg(args))
		if err != nil {
			return err
		}
		if err := c.InvalidateBuildCache(ctx, ws, appRef); err != nil {
			return err
		}
		ui.Success("Build cache of %s invalidated — the next build rebuilds every layer", ui.Bold(appRef))
		return nil
	},
}

var appCreateCmd = &cobra.Command{
	Use:   "create <name> (--image <img> | --git-repo <url>) [flags]",
	Short: "Create an application (from an image or a git repo)",
	Long: "Creates an app in the workspace. Provide --image for an image-source app or\n" +
		"--git-repo for a git-source app. The app is created but not deployed — run\n" +
		"`miabi deploy <app>` (or pass --use to bind it first).",
	Example: "  miabi apps create web --image miabi/guestbook --tag 1.0 --port 3000\n" +
		"  miabi apps create api --git-repo https://github.com/acme/api --git-ref main --use\n" +
		"  miabi apps create api --git-repo https://github.com/acme/mono --path services/api --build-arg VERSION=1.2",
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		source := ""
		switch {
		case appCreateGitRepo != "":
			source = "git"
		case appCreateImage != "":
			source = "image"
		default:
			return fmt.Errorf("specify a source: --image <img> or --git-repo <url>")
		}
		if appCreateImage != "" && appCreateGitRepo != "" {
			return fmt.Errorf("--image and --git-repo are mutually exclusive")
		}
		if source == "image" && appCreateBuild.set() {
			return fmt.Errorf("--path, --dockerfile, --target and --build-arg apply to a git source only")
		}
		buildOpts, err := appCreateBuild.options()
		if err != nil {
			return err
		}

		ctx := context.Background()
		c, eff, err := newClient()
		if err != nil {
			return err
		}
		ws, err := workspaceRef(ctx, c, eff)
		if err != nil {
			return err
		}
		serverID, node := nodeTarget(appCreateNode)
		app, err := c.CreateApp(ctx, ws, api.CreateAppRequest{
			ServerID:     serverID,
			Node:         node,
			Location:     appCreateLocation,
			DisplayName:  args[0],
			Name:         args[0],
			SourceType:   source,
			Image:        appCreateImage,
			Tag:          appCreateTag,
			GitRepo:      appCreateGitRepo,
			GitRef:       appCreateGitRef,
			BuildMethod:  appCreateBuildMethod,
			BuildOptions: buildOpts,
			Port:         appCreatePort,
			Command:      strings.Fields(appCreateCommand),
			Entrypoint:   entrypointFlag(cmd, appCreateEntrypoint),
		})
		if err != nil {
			return err
		}

		if appCreateUse {
			if f, ferr := config.Load(); ferr == nil {
				if cur, berr := bindContext(f, eff); berr != nil {
					ui.Warn("App not bound: %v", berr)
				} else {
					cur.App = &config.AppRef{ID: app.ID, Name: app.Name, DisplayName: app.DisplayName}
					_ = config.Save(f)
				}
			}
		}

		if structured() {
			return emit(app)
		}
		ui.Success("Created %s %s", ui.Bold(app.Name), ui.Dim(fmt.Sprintf("(%s)", source)))
		if appCreateUse {
			ui.Info("Now using %s", app.Name)
		}
		ui.Info("Deploy it: miabi apps deploy %s", app.Name)
		return nil
	},
}

var appRmCmd = &cobra.Command{
	Use:     "rm [app]",
	Aliases: []string{"delete", "destroy"},
	Short:   "Delete an application (removes its container and all releases)",
	Long: "Deletes the app from the workspace, stopping and removing its container and\n" +
		"deployment history. This cannot be undone. Uses the app bound by `miabi use`\n" +
		"when no argument is given; clears that binding if it was the deleted app.",
	Args:              cobra.MaximumNArgs(1),
	ValidArgsFunction: completeApps,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := context.Background()
		c, eff, err := newClient()
		if err != nil {
			return err
		}
		ws, err := workspaceRef(ctx, c, eff)
		if err != nil {
			return err
		}
		appRef, err := resolveAppRef(eff, appArg(args))
		if err != nil {
			return err
		}
		if !appRmYes && !structured() {
			prompt := fmt.Sprintf("Delete application %s and all its releases? This cannot be undone.", ui.Bold(appRef))

			if app, aerr := c.App(ctx, ws, appRef); aerr == nil && app.Status == "running" {
				prompt = fmt.Sprintf("Application %s is currently running. Deleting it stops and removes its container and all releases. This cannot be undone.\nDelete it?", ui.Bold(appRef))
			}
			if !ui.Confirm(prompt) {
				ui.Info("Aborted")
				return nil
			}
		}
		if err := c.DeleteApp(ctx, ws, appRef); err != nil {
			return err
		}
		// Clear the binding so later commands don't resolve a deleted app.
		if f, ferr := config.Load(); ferr == nil {
			if cur := f.Selected(flagContext); cur != nil && cur.App != nil && (cur.App.Name == appRef || strconv.FormatUint(uint64(cur.App.ID), 10) == appRef) {
				cur.App = nil
				_ = config.Save(f)
			}
		}
		if structured() {
			return emit(map[string]any{"deleted": true, "app": appRef})
		}
		ui.Success("Deleted %s", ui.Bold(appRef))
		return nil
	},
}

var appLsCmd = &cobra.Command{
	Use:     "ls",
	Aliases: []string{"list"},
	Short:   "List applications in the workspace",
	RunE: func(cmd *cobra.Command, _ []string) error {
		sort, err := sortValue(cmd)
		if err != nil {
			return err
		}
		ctx := context.Background()
		c, eff, err := newClient()
		if err != nil {
			return err
		}
		ws, err := workspaceRef(ctx, c, eff)
		if err != nil {
			return err
		}
		apps, err := c.AppsLive(ctx, ws, sort)
		if err != nil {
			return err
		}
		if structured() {
			return emit(apps)
		}
		bound := ""
		if eff.App != nil {
			bound = eff.App.Name
		}
		headers := []string{"", "NAME", "READY", "STATUS", "RESTARTS", "TAG", "AGE"}
		if wide() {
			headers = append(headers, "IMAGE", "RUNTIME", "NODE")
		}
		t := ui.NewTable(headers...)
		for _, a := range apps {
			marker := " "
			if a.Name == bound {
				marker = ui.Cyan("→")
			}
			row := append([]any{marker, a.Name}, appLiveCells(a)...)
			row = append(row, orDash(a.Tag), ui.Age(a.CreatedAt))
			if wide() {
				row = append(row, a.Image, orDash(a.RuntimeKind), orDash(firstNonEmpty(a.Node, a.ServerName)))
			}
			t.Row(row...)
		}
		t.Print()
		return nil
	},
}

// appLiveCells falls back to the stored status, with no readiness or restarts, when the server sent no live state.
func appLiveCells(a api.App) []any {
	if a.Live == nil {
		return []any{orDash(""), ui.Status(a.Status), orDash("")}
	}
	ready := fmt.Sprintf("%d/%d", a.Live.Ready, a.Live.Desired)
	if a.Live.Ready < a.Live.Desired {
		ready = ui.Yellow(ready)
	}
	restarts := strconv.Itoa(a.Live.RestartCount)
	if a.Live.RestartCount > 0 {
		restarts = ui.Yellow(restarts)
	}
	return []any{ready, ui.Status(a.Live.Status), restarts}
}

// Like docker run, an explicit empty --entrypoint clears the image ENTRYPOINT, which the API spells [""].
func entrypointFlag(cmd *cobra.Command, v string) []string {
	if !cmd.Flags().Changed("entrypoint") {
		return nil
	}
	if f := strings.Fields(v); len(f) > 0 {
		return f
	}
	return []string{""}
}
