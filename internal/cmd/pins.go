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
	"strings"

	"github.com/miabi-io/cli/internal/api"
	"github.com/miabi-io/cli/internal/ui"
	"github.com/spf13/cobra"
)

var pinKinds = map[string]string{
	"app":      "application",
	"database": "database",
	"db":       "database",
	"volume":   "volume",
	"stack":    "stack",
}

func init() {
	pinCmd.AddCommand(pinLsCmd)
	rootCmd.AddCommand(pinCmd, unpinCmd)
}

var pinCmd = &cobra.Command{
	Use:               "pin <app|database|volume|stack> <name>",
	Short:             "Pin a resource so it leads its list, for you in this workspace",
	Args:              cobra.ExactArgs(2),
	ValidArgsFunction: completePinArgs,
	RunE: func(_ *cobra.Command, args []string) error {
		return setPin(args, true)
	},
}

var unpinCmd = &cobra.Command{
	Use:               "unpin <app|database|volume|stack> <name>",
	Short:             "Unpin a resource",
	Args:              cobra.ExactArgs(2),
	ValidArgsFunction: completePinArgs,
	RunE: func(_ *cobra.Command, args []string) error {
		return setPin(args, false)
	},
}

var pinLsCmd = &cobra.Command{
	Use:     "ls",
	Aliases: []string{"list"},
	Short:   "List your pinned resources in this workspace",
	Args:    cobra.NoArgs,
	RunE: func(_ *cobra.Command, _ []string) error {
		ctx, c, ws, err := listContext()
		if err != nil {
			return err
		}
		pins, err := c.Pins(ctx, ws)
		if err != nil {
			return err
		}
		if structured() {
			return emit(pins)
		}
		if len(pins) == 0 {
			ui.Info("Nothing pinned in this workspace.")
			return nil
		}
		t := ui.NewTable("KIND", "NAME", "PINNED")
		for _, p := range pins {
			t.Row(p.Kind, p.Name, p.CreatedAt.Local().Format("2006-01-02 15:04"))
		}
		t.Print()
		return nil
	},
}

func setPin(args []string, pin bool) error {
	kind, ok := pinKinds[strings.ToLower(args[0])]
	if !ok {
		return fmt.Errorf("cannot pin %q: use app, database, volume or stack", args[0])
	}
	ctx, c, ws, err := listContext()
	if err != nil {
		return err
	}
	id, err := resolvePinTarget(ctx, c, ws, kind, args[1])
	if err != nil {
		return err
	}
	if pin {
		err = c.Pin(ctx, ws, kind, id)
	} else {
		err = c.Unpin(ctx, ws, kind, id)
	}
	if err != nil {
		return err
	}
	if structured() {
		return emit(map[string]any{"kind": kind, "name": args[1], "pinned": pin})
	}
	if pin {
		ui.Success("Pinned %s %s", args[0], ui.Bold(args[1]))
	} else {
		ui.Success("Unpinned %s %s", args[0], ui.Bold(args[1]))
	}
	return nil
}

func resolvePinTarget(ctx context.Context, c *api.Client, ws, kind, ref string) (uint, error) {
	switch kind {
	case "application":
		a, err := c.App(ctx, ws, ref)
		if err != nil {
			return 0, err
		}
		return a.ID, nil
	case "database":
		return c.ResolveDatabaseID(ctx, ws, ref)
	case "volume":
		return c.ResolveVolumeID(ctx, ws, ref)
	default:
		return c.ResolveStackID(ctx, ws, ref)
	}
}

func completePinArgs(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) == 0 {
		return []string{"app", "database", "volume", "stack"}, cobra.ShellCompDirectiveNoFileComp
	}
	if len(args) > 1 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	switch pinKinds[strings.ToLower(args[0])] {
	case "application":
		return completeApps(cmd, nil, toComplete)
	case "database":
		return completeDatabases(cmd, nil, toComplete)
	case "volume":
		return completeVolumes(cmd, nil, toComplete)
	case "stack":
		return completeStacks(cmd, nil, toComplete)
	}
	return nil, cobra.ShellCompDirectiveNoFileComp
}
