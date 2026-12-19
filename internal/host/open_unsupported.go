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

//go:build !linux && !darwin

package host

import "context"

// Open stays defined here so the commands remain in --help and the error explains the constraint.
func Open(string, func(string, ...any)) (*Session, error) { return nil, ErrUnsupported }

func InspectSelfImage(context.Context, string) string { return "" }

func ExecControlPlane(context.Context, ...string) (string, int, error) { return "", 0, ErrUnsupported }
