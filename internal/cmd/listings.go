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
	"time"

	"github.com/miabi-io/cli/internal/api"
	"github.com/miabi-io/cli/internal/ui"
	"github.com/spf13/cobra"
)

var jobRunsApp string

func init() {
	routesCmd.AddCommand(routesLsCmd)
	domainsCmd.AddCommand(domainsLsCmd)
	jobRunsCmd.Flags().StringVar(&jobRunsApp, "app", "", "only runs of this application")
	_ = jobRunsCmd.RegisterFlagCompletionFunc("app", completeApps)
	addSortFlag(domainsLsCmd, "name", "verified", "created_at")
	addSortFlag(jobRunsCmd, "name", "status", "started_at", "finished_at", "created_at")
	jobsCmd.AddCommand(jobsLsCmd, jobRunsCmd)
	cronJobsCmd.AddCommand(cronJobsLsCmd)
	rootCmd.AddCommand(routesCmd, domainsCmd, jobsCmd, cronJobsCmd)
}

var routesCmd = &cobra.Command{
	Use:     "routes",
	Aliases: []string{"route"},
	Short:   "Inspect the workspace's routes",
}

var domainsCmd = &cobra.Command{
	Use:     "domains",
	Aliases: []string{"domain"},
	Short:   "Inspect the workspace's owned domains",
}

var jobsCmd = &cobra.Command{
	Use:     "jobs",
	Aliases: []string{"job"},
	Short:   "Inspect declared jobs and recent job runs",
}

var cronJobsCmd = &cobra.Command{
	Use:     "cronjobs",
	Aliases: []string{"cronjob", "cron"},
	Short:   "Inspect the workspace's scheduled jobs",
}

func listContext() (context.Context, *api.Client, string, error) {
	ctx := context.Background()
	c, eff, err := newClient()
	if err != nil {
		return ctx, nil, "", err
	}
	ws, err := workspaceRef(ctx, c, eff)
	return ctx, c, ws, err
}

// appNames maps application ids to names; the list endpoints return ids only.
func appNames(ctx context.Context, c *api.Client, ws string) (map[uint]string, error) {
	apps, err := c.Apps(ctx, ws)
	if err != nil {
		return nil, err
	}
	out := make(map[uint]string, len(apps))
	for _, a := range apps {
		out[a.ID] = a.Name
	}
	return out, nil
}

func nameOf(names map[uint]string, id uint, known string) string {
	if known != "" {
		return known
	}
	if n, ok := names[id]; ok {
		return n
	}
	return fmt.Sprintf("#%d", id)
}

var routesLsCmd = &cobra.Command{
	Use:     "ls",
	Aliases: []string{"list"},
	Short:   "List routes in the workspace",
	RunE: func(_ *cobra.Command, _ []string) error {
		ctx, c, ws, err := listContext()
		if err != nil {
			return err
		}
		routes, err := c.Routes(ctx, ws)
		if err != nil {
			return err
		}
		names, err := appNames(ctx, c, ws)
		if err != nil {
			return err
		}
		for i := range routes {
			routes[i].AppName = nameOf(names, routes[i].ApplicationID, routes[i].AppName)
		}
		if structured() {
			return emit(routes)
		}
		if len(routes) == 0 {
			ui.Info("No routes in this workspace.")
			return nil
		}
		t := ui.NewTable("NAME", "HOSTS", "PATH", "APP", "TLS", "STATUS")
		for _, r := range routes {
			t.Row(r.Name, strings.Join(r.Hosts, ","), r.Path, r.AppName, r.TLSMode, routeState(r))
		}
		t.Print()
		return nil
	},
}

func routeState(r api.Route) string {
	switch {
	case !r.Enabled:
		return "disabled"
	case r.Maintenance.Enabled:
		return "maintenance"
	default:
		return r.Status
	}
}

var domainsLsCmd = &cobra.Command{
	Use:     "ls",
	Aliases: []string{"list"},
	Short:   "List owned domains and their verification state",
	RunE: func(cmd *cobra.Command, _ []string) error {
		sort, err := sortValue(cmd)
		if err != nil {
			return err
		}
		ctx, c, ws, err := listContext()
		if err != nil {
			return err
		}
		domains, err := c.Domains(ctx, ws, sort)
		if err != nil {
			return err
		}
		if structured() {
			return emit(domains)
		}
		if len(domains) == 0 {
			ui.Info("No domains in this workspace.")
			return nil
		}
		t := ui.NewTable("NAME", "VERIFIED", "TLS", "CERTIFICATE", "WILDCARD")
		for _, d := range domains {
			verified := "no"
			switch {
			case d.Banned:
				verified = "banned"
			case d.Verified:
				verified = "yes"
			}
			cert := d.CertificateName
			if cert == "" {
				cert = "-"
			}
			t.Row(d.Name, verified, d.TLSMode, cert, fmt.Sprint(d.Wildcard))
		}
		t.Print()
		return nil
	},
}

