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
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/miabi-io/cli/internal/api"
	"github.com/miabi-io/cli/internal/config"
)

func loginServer(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/me":
			_, _ = io.WriteString(w, `{"success":true,"data":{"id":1,"name":"Ada","email":"ada@example.com","auth":{"method":"api_key"}}}`)
		case "/api/v1/workspaces":
			_, _ = io.WriteString(w, `{"success":true,"data":[{"id":3,"name":"acme","display_name":"Acme"},{"id":4,"name":"beta"}]}`)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func runLoginWith(t *testing.T, workspace string) (*config.Context, error) {
	srv := loginServer(t)
	t.Setenv("MIABI_CONFIG", filepath.Join(t.TempDir(), "config.yaml"))
	t.Setenv("MIABI_SERVER", srv.URL)
	t.Setenv("MIABI_TOKEN", "mb_test")
	flagWorkspace = workspace
	t.Cleanup(func() { flagWorkspace = "" })

	err := runTokenLogin()
	f, lerr := config.Load()
	if lerr != nil {
		t.Fatal(lerr)
	}
	return f.CurrentContext(), err
}

func TestLoginBindsWorkspace(t *testing.T) {
	ctx, err := runLoginWith(t, "acme")
	if err != nil {
		t.Fatal(err)
	}
	if ctx == nil || ctx.Token != "mb_test" || ctx.Workspace == nil || ctx.Workspace.ID != 3 || ctx.Workspace.Name != "acme" {
		t.Fatalf("context = %+v", ctx)
	}
}

func TestLoginWithoutWorkspaceLeavesItUnset(t *testing.T) {
	ctx, err := runLoginWith(t, "")
	if err != nil {
		t.Fatal(err)
	}
	if ctx == nil || ctx.Workspace != nil {
		t.Fatalf("context = %+v", ctx)
	}
}

// A mistyped workspace must not throw away a sign-in that may have cost a browser round-trip.
func TestLoginUnknownWorkspaceKeepsTheSignIn(t *testing.T) {
	ctx, err := runLoginWith(t, "nope")
	if err == nil || !strings.Contains(err.Error(), `"nope" not found`) {
		t.Fatalf("err = %v", err)
	}
	if ctx == nil || ctx.Token != "mb_test" || ctx.Workspace != nil {
		t.Fatalf("context = %+v", ctx)
	}
}

func TestBindWorkspaceClearsAppOnlyOnChange(t *testing.T) {
	cur := &config.Context{Workspace: &config.WorkspaceRef{ID: 3, Name: "acme"}, App: &config.AppRef{Name: "web"}}
	bindWorkspace(cur, api.Workspace{ID: 3, Name: "acme"})
	if cur.App == nil {
		t.Fatal("re-binding the same workspace dropped the app")
	}
	bindWorkspace(cur, api.Workspace{ID: 4, Name: "beta"})
	if cur.App != nil || cur.Workspace.Name != "beta" {
		t.Fatalf("switch kept the old app: %+v", cur)
	}
}
