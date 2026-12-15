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
	"bytes"
	"strings"
	"testing"

	"github.com/miabi-io/cli/internal/api"
)

func TestPrintTopology(t *testing.T) {
	var buf bytes.Buffer
	printTopology(&buf, &api.Topology{
		Nodes: []api.TopologyNode{
			{Key: "Application/guestbook", Kind: "Application", Name: "guestbook", Status: "out_of_sync", Health: "running",
				Fields: []api.FieldDiff{{Field: "resources.memory", From: "64Mi", To: "128Mi"}}},
			{Key: "Volume/guestbook-data", Kind: "Volume", Name: "guestbook-data", Status: "synced"},
			{Key: "Database/guestbook-db", Kind: "Database", Name: "guestbook-db", Status: "missing"},
		},
		Edges: []api.TopologyEdge{{From: "Application/guestbook", To: "Volume/guestbook-data", Type: "mount"}},
	})
	got := buf.String()
	for _, want := range []string{
		"Application guestbook  ~ out of sync",
		"resources.memory: 64Mi → 128Mi",
		"→ Volume guestbook-data (mount)",
		"1 synced, 1 out of sync, 1 missing",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output lacks %q:\n%s", want, got)
		}
	}
}

func TestPrintTopologyEmpty(t *testing.T) {
	var buf bytes.Buffer
	printTopology(&buf, &api.Topology{Error: "git sync failed: boom"})
	if !strings.Contains(buf.String(), "git sync failed: boom") || !strings.Contains(buf.String(), "No resources.") {
		t.Errorf("unexpected output:\n%s", buf.String())
	}
}