var jobsLsCmd = &cobra.Command{
	Use:     "ls",
	Aliases: []string{"list"},
	Short:   "List declared jobs (kind: Job)",
	RunE: func(_ *cobra.Command, _ []string) error {
		ctx, c, ws, err := listContext()
		if err != nil {
			return err
		}
		jobs, err := c.JobDefinitions(ctx, ws)
		if err != nil {
			return err
		}
		names, err := appNames(ctx, c, ws)
		if err != nil {
			return err
		}
		for i := range jobs {
			jobs[i].AppName = nameOf(names, jobs[i].ApplicationID, jobs[i].AppName)
		}
		if structured() {
			return emit(jobs)
		}
		if len(jobs) == 0 {
			ui.Info("No declared jobs in this workspace.")
			return nil
		}
		t := ui.NewTable("NAME", "APP", "COMMAND")
		for _, j := range jobs {
			t.Row(j.Name, j.AppName, strings.Join(j.Command, " "))
		}
		t.Print()
		return nil
	},
}

var jobRunsCmd = &cobra.Command{
	Use:   "runs [--app <app>]",
	Short: "List recent job runs, newest first unless --sort says otherwise",
	RunE: func(cmd *cobra.Command, _ []string) error {
		sort, err := sortValue(cmd)
		if err != nil {
			return err
		}
		ctx, c, ws, err := listContext()
		if err != nil {
			return err
		}
		names, err := appNames(ctx, c, ws)
		if err != nil {
			return err
		}
		var appID uint
		if jobRunsApp != "" {
			for id, n := range names {
				if n == jobRunsApp {
					appID = id
				}
			}
			if appID == 0 {
				return fmt.Errorf("application %q not found", jobRunsApp)
			}
		}
		runs, err := c.JobRuns(ctx, ws, appID, sort)
		if err != nil {
			return err
		}
		for i := range runs {
			runs[i].AppName = nameOf(names, runs[i].ApplicationID, runs[i].AppName)
		}
		if structured() {
			return emit(runs)
		}
		if len(runs) == 0 {
			ui.Info("No job runs yet.")
			return nil
		}
		t := ui.NewTable("ID", "NAME", "APP", "STATUS", "SOURCE", "STARTED", "DURATION")
		for _, r := range runs {
			t.Row(r.ID, r.Name, r.AppName, r.Status, r.Source, ui.Age(deref(r.StartedAt)), runDuration(r))
		}
		t.Print()
		return nil
	},
}

func deref(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

func runDuration(r api.JobRun) string {
	if r.StartedAt == nil || r.FinishedAt == nil {
		return "-"
	}
	return r.FinishedAt.Sub(*r.StartedAt).Round(time.Second).String()
}

var cronJobsLsCmd = &cobra.Command{
	Use:     "ls",
	Aliases: []string{"list"},
	Short:   "List scheduled jobs",
	RunE: func(_ *cobra.Command, _ []string) error {
		ctx, c, ws, err := listContext()
		if err != nil {
			return err
		}
		crons, err := c.CronJobs(ctx, ws)
		if err != nil {
			return err
		}
		names, err := appNames(ctx, c, ws)
		if err != nil {
			return err
		}
		for i := range crons {
			crons[i].AppName = nameOf(names, crons[i].ApplicationID, crons[i].AppName)
		}
		if structured() {
			return emit(crons)
		}
		if len(crons) == 0 {
			ui.Info("No cronjobs in this workspace.")
			return nil
		}
		t := ui.NewTable("NAME", "APP", "SCHEDULE (UTC)", "ENABLED", "LAST RUN")
		for _, cj := range crons {
			t.Row(cj.Name, cj.AppName, cj.Schedule, fmt.Sprint(cj.Enabled), ui.Age(deref(cj.LastRunAt)))
		}
		t.Print()
		return nil
	},
}
