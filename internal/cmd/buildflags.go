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
	"strings"

	"github.com/miabi-io/cli/internal/api"
	"github.com/spf13/pflag"
)

type buildFlags struct {
	path       string
	dockerfile string
	target     string
	args       []string
}

func (b *buildFlags) register(f *pflag.FlagSet) {
	f.StringVar(&b.path, "path", "", "folder inside the repository to build from, for a monorepo (git source)")
	f.StringVar(&b.dockerfile, "dockerfile", "", "Dockerfile relative to --path (default: Dockerfile)")
	f.StringVar(&b.target, "target", "", "multi-stage Dockerfile stage to build")
	f.StringArrayVar(&b.args, "build-arg", nil, "Dockerfile build arg as KEY=VALUE; a ${{ secrets.NAME }} value is passed as a build secret (repeatable)")
}

func (b *buildFlags) set() bool {
	return b.path != "" || b.dockerfile != "" || b.target != "" || len(b.args) > 0
}

func (b *buildFlags) options() (api.BuildOptions, error) {
	o := api.BuildOptions{
		SourcePath:  strings.TrimSpace(b.path),
		Dockerfile:  strings.TrimSpace(b.dockerfile),
		BuildTarget: strings.TrimSpace(b.target),
	}
	for _, kv := range b.args {
		k, v, ok := strings.Cut(kv, "=")
		k = strings.TrimSpace(k)
		if !ok || k == "" {
			return api.BuildOptions{}, fmt.Errorf("--build-arg expects KEY=VALUE, got %q", kv)
		}
		if o.BuildArgs == nil {
			o.BuildArgs = map[string]string{}
		}
		o.BuildArgs[k] = v
	}
	return o, nil
}
