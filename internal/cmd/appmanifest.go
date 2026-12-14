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
	"os"

	"github.com/spf13/cobra"
)

func init() {
	appManifestCmd.Flags().Bool("include-jobs", false, "also export the app's Jobs and CronJobs")
	appCmd.AddCommand(appManifestCmd)
}

var appManifestCmd = &cobra.Command{
	Use:     "manifest [app]",
	Aliases: []string{"export"},
	Short:   "Print the application as a miabi.io/v1 manifest",
	Long: "Exports the application as it runs on the server, ready to commit and `miabi apply`.\n" +
		"Secret environment variables are listed by name with an empty value. An app managed\n" +
		"by a GitSource is refused: its manifest already lives in that repository.",
	Example: "  miabi apps manifest web > web.yaml\n" +
		"  miabi apps manifest web --include-jobs",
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
		jobs, _ := cmd.Flags().GetBool("include-jobs")
		out, err := c.AppManifest(ctx, ws, appRef, jobs)
		if err != nil {
			return err
		}
		_, err = os.Stdout.Write(out)
		return err
	},
}
