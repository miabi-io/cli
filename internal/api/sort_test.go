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

import "testing"

func TestWithSort(t *testing.T) {
	cases := map[[2]string]string{
		{"/x", ""}:            "/x",
		{"/x", "-name"}:       "/x?sort=-name",
		{"/x?live=1", "name"}: "/x?live=1&sort=name",
	}
	for in, want := range cases {
		if got := withSort(in[0], in[1]); got != want {
			t.Errorf("withSort(%q, %q) = %q, want %q", in[0], in[1], got, want)
		}
	}
}
