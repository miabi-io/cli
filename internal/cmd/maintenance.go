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
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/miabi-io/cli/internal/host"
	"github.com/spf13/cobra"
)

// maintenanceDone is the last line the control plane prints when the command succeeded.
const maintenanceDone = "maintenance-ok"

type maintenanceOpts struct {
	level, message, reason, endsIn, startsAt, notice string
	pauseWork                                        bool
}

func newMaintenanceCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "maintenance",
		Short: "Start, schedule or end platform maintenance on this host",
		Long: "Runs inside the control-plane container, so it needs no API key and works while the\n" +
			"panel is unreachable. Platform admins can do the same from Admin → Maintenance.",
		Example: "  sudo miabi system maintenance status\n" +
			"  sudo miabi system maintenance start --pause-work --ends-in 30m\n" +
			"  sudo miabi system maintenance schedule --at 2026-12-20T02:00:00Z --ends-in 1h --notice 24h\n" +
			"  sudo miabi system maintenance end",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}

	status := &cobra.Command{
		Use:           "status",
		Short:         "Show the active and scheduled maintenance windows",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE:          func(*cobra.Command, []string) error { return runMaintenance("status") },
	}

	var o maintenanceOpts
	start := &cobra.Command{
		Use:           "start",
		Short:         "Put the platform in maintenance now",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE:          func(*cobra.Command, []string) error { return runMaintenance("start", o.args()...) },
	}
	addMaintenanceFlags(start, &o)

	var so maintenanceOpts
	schedule := &cobra.Command{
		Use:           "schedule",
		Short:         "Schedule maintenance for later, with optional advance notice to users (Enterprise)",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(*cobra.Command, []string) error {
			if strings.TrimSpace(so.startsAt) == "" {
				return errors.New("--at is required: an RFC 3339 time, or a delay such as 2h")
			}
			return runMaintenance("start", so.args()...)
		},
	}
	addMaintenanceFlags(schedule, &so)
	schedule.Flags().StringVar(&so.startsAt, "at", "", "when it starts: an RFC 3339 time, or a delay such as 2h")
	schedule.Flags().StringVar(&so.notice, "notice", "", "show users a banner this long before it starts, e.g. 24h")

	end := &cobra.Command{
		Use:           "end",
		Short:         "End the active maintenance window",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE:          func(*cobra.Command, []string) error { return runMaintenance("end") },
	}

	cancel := &cobra.Command{
		Use:           "cancel <id>",
		Short:         "Cancel a scheduled maintenance window (ids come from status)",
		Args:          cobra.ExactArgs(1),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE:          func(_ *cobra.Command, args []string) error { return runMaintenance("cancel", "--id", args[0]) },
	}

	c.AddCommand(status, start, schedule, end, cancel)
	return c
}

func addMaintenanceFlags(c *cobra.Command, o *maintenanceOpts) {
	c.Flags().StringVar(&o.level, "level", "full", "full (users see a maintenance screen) or read_only (users can only read)")
	c.Flags().StringVarP(&o.message, "message", "m", "", "the message users see")
	c.Flags().StringVar(&o.reason, "reason", "", "an internal note for platform admins")
	c.Flags().StringVar(&o.endsIn, "ends-in", "", "expected duration, e.g. 30m; it ends by itself then (empty: end it yourself)")
	c.Flags().BoolVar(&o.pauseWork, "pause-work", false, "hold deploys, pipelines, backups and scheduled jobs until it ends")
}

func (o maintenanceOpts) args() []string {
	args := []string{"--level", o.level, "--source", "cli"}
	for _, f := range []struct{ name, value string }{
		{"--message", o.message}, {"--reason", o.reason}, {"--ends-in", o.endsIn},
		{"--starts-at", o.startsAt}, {"--notice", o.notice},
	} {
		if strings.TrimSpace(f.value) != "" {
			args = append(args, f.name, f.value)
		}
	}
	if o.pauseWork {
		args = append(args, "--pause-work")
	}
	return args
}

func runMaintenance(action string, args ...string) error {
	lines, err := execMaintenance(context.Background(), action, args...)
	for _, l := range lines {
		fmt.Println(l)
	}
	return err
}

func execMaintenance(ctx context.Context, action string, args ...string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	out, code, err := host.ExecControlPlane(ctx, append([]string{"maintenance", action}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("cannot reach the control plane container: %w", err)
	}
	var lines []string
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		if l = strings.TrimRight(l, "\r"); l != "" {
			lines = append(lines, l)
		}
	}
	if code == 0 && len(lines) > 0 && lines[len(lines)-1] == maintenanceDone {
		return lines[:len(lines)-1], nil
	}
	if strings.Contains(strings.ToLower(out), "unknown command") {
		return lines, errors.New("this Miabi version has no maintenance command; it arrives with the upgrade")
	}
	if len(lines) > 0 {
		return lines, errors.New(lines[len(lines)-1])
	}
	return lines, errors.New("the maintenance command failed")
}

type upgradeMaintenance struct {
	on    bool
	level string
}

// The window opens in the running control plane and closes in its replacement, both through docker exec.
func (m upgradeMaintenance) hook() (func(ctx context.Context, container string) (func(ctx context.Context) error, error), error) {
	if !m.on {
		return nil, nil
	}
	if m.level != "full" && m.level != "read_only" {
		return nil, fmt.Errorf("--maintenance-level must be full or read_only, not %q", m.level)
	}
	return func(ctx context.Context, _ string) (func(ctx context.Context) error, error) {
		if _, err := execMaintenance(ctx, "start", "--level", m.level, "--pause-work", "--source", "upgrade",
			"--message", "Miabi is being upgraded and will be back in a few minutes."); err != nil {
			return nil, err
		}
		return func(ctx context.Context) error {
			_, err := execMaintenance(ctx, "end", "--source", "upgrade")
			return err
		}, nil
	}, nil
}
