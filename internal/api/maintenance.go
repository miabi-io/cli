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
	"fmt"
	"strings"
)

const maintenanceCode = "PLATFORM_MAINTENANCE"

// MaintenanceError is the 503 the platform answers while it is in maintenance.
type MaintenanceError struct {
	*APIError
}

// Level is read_only or full; the server sends it as the error detail.
func (e *MaintenanceError) Level() string { return e.Detail }

func (e *MaintenanceError) Error() string {
	what := "the platform is in maintenance"
	if e.Level() == "read_only" {
		what = "the platform is read-only for maintenance"
	}
	return fmt.Sprintf("%s: %s. Try again once it ends; platform admins keep access with an API key that has the admin scope.",
		what, strings.TrimRight(strings.TrimSpace(e.Message), "."))
}

func (e *MaintenanceError) Unwrap() error { return e.APIError }
