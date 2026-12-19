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

	"github.com/spf13/cobra"
)

const sortFlag = "sort"

func addSortFlag(c *cobra.Command, fields ...string) {
	c.Flags().String(sortFlag, "", fmt.Sprintf("sort by %s; prefix with - for descending (e.g. -%s)", strings.Join(fields, ", "), fields[len(fields)-1]))
	_ = c.RegisterFlagCompletionFunc(sortFlag, func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
		out := make([]string, 0, len(fields)*2)
		for _, f := range fields {
			out = append(out, f, "-"+f)
		}
		return out, cobra.ShellCompDirectiveNoFileComp
	})
	c.Annotations = map[string]string{sortFlag: strings.Join(fields, ",")}
}

// sortValue fails before any request so a typo lists the valid fields instead of a server 400.
func sortValue(c *cobra.Command) (string, error) {
	v, _ := c.Flags().GetString(sortFlag)
	if v == "" {
		return "", nil
	}
	fields := strings.Split(c.Annotations[sortFlag], ",")
	name := strings.TrimPrefix(v, "-")
	for _, f := range fields {
		if f == name {
			return v, nil
		}
	}
	return "", fmt.Errorf("cannot sort by %q: use one of %s (prefix with - for descending)", name, strings.Join(fields, ", "))
}
