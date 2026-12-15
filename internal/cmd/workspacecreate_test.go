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
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/miabi-io/cli/internal/api"
	"github.com/miabi-io/cli/internal/config"
)

func runWorkspaceCreate(t *testing.T, use bool, status int, reply string) (api.CreateWorkspaceRequest, *config.Context, error) {
	var sent api.CreateWorkspaceRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/workspaces" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&sent)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, reply)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("MIABI_CONFIG", filepath.Join(t.TempDir(), "config.yaml"))
	t.Setenv("MIABI_SERVER", srv.URL)
	t.Setenv("MIABI_TOKEN", "mb_test")
	wsCreateDisplayName, wsCreateUse = "Demo", use
	t.Cleanup(func() { wsCreateDisplayName, wsCreateUse = "", false })

	err := workspaceCreateCmd.RunE(workspaceCreateCmd, []string{"demo"})
	f, lerr := config.Load()
	if lerr != nil {
		t.Fatal(lerr)
	}
	return sent, f.CurrentContext(), err
}

func TestWorkspaceCreateSendsNameAndBindsWithUse(t *testing.T) {
	sent, ctx, err := runWorkspaceCreate(t, true, http.StatusCreated,
		`{"success":true,"data":{"id":9,"name":"demo-2","display_name":"Demo"}}`)
	if err != nil {
		t.Fatal(err)
	}
	if sent.Name != "demo" || sent.DisplayName != "Demo" {
		t.Fatalf("sent %+v", sent)
	}
	// The suffixed name the server chose is what gets bound, not the one asked for.
	if ctx == nil || ctx.Workspace == nil || ctx.Workspace.ID != 9 || ctx.Workspace.Name != "demo-2" {
		t.Fatalf("context = %+v", ctx)
	}
}

func TestWorkspaceCreateWithoutUseLeavesActiveWorkspace(t *testing.T) {
	_, ctx, err := runWorkspaceCreate(t, false, http.StatusCreated,
		`{"success":true,"data":{"id":9,"name":"demo"}}`)
	if err != nil {
		t.Fatal(err)
	}
	if ctx != nil && ctx.Workspace != nil {
		t.Fatalf("workspace bound without --use: %+v", ctx.Workspace)
	}
}

func TestWorkspaceCreateReportsPolicyRefusal(t *testing.T) {
	_, _, err := runWorkspaceCreate(t, true, http.StatusForbidden,
		`{"success":false,"error":"you are not allowed to create workspaces"}`)
	if err == nil || !strings.Contains(err.Error(), "not allowed to create workspaces") {
		t.Fatalf("err = %v", err)
	}
}
