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
	"testing"

	"github.com/miabi-io/miabi/pkg/stack"
	"github.com/miabi-io/miabi/pkg/stack/docker"
)

func TestComponentLabel(t *testing.T) {
	for _, tc := range []struct {
		name, role, want string
	}{
		{"miabi", docker.RoleControlPlane, "miabi (control plane)"},
		{"miabi", "", "miabi (control plane)"},
		{"platform-miabi-1", docker.RoleControlPlane, "platform-miabi-1 (control plane)"},
		{"miabi-postgres", docker.RolePlatformDB, "miabi-postgres"},
	} {
		if got := componentLabel(stack.Component{Name: tc.name, Role: tc.role}); got != tc.want {
			t.Errorf("componentLabel(%q, %q) = %q, want %q", tc.name, tc.role, got, tc.want)
		}
	}
}
