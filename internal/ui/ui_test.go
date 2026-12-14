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

package ui

import (
	"bytes"
	"testing"
)

func render(t *Table) string {
	var b bytes.Buffer
	t.Render(&b)
	return b.String()
}

func TestUnmarkedGutterIsDropped(t *testing.T) {
	tb := NewTable("", "NAME", "AGE")
	tb.Row(" ", "web", "1h")
	tb.Row(" ", "posta", "2d")
	want := Dim("NAME   AGE") + "\nweb    1h\nposta  2d\n"
	if got := render(tb); got != want {
		t.Fatalf("got\n%q\nwant\n%q", got, want)
	}
}

func TestMarkedGutterIsOneSpace(t *testing.T) {
	tb := NewTable("", "NAME", "AGE")
	tb.Row(" ", "web", "1h")
	tb.Row(Cyan("→"), "posta", "2d")
	want := Dim("  NAME   AGE") + "\n  web    1h\n" + Cyan("→") + " posta  2d\n"
	if got := render(tb); got != want {
		t.Fatalf("got\n%q\nwant\n%q", got, want)
	}
}

func TestNamedFirstColumnIsUnchanged(t *testing.T) {
	tb := NewTable("ID", "NAME")
	tb.Row("", "web")
	want := Dim("ID  NAME") + "\n    web\n"
	if got := render(tb); got != want {
		t.Fatalf("got\n%q\nwant\n%q", got, want)
	}
}
