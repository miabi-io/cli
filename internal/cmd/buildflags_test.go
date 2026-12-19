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

import "testing"

func TestBuildFlagsOptions(t *testing.T) {
	b := buildFlags{path: " services/api ", target: "runtime", args: []string{"VERSION=1.2", "TOKEN=${{ secrets.npm }}", "EMPTY="}}
	o, err := b.options()
	if err != nil {
		t.Fatal(err)
	}
	if o.SourcePath != "services/api" || o.BuildTarget != "runtime" || o.Dockerfile != "" {
		t.Fatalf("unexpected options %+v", o)
	}
	if o.BuildArgs["VERSION"] != "1.2" || o.BuildArgs["TOKEN"] != "${{ secrets.npm }}" || o.BuildArgs["EMPTY"] != "" {
		t.Fatalf("unexpected args %v", o.BuildArgs)
	}
	if _, err := (&buildFlags{args: []string{"NOEQUALS"}}).options(); err == nil {
		t.Fatal("expected an error for an arg without =")
	}
	if (&buildFlags{}).set() {
		t.Fatal("empty flags reported as set")
	}
}
