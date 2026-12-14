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
	"fmt"
	"testing"

	"github.com/miabi-io/cli/internal/api"
	"github.com/miabi-io/cli/internal/ui"
)

func TestAppLiveCells(t *testing.T) {
	ui.SetColor(false)
	cases := []struct {
		app  api.App
		want string
	}{
		{api.App{Status: "running"}, "[— running —]"},
		{api.App{Status: "running", Live: &api.AppLive{Status: "restarting", Ready: 0, Desired: 1, RestartCount: 7}}, "[0/1 restarting 7]"},
		{api.App{Live: &api.AppLive{Status: "running", Ready: 2, Desired: 2}}, "[2/2 running 0]"},
	}
	for _, c := range cases {
		if got := fmt.Sprint(appLiveCells(c.app)); got != c.want {
			t.Errorf("got %s, want %s", got, c.want)
		}
	}
}
