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
	"slices"
	"testing"

	"github.com/spf13/cobra"
)

func TestEntrypointFlag(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want []string
	}{
		{"unset keeps the image default", nil, nil},
		{"split on spaces", []string{"--entrypoint", "/tini --"}, []string{"/tini", "--"}},
		{"explicit empty clears it", []string{"--entrypoint", ""}, []string{""}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var v string
			c := &cobra.Command{}
			c.Flags().StringVar(&v, "entrypoint", "", "")
			if err := c.Flags().Parse(tc.args); err != nil {
				t.Fatal(err)
			}
			if got := entrypointFlag(c, v); !slices.Equal(got, tc.want) || (got == nil) != (tc.want == nil) {
				t.Errorf("entrypoint = %q, want %q", got, tc.want)
			}
		})
	}
}
