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
	"os"
	"strings"
	"testing"

	"github.com/miabi-io/cli/internal/api"
)

func TestPrintChangesShowsFieldDiffs(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = w
	printChanges([]api.Change{
		{Action: "update", Kind: "Volume", Name: "data", Reason: "live state differs from desired", Fields: []api.FieldDiff{{Field: "size", From: "1Gi", To: "2Gi"}}},
		{Action: "update", Kind: "Application", Name: "web", Fields: []api.FieldDiff{{Field: "env.DEBUG", To: "1"}, {Field: "image", From: strings.Repeat("x", 80), To: "nginx"}}},
		{Action: "noop", Kind: "Config", Name: "banner"},
	})
	w.Close()
	os.Stdout = stdout
	out, _ := io.ReadAll(r)
	text := string(out)
	for field, want := range map[string]string{"size": "1Gi → 2Gi", "env.DEBUG": "∅ → 1", "image": strings.Repeat("x", 59) + "… → nginx"} {
		if !strings.Contains(text, "  "+field+" ") || !strings.Contains(text, want) {
			t.Errorf("missing %s %q in:\n%s", field, want, text)
		}
	}
	if strings.Contains(text, "banner") {
		t.Errorf("noop shown:\n%s", text)
	}
}
