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

import (
	"net/http"
	"strings"
	"testing"
)

func TestRegistryScopeRemedy(t *testing.T) {
	for scope, want := range map[string]string{
		"registry_read":   `"Pull"`,
		"registry_write":  `"Pull and push"`,
		"registry_delete": `"Pull, push and delete"`,
	} {
		err := apiError(&APIError{Message: "API key missing required scope: " + scope}, http.StatusForbidden)
		msg := err.Error()
		if !strings.Contains(msg, want) || strings.Contains(msg, "admin") {
			t.Errorf("%s: %s", scope, msg)
		}
	}
}
