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
	if err := workspaceCmd.ValidateArgs([]string{"dev"}); err == nil {
		t.Fatal("`miabi ws dev` should be refused, not switch")
	}
}
