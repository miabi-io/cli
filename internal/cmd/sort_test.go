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

	"github.com/spf13/cobra"
)

func TestSortValue(t *testing.T) {
	c := &cobra.Command{Use: "ls"}
	addSortFlag(c, "name", "created_at")
	for in, ok := range map[string]bool{"": true, "name": true, "-created_at": true, "password": false, "--name": false} {
		_ = c.Flags().Set(sortFlag, in)
		got, err := sortValue(c)
		if ok && (err != nil || got != in) {
			t.Errorf("%q: got %q, %v", in, got, err)
		}
		if !ok && err == nil {
			t.Errorf("%q: want an error", in)
		}
	}
}
