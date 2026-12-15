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
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/miabi-io/cli/internal/api"
	"github.com/miabi-io/cli/internal/ui"
	"github.com/spf13/cobra"
)

var topologyFiles []string

func init() {
	topologyCmd.Flags().StringArrayVarP(&topologyFiles, "file", "f", nil, "manifest file, directory or http(s) URL; repeat for several, or '-' for stdin (required)")
	_ = topologyCmd.MarkFlagRequired("file")
	gitopsCmd.AddCommand(gitopsLsCmd, gitopsTopologyCmd)
	rootCmd.AddCommand(topologyCmd, gitopsCmd)
}

var topologyCmd = &cobra.Command{
	Use:   "topology -f stack.yaml",
	Short: "Show a bundle's resources, their live status and the references between them",
	Long: "Graphs a bundle of miabi.io/v1 manifests against the workspace without applying\n" +
		"anything: each resource is synced, out of sync or missing, and the arrows are the\n" +
		"references between them (mounts, env templates, routes, jobs).",
	Example: "  miabi topology -f guestbook.yaml\n" +
		"  miabi topology -f manifests/ -o json",
	RunE: func(cmd *cobra.Command, _ []string) error {
		ctx := context.Background()
		bundle, err := readManifests(topologyFiles)
		if err != nil {
			return err
		}
		c, eff, err := newClient()
		if err != nil {
			return err
		}
		ws, err := workspaceRef(ctx, c, eff)
		if err != nil {
			return err
		}
		topo, err := c.ManifestTopology(ctx, ws, bundle)
		if err != nil {
			return err
		}
		if structured() {
			return emit(topo)
		}
		printTopology(os.Stdout, topo)
		return nil
	},
}

var gitopsCmd = &cobra.Command{
	Use:   "gitops",
	Short: "Inspect GitOps projects",
	Long:  "Lists the workspace's GitOps projects (git sources) and graphs what each one manages.",
	Example: "  miabi gitops ls\n" +
		"  miabi gitops topology production",
}

var gitopsLsCmd = &cobra.Command{
	Use:     "ls",
	Aliases: []string{"list"},
	Short:   "List GitOps projects in the workspace",
	RunE: func(cmd *cobra.Command, _ []string) error {
		ctx := context.Background()
		c, eff, err := newClient()
		if err != nil {
			return err
		}
		ws, err := workspaceRef(ctx, c, eff)
		if err != nil {
			return err
		}
		srcs, err := c.GitSources(ctx, ws)
		if err != nil {
			return err
		}
		if structured() {
			return emit(srcs)
		}
		t := ui.NewTable("ID", "NAME", "REPOSITORY", "REF", "PATH", "STATUS", "AGE")
		for _, s := range srcs {
			t.Row(strconv.FormatUint(uint64(s.ID), 10), s.Name, s.RepoURL, s.Ref, s.Path, ui.Status(s.Status), ui.Age(s.CreatedAt))
		}
		t.Print()
		return nil
	},
}

var gitopsTopologyCmd = &cobra.Command{
	Use:   "topology <project>",
	Short: "Graph what a GitOps project manages against the live workspace",
	Long:  "Takes the project's name or numeric id. Reads the repository at its tracked ref, so it can take a few seconds.",
	Args:  cobra.ExactArgs(1),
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
		id, err := gitSourceID(ctx, c, ws, args[0])
		if err != nil {
			return err
		}
		topo, err := c.GitSourceTopology(ctx, ws, id)
		if err != nil {
			return err
		}
		if structured() {
			return emit(topo)
		}
		printTopology(os.Stdout, topo)
		return nil
	},
}

func gitSourceID(ctx context.Context, c *api.Client, ws, ref string) (uint, error) {
	if n, err := strconv.ParseUint(ref, 10, 64); err == nil && n > 0 {
		return uint(n), nil
	}
	srcs, err := c.GitSources(ctx, ws)
	if err != nil {
		return 0, err
	}
	for _, s := range srcs {
		if s.Name == ref {
			return s.ID, nil
		}
	}
	return 0, fmt.Errorf("no GitOps project named %q in this workspace", ref)
}

func topologyStatus(s string) string {
	label := strings.ReplaceAll(s, "_", " ")
	switch s {
	case "synced":
		return ui.Green("✓ " + label)
	case "out_of_sync":
		return ui.Yellow("~ " + label)
	case "missing":
		return ui.Cyan("+ " + label)
	case "orphaned":
		return ui.Red("- " + label)
	}
	return label
}

func printTopology(w io.Writer, t *api.Topology) {
	if t.Error != "" {
		fmt.Fprintf(w, "%s %s\n\n", ui.Yellow("!"), t.Error)
	}
	if len(t.Nodes) == 0 {
		fmt.Fprintln(w, "No resources.")
		return
	}
	out := map[string][]api.TopologyEdge{}
	for _, e := range t.Edges {
		out[e.From] = append(out[e.From], e)
	}
	counts := map[string]int{}
	for _, n := range t.Nodes {
		counts[n.Status]++
		line := fmt.Sprintf("%s %s  %s", ui.Dim(n.Kind), ui.Bold(n.Name), topologyStatus(n.Status))
		if n.Health != "" {
			line += "  " + ui.Status(n.Health)
		}
		fmt.Fprintln(w, line)
		for _, f := range n.Fields {
			fmt.Fprintf(w, "    %s: %s → %s\n", f.Field, planValue(f.From), planValue(f.To))
		}
		for _, e := range out[n.Key] {
			fmt.Fprintf(w, "    → %s %s\n", strings.Replace(e.To, "/", " ", 1), ui.Dim("("+e.Type+")"))
		}
	}
	var parts []string
	for _, s := range []string{"synced", "out_of_sync", "missing", "orphaned"} {
		if counts[s] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", counts[s], strings.ReplaceAll(s, "_", " ")))
		}
	}
	fmt.Fprintf(w, "\n%s\n", strings.Join(parts, ", "))
}
