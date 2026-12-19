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
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/miabi-io/cli/internal/api"
	"github.com/miabi-io/cli/internal/ui"
	"github.com/spf13/cobra"
)

var (
	applyFiles  []string
	applyPrune  bool
	applyDryRun bool
	applyForce  bool
)

func init() {
	f := applyCmd.Flags()
	f.StringArrayVarP(&applyFiles, "file", "f", nil, "manifest file, directory or http(s) URL; repeat for several, or '-' for stdin (required)")
	f.BoolVar(&applyPrune, "prune", false, "delete managed resources absent from the bundle")
	f.BoolVar(&applyDryRun, "dry-run", false, "show the plan without applying")
	f.BoolVar(&applyForce, "force", false, "change resources a GitOps project owns (its next sync reverts them)")
	_ = applyCmd.MarkFlagRequired("file")
	rootCmd.AddCommand(applyCmd)
}

var applyCmd = &cobra.Command{
	Use:   "apply -f stack.yaml [--prune] [--dry-run] [--force]",
	Short: "Converge the workspace to a bundle of miabi.io/v1 manifests",
	Long: "Reads one or more miabi.io/v1 YAML manifests and converges the workspace to\n" +
		"them via the apply API. --dry-run prints the plan; --prune deletes resources\n" +
		"a previous miabi apply created that are absent from the bundle (never a\n" +
		"GitOps project's). Resources a GitOps project owns are refused unless\n" +
		"--force. Exits non-zero if any resource fails to converge.",
	RunE: func(cmd *cobra.Command, _ []string) error {
		ctx := context.Background()
		bundle, err := readManifests(applyFiles)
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

		if applyDryRun {
			plan, err := c.PlanApply(ctx, ws, bundle, applyPrune, applyForce)
			if err != nil {
				return err
			}
			if structured() {
				return emit(plan)
			}
			printChanges(plan.Changes)
			printPlanWarnings(plan)
			fmt.Println("\n(dry run — nothing was applied)")
			return nil
		}

		res, err := c.Apply(ctx, ws, bundle, applyPrune, applyForce)
		if err != nil {
			return err
		}
		if structured() {
			_ = emit(res)
		} else {
			if res.Plan != nil {
				printChanges(res.Plan.Changes)
				printPlanWarnings(res.Plan)
			}
			fmt.Printf("\nApplied %d resource(s).\n", res.Applied)
			for _, f := range res.Failures {
				fmt.Fprintf(os.Stderr, "  ✗ %s/%s (%s): %s\n", f.Kind, f.Name, f.Action, f.Error)
			}
		}
		if len(res.Failures) > 0 {
			return fmt.Errorf("%d resource(s) failed to apply", len(res.Failures))
		}
		return nil
	},
}

func printPlanWarnings(p *api.Plan) {
	for _, w := range p.Warnings {
		ui.Warn("%s", w)
	}
}

// readManifests bundles the files as one multi-document YAML; "-" is stdin, a URL is fetched, a directory is walked.
func readManifests(files []string) (string, error) {
	var docs []string
	add := func(data []byte) {
		if doc := strings.TrimSpace(string(data)); doc != "" {
			docs = append(docs, doc)
		}
	}
	for _, name := range files {
		if name == "-" {
			data, err := io.ReadAll(os.Stdin)
			if err != nil {
				return "", fmt.Errorf("read stdin: %w", err)
			}
			add(data)
			continue
		}
		if isManifestURL(name) {
			data, err := fetchManifest(name)
			if err != nil {
				return "", err
			}
			add(data)
			continue
		}
		paths, err := manifestPaths(name)
		if err != nil {
			return "", err
		}
		for _, p := range paths {
			data, err := os.ReadFile(p)
			if err != nil {
				return "", fmt.Errorf("read %s: %w", p, err)
			}
			add(data)
		}
	}
	return strings.Join(docs, "\n---\n"), nil
}

const maxManifestBytes = 10 << 20

var manifestHTTP = &http.Client{Timeout: 30 * time.Second}

func isManifestURL(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "http://")
}

// fetchManifest GETs a manifest without the CLI's credentials, which belong to the Miabi API only.
func fetchManifest(url string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", url, err)
	}
	req.Header.Set("User-Agent", "miabi-cli/"+api.Version)
	resp, err := manifestHTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("fetch %s: %s", url, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxManifestBytes+1))
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", url, err)
	}
	if len(data) > maxManifestBytes {
		return nil, fmt.Errorf("fetch %s: larger than %d MiB", url, maxManifestBytes>>20)
	}
	return data, nil
}

// manifestPaths lists a directory's .yaml/.yml files in path order, matching what a Git source reads.
func manifestPaths(name string) ([]string, error) {
	info, err := os.Stat(name)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	if !info.IsDir() {
		return []string{name}, nil
	}
	var paths []string
	err = filepath.WalkDir(name, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		switch strings.ToLower(filepath.Ext(p)) {
		case ".yaml", ".yml":
			paths = append(paths, p)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("%s: no .yaml or .yml files in the directory", name)
	}
	sort.Strings(paths)
	return paths, nil
}

func printChanges(changes []api.Change) {
	var shown int
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "ACTION\tKIND\tNAME\tREASON")
	for _, ch := range changes {
		if ch.Action == "noop" {
			continue
		}
		shown++
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", symbolFor(ch.Action)+ch.Action, ch.Kind, ch.Name, ch.Reason)
		for _, f := range ch.Fields {
			fmt.Fprintf(tw, "\t\t  %s\t%s → %s\n", f.Field, planValue(f.From), planValue(f.To))
		}
	}
	_ = tw.Flush()
	if shown == 0 {
		fmt.Println("No changes — the workspace already matches the bundle.")
	}
}

func planValue(v string) string {
	switch {
	case v == "":
		return "∅"
	case len([]rune(v)) > 60:
		return string([]rune(v)[:59]) + "…"
	}
	return v
}

func symbolFor(action string) string {
	switch action {
	case "create":
		return "+ "
	case "delete":
		return "- "
	case "update":
		return "~ "
	default:
		return "  "
	}
}
