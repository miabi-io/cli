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

package api

import (
	"context"
	"fmt"
	"time"
)

type Route struct {
	ID            uint     `json:"id"`
	Name          string   `json:"name"`
	DisplayName   string   `json:"display_name"`
	ApplicationID uint     `json:"application_id"`
	AppName       string   `json:"app_name,omitempty"`
	Hosts         []string `json:"hosts,omitempty"`
	Path          string   `json:"path"`
	TargetPort    int      `json:"target_port"`
	TLSMode       string   `json:"tls_mode"`
	Middlewares   []string `json:"middlewares,omitempty"`
	Enabled       bool     `json:"enabled"`
	Generated     bool     `json:"generated"`
	Status        string   `json:"status"`
	StatusReason  string   `json:"status_reason,omitempty"`
	Maintenance   struct {
		Enabled bool `json:"enabled"`
	} `json:"maintenance"`
}

type Domain struct {
	ID                uint       `json:"id"`
	Name              string     `json:"name"`
	TLSMode           string     `json:"tls_mode"`
	Wildcard          bool       `json:"wildcard"`
	Verified          bool       `json:"verified"`
	VerifiedAt        *time.Time `json:"verified_at,omitempty"`
	VerificationError string     `json:"verification_error,omitempty"`
	Banned            bool       `json:"banned"`
	ChallengeHost     string     `json:"challenge_host,omitempty"`
	ChallengeValue    string     `json:"challenge_value,omitempty"`
	CertificateID     *uint      `json:"certificate_id,omitempty"`
	CertificateName   string     `json:"certificate_name,omitempty"`
}

type JobDefinition struct {
	ID            uint     `json:"id"`
	Name          string   `json:"name"`
	ApplicationID uint     `json:"application_id"`
	AppName       string   `json:"app_name,omitempty"`
	Command       []string `json:"command"`
	Image         string   `json:"image,omitempty"`
	TimeoutSecs   int      `json:"timeout_secs"`
}

// JobRun omits the API's inline logs, which can be megabytes per run.
type JobRun struct {
	ID            uint       `json:"id"`
	Name          string     `json:"name"`
	ApplicationID uint       `json:"application_id"`
	AppName       string     `json:"app_name,omitempty"`
	CronJobID     *uint      `json:"cronjob_id,omitempty"`
	Command       []string   `json:"command"`
	Status        string     `json:"status"`
	ExitCode      *int       `json:"exit_code,omitempty"`
	Error         string     `json:"error,omitempty"`
	Source        string     `json:"source,omitempty"`
	Attempt       int        `json:"attempt,omitempty"`
	StartedAt     *time.Time `json:"started_at,omitempty"`
	FinishedAt    *time.Time `json:"finished_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}

type CronJob struct {
	ID                uint       `json:"id"`
	Name              string     `json:"name"`
	DisplayName       string     `json:"display_name"`
	ApplicationID     uint       `json:"application_id"`
	AppName           string     `json:"app_name,omitempty"`
	Schedule          string     `json:"schedule"`
	Command           []string   `json:"command"`
	Enabled           bool       `json:"enabled"`
	ConcurrencyPolicy string     `json:"concurrency_policy,omitempty"`
	LastRunAt         *time.Time `json:"last_run_at,omitempty"`
}

func (c *Client) Routes(ctx context.Context, ws string) ([]Route, error) {
	var out []Route
	return out, c.get(ctx, fmt.Sprintf("/api/v1/workspaces/%s/routes", ws), &out)
}

func (c *Client) Domains(ctx context.Context, ws, sort string) ([]Domain, error) {
	var out []Domain
	return out, c.get(ctx, withSort(fmt.Sprintf("/api/v1/workspaces/%s/domains", ws), sort), &out)
}

func (c *Client) JobDefinitions(ctx context.Context, ws string) ([]JobDefinition, error) {
	var out []JobDefinition
	return out, c.get(ctx, fmt.Sprintf("/api/v1/workspaces/%s/job-definitions", ws), &out)
}

// JobRuns returns the newest runs first; the server caps the list at 200.
func (c *Client) JobRuns(ctx context.Context, ws string, appID uint, sort string) ([]JobRun, error) {
	path := fmt.Sprintf("/api/v1/workspaces/%s/jobs", ws)
	if appID > 0 {
		path += fmt.Sprintf("?app_id=%d", appID)
	}
	var out []JobRun
	return out, c.get(ctx, withSort(path, sort), &out)
}

func (c *Client) CronJobs(ctx context.Context, ws string) ([]CronJob, error) {
	var out []CronJob
	return out, c.get(ctx, fmt.Sprintf("/api/v1/workspaces/%s/cronjobs", ws), &out)
}
