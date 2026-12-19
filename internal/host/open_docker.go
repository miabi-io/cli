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

//go:build linux || darwin

package host

import (
	"context"
	"fmt"
	"time"

	"github.com/miabi-io/cli/internal/dockerclient"
	"github.com/miabi-io/miabi/pkg/stack"
)

// Open pings first so a bad socket is reported once, not from inside the first converge step.
func Open(manifestPath string, log func(string, ...any)) (*Session, error) {
	dc, err := dockerclient.New()
	if err != nil {
		return nil, fmt.Errorf("cannot reach Docker (it must be installed, and this user must be able to use it — the `docker` group, or root): %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := dc.Ping(ctx); err != nil {
		_ = dc.Close()
		return nil, fmt.Errorf("the Docker daemon is not responding: %w", err)
	}
	return &Session{
		Svc:      stack.New(dc, log, manifestPath),
		Manifest: manifestPath,
		closer:   dc.Close,
	}, nil
}

// InspectSelfImage lets an installer running as a container pin the exact image ref it was started from.
func InspectSelfImage(ctx context.Context, id string) string {
	dc, err := dockerclient.New()
	if err != nil {
		return ""
	}
	defer func() { _ = dc.Close() }()
	cfg, err := dc.InspectContainerConfig(ctx, id)
	if err != nil {
		return ""
	}
	return cfg.Image
}

// ExecControlPlane runs a miabi subcommand inside the control-plane container.
func ExecControlPlane(ctx context.Context, args ...string) (string, int, error) {
	dc, err := dockerclient.New()
	if err != nil {
		return "", 0, fmt.Errorf("cannot reach Docker: %w", err)
	}
	defer func() { _ = dc.Close() }()
	return dc.Exec(ctx, stack.ContainerControlPlane, append([]string{"/usr/local/bin/miabi"}, args...))
}
