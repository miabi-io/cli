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

	"github.com/miabi-io/cli/internal/config"
)

func TestWorkspaceSwitchForms(t *testing.T) {
	for _, args := range [][]string{{"ws", "switch", "dev"}, {"ws", "use", "dev"}, {"workspace", "use", "42"}} {
		got, rest, err := rootCmd.Find(args)
		if err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		if got.Name() != "switch" || len(rest) != 1 || rest[0] != args[2] {
			t.Fatalf("%v: got %s %v", args, got.Name(), rest)
		}
	}
}

func TestBareWorkspaceListsAndRefusesNames(t *testing.T) {
	got, rest, err := rootCmd.Find([]string{"ws"})
	if err != nil || got != workspaceCmd || len(rest) != 0 {
		t.Fatalf("bare ws: %v %v %v", got.Name(), rest, err)
	}
	err = workspaceCmd.ValidateArgs([]string{"dev"})
	if err == nil {
		t.Fatal("`miabi ws dev` should be refused, not switch")
	}
	if !strings.Contains(err.Error(), "miabi ws use dev") {
		t.Fatalf("refusal should point at the switch command: %v", err)
	}
}

func runWorkspaceSwitch(t *testing.T, ref string) (*config.Context, error) {
	t.Helper()
	err := workspaceSwitchCmd.RunE(workspaceSwitchCmd, []string{ref})
	f, lerr := config.Load()
	if lerr != nil {
		t.Fatal(lerr)
	}
	return f.CurrentContext(), err
}

func TestWorkspaceUseDashGoesBack(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"success":true,"data":[{"id":1,"name":"prod"},{"id":2,"name":"dev"}]}`)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("MIABI_CONFIG", filepath.Join(t.TempDir(), "config.yaml"))
	f, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	cur := f.EnsureCurrent()
	cur.Server.URL, cur.Token = srv.URL, "mb_test"
	if err := config.Save(f); err != nil {
		t.Fatal(err)
	}

	if _, err := runWorkspaceSwitch(t, "-"); err == nil || !strings.Contains(err.Error(), "no previous workspace") {
		t.Fatalf("use - with no history: %v", err)
	}
	if _, err := runWorkspaceSwitch(t, "prod"); err != nil {
		t.Fatal(err)
	}
	cur, err = runWorkspaceSwitch(t, "dev")
	if err != nil {
		t.Fatal(err)
	}
	if cur.Workspace.Name != "dev" || cur.PreviousWorkspace == nil || cur.PreviousWorkspace.Name != "prod" {
		t.Fatalf("after use dev: %+v / %+v", cur.Workspace, cur.PreviousWorkspace)
	}
	if cur, err = runWorkspaceSwitch(t, "-"); err != nil {
		t.Fatal(err)
	}
	if cur.Workspace.Name != "prod" || cur.PreviousWorkspace.Name != "dev" {
		t.Fatalf("after use -: %+v / %+v", cur.Workspace, cur.PreviousWorkspace)
	}
	if cur, _ = runWorkspaceSwitch(t, "prod"); cur.PreviousWorkspace.Name != "dev" {
		t.Fatalf("switching to the active workspace should keep the previous one: %+v", cur.PreviousWorkspace)
	}
}
