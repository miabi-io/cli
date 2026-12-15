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

func init() {
	workspaceCmd.AddCommand(workspaceListCmd, workspaceShowCmd, workspaceSwitchCmd)
	rootCmd.AddCommand(workspaceCmd)
}

var workspaceCmd = &cobra.Command{
	Use:     "workspace",
	Aliases: []string{"ws"},
	Short:   "Manage the active workspace, and move workspaces between Miabi servers",
	Long: `Manage the active workspace, and move workspaces between Miabi servers.

Without a subcommand, list your workspaces. Switch with "miabi ws use <name>".`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		return workspaceListCmd.RunE(cmd, nil)
	},
}

var workspaceListCmd = &cobra.Command{
	Use:     "list",
	Aliases: []string{"ls"},
	Short:   "List the workspaces you can access",
	RunE: func(cmd *cobra.Command, _ []string) error {
		c, _, err := newClient()
		if err != nil {
			return err
		}
		ws, err := c.Workspaces(context.Background())
		if err != nil {
			return err
		}
		if structured() {
			return emit(ws)
		}
		active := ""
		if f, ferr := config.Load(); ferr == nil {
			if cur := f.Selected(flagContext); cur != nil && cur.Workspace != nil {
				active = cur.Workspace.Name
			}
		}
		t := ui.NewTable("", "NAME", "DISPLAY NAME", "ROLE")
		for _, w := range ws {
			marker := " "
			if w.Name == active {
				marker = ui.Cyan("→")
			}
			t.Row(marker, w.Name, w.DisplayName, w.Role)
		}
		t.Print()
		return nil
	},
}

var workspaceShowCmd = &cobra.Command{
	Use:   "show",
	Short: "Show the active workspace (from config)",
	RunE: func(cmd *cobra.Command, _ []string) error {
		f, err := config.Load()
		if err != nil {
			return err
		}
		cur := f.Selected(flagContext)
		if cur == nil || cur.Workspace == nil {
			fmt.Println("No active workspace. Set one with `miabi workspace switch <name>`.")
			return nil
		}
		if structured() {
			return emit(cur.Workspace)
		}
		label := cur.Workspace.Name
		if cur.Workspace.DisplayName != "" {
			label = fmt.Sprintf("%s (%s)", cur.Workspace.DisplayName, cur.Workspace.Name)
		}
		ui.Info("Active workspace: %s", ui.Bold(label))
		if cur.App != nil {
			ui.Info("Current app: %s", ui.Bold(cur.App.Name))
		}
		return nil
	},
}

var workspaceSwitchCmd = &cobra.Command{
	Use:               "switch <name-or-id>",
	Aliases:           []string{"use"},
	Short:             "Set the active workspace, persisting it to config",
	Args:              cobra.ExactArgs(1),
	ValidArgsFunction: completeWorkspaces,
	RunE: func(cmd *cobra.Command, args []string) error {
		c, eff, err := newClient()
		if err != nil {
			return err
		}
		ws, err := c.Workspaces(context.Background())
		if err != nil {
			return err
		}
		w, err := findWorkspace(ws, args[0])
		if err != nil {
			return err
		}
		f, err := config.Load()
		if err != nil {
			return err
		}
		cur, err := bindContext(f, eff)
		if err != nil {
			return err
		}
		bindWorkspace(cur, w)
		if err := config.Save(f); err != nil {
			return err
		}
		fmt.Printf("Active workspace is now %s [id %d]\n", workspaceLabel(w), w.ID)
		return nil
	},
}

func findWorkspace(ws []api.Workspace, ref string) (api.Workspace, error) {
	idMatch, _ := strconv.ParseUint(ref, 10, 64)
	for _, w := range ws {
		if w.Name == ref || w.UID == ref || (idMatch != 0 && w.ID == uint(idMatch)) {
			return w, nil
		}
	}
	return api.Workspace{}, fmt.Errorf("workspace %q not found among your workspaces", ref)
}

func bindWorkspace(cur *config.Context, w api.Workspace) {
	// The bound app belongs to the old workspace, so clear it when the workspace changes.
	if cur.Workspace == nil || cur.Workspace.ID != w.ID {
		cur.App = nil
	}
	cur.Workspace = &config.WorkspaceRef{ID: w.ID, Name: w.Name, DisplayName: w.DisplayName}
}

func workspaceLabel(w api.Workspace) string {
	if w.DisplayName != "" {
		return fmt.Sprintf("%s (%s)", w.DisplayName, w.Name)
	}
	return w.Name
}

func completeWorkspaces(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	c, _, err := newClient()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	ws, err := c.Workspaces(context.Background())
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var out []string
	for _, w := range ws {
		if strings.HasPrefix(w.Name, toComplete) {
			out = append(out, w.Name+"\t"+w.DisplayName)
		}
	}
	return out, cobra.ShellCompDirectiveNoFileComp
}
