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

	"github.com/miabi-io/cli/internal/api"
	"github.com/miabi-io/cli/internal/ui"
	"github.com/spf13/cobra"
)

func init() {
	appReplicasCmd.ValidArgsFunction = completeApps
	appScaleCmd.ValidArgsFunction = completeApps
	appCmd.AddCommand(appReplicasCmd, appScaleCmd)
}

var appReplicasCmd = &cobra.Command{
	Use:   "replicas [app]",
	Short: "List the container replicas of an application",
	Long: "Lists each replica with its node, state, release and restarts. A single container\n" +
		"and a Swarm service have no replicas of their own here; see `miabi apps status`.",
	Example: "  miabi apps replicas web",
	Args:    cobra.MaximumNArgs(1),
	RunE: func(_ *cobra.Command, args []string) error {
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
		reps, err := c.Replicas(ctx, ws, appRef)
		if err != nil {
			return err
		}
		if structured() {
			return emit(reps)
		}
		t := ui.NewTable("REPLICA", "NODE", "STATE", "RELEASE", "RESTARTS", "REASON")
		for _, r := range reps {
			t.Row(replicaRow(r)...)
		}
		t.Print()
		return nil
	},
}

func replicaRow(r api.Replica) []any {
	num, state, release := itoa(r.Number()), r.State, "-"
	if r.Canary {
		num += " (canary)"
	}
	if r.DesiredState == "shutdown" {
		state = "stopping"
	}
	if r.Release > 0 {
		release = "v" + itoa(r.Release)
	}
	return []any{num, dash(r.NodeName), ui.Status(state), release, itoa(r.Restarts), dash(r.Message)}
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

var appScaleCmd = &cobra.Command{
	Use:   "scale [app] <replicas>",
	Short: "Set how many replicas an application runs",
	Long: "Sets the replica count. The first step from one container to several is a rolling\n" +
		"deploy of the running image; later changes apply at once.",
	Example: "  miabi apps scale web 3\n  miabi apps scale 3        # the bound app",
	Args:    cobra.RangeArgs(1, 2),
	RunE: func(_ *cobra.Command, args []string) error {
		n, err := strconv.Atoi(args[len(args)-1])
		if err != nil || n < 1 {
			return fmt.Errorf("replicas must be a number of at least 1, got %q", args[len(args)-1])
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
		appRef, err := resolveAppRef(eff, appArg(args[:len(args)-1]))
		if err != nil {
			return err
		}
		if err := c.ScaleApp(ctx, ws, appRef, n); err != nil {
			return err
		}
		ui.Success("Scaling %s to %d", ui.Bold(appRef), n)
		return nil
	},
}
