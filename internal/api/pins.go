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
	"context"
	"fmt"
	"time"
)

type Pin struct {
	Kind        string    `json:"kind"`
	ResourceID  uint      `json:"resource_id"`
	Name        string    `json:"name"`
	DisplayName string    `json:"display_name,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

func (c *Client) Pins(ctx context.Context, ws string) ([]Pin, error) {
	var out []Pin
	return out, c.get(ctx, fmt.Sprintf("/api/v1/workspaces/%s/pins", ws), &out)
}

func (c *Client) Pin(ctx context.Context, ws, kind string, id uint) error {
	return c.put(ctx, fmt.Sprintf("/api/v1/workspaces/%s/pins/%s/%d", ws, kind, id), nil, nil)
}

func (c *Client) Unpin(ctx context.Context, ws, kind string, id uint) error {
	return c.del(ctx, fmt.Sprintf("/api/v1/workspaces/%s/pins/%s/%d", ws, kind, id), nil)
}
