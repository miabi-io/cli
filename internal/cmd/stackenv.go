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
	"sort"

	"github.com/miabi-io/cli/internal/host"
	"github.com/miabi-io/miabi/pkg/stack"
	"github.com/miabi-io/miabi/pkg/stack/stackcmd"
	"github.com/spf13/cobra"
)

// stackEnvOpts edits the installed stack's manifest, unlike the API-backed app-level env command.
type stackEnvOpts struct {
	gateway bool
	apply   bool
	noApply bool
	yes     bool
	file    string
}

func (o *stackEnvOpts) options() stackcmd.EnvOptions {
	return stackcmd.EnvOptions{Gateway: o.gateway, Apply: o.apply, Yes: o.yes}
}

// Constructed rather than declared so it can register under both stack and setup (one parent per command).
func newStackEnvCmd() *cobra.Command {
	o := &stackEnvOpts{}
	c := &cobra.Command{
		Use:   "env",
		Short: "Read and change the installed stack's environment variables",
		Long: "Edits the manifest at " + stack.DefaultConfigPath + " without touching the running\n" +
			"stack, so several edits cost one recreate: `miabi system apply` converges them, and only\n" +
			"the components whose environment changed are recreated. --apply does both in one step.\n\n" +
			"Settings the manifest models with their own field — the registry, the networks, the\n" +
			"backup destination — are refused here and the error names where they live.",
		Example: "  sudo miabi system env ls\n" +
			"  sudo miabi system env set MIABI_SMTP_HOST=smtp.example.com MIABI_SMTP_PORT=587\n" +
			"  sudo miabi system env set GOMA_LOG_LEVEL=debug --gateway\n" +
			"  sudo miabi system env unset MIABI_SMTP_HOST\n" +
			"  sudo miabi system apply",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	f := c.PersistentFlags()
	f.BoolVar(&o.gateway, "gateway", false, "operate on the gateway's environment instead of the control plane's")
	f.StringVarP(&o.file, "file", "f", "", "manifest path (default "+stack.DefaultConfigPath+")")

	c.AddCommand(
		newStackEnvLsCmd(o),
		newStackEnvGetCmd(o),
		newStackEnvSetCmd(o),
		newStackEnvUnsetCmd(o),
	)
	return c
}

// readPath explains who can read the 0600 manifest rather than failing with a bare permission error.
func readPath(o *stackEnvOpts) (string, error) {
	path := host.ManifestPath(o.file)
	if err := host.RequireReadable(path); err != nil {
		return "", err
	}
	return path, nil
}

func newStackEnvLsCmd(o *stackEnvOpts) *cobra.Command {
	var showSecrets bool
	c := &cobra.Command{
		Use:           "ls",
		Aliases:       []string{"list"},
		Short:         "List the environment the manifest carries",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(*cobra.Command, []string) error {
			path, err := readPath(o)
			if err != nil {
				return err
			}
			env, block, err := stackcmd.EnvList(path, o.options())
			if err != nil {
				return err
			}
			if len(env) == 0 {
				fmt.Printf("%s is empty.\n", block)
				return nil
			}
			keys := make([]string, 0, len(env))
			for k := range env {
				keys = append(keys, k)
			}
			sort.Strings(keys)

			fmt.Printf("%s:\n\n", block)
			for _, k := range keys {
				v := env[k]
				if !showSecrets {
					v = stackcmd.MaskEnv(k, v)
				}
				fmt.Printf("  %s=%s\n", k, v)
			}
			return nil
		},
	}
	c.Flags().BoolVar(&showSecrets, "show-secrets", false, "print credential values instead of masking them")
	return c
}

func newStackEnvGetCmd(o *stackEnvOpts) *cobra.Command {
	return &cobra.Command{
		Use:           "get KEY",
		Short:         "Print one variable's value",
		Args:          cobra.ExactArgs(1),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(_ *cobra.Command, args []string) error {
			path, err := readPath(o)
			if err != nil {
				return err
			}
			value, found, err := stackcmd.EnvGet(path, args[0], o.options())
			if err != nil {
				return err
			}
			// Distinguish "set to empty" from "not set"; a blank line for both would hide which one it is.
			if !found {
				return fmt.Errorf("%s is not set in the manifest", args[0])
			}
			fmt.Println(value)
			return nil
		},
	}
}

func newStackEnvSetCmd(o *stackEnvOpts) *cobra.Command {
	c := &cobra.Command{
		Use:   "set KEY=VALUE [KEY=VALUE…]",
		Short: "Set variables in the manifest",
		Long: "Writes the values into the manifest and shows what changes. The running stack keeps the\n" +
			"old values until `miabi system apply`; --apply converges right away.",
		Args:          cobra.MinimumNArgs(1),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(_ *cobra.Command, args []string) error {
			return withStackEnvSession(o, func(sess *host.Session) error {
				ctx, cancel := stackCtx()
				defer cancel()
				return stackcmd.EnvSet(ctx, sess.Svc, sess.Manifest, args, o.options(), cliUI{})
			})
		},
	}
	stackEnvWriteFlags(c, o)
	return c
}

func newStackEnvUnsetCmd(o *stackEnvOpts) *cobra.Command {
	c := &cobra.Command{
		Use:   "unset KEY [KEY…]",
		Short: "Remove variables from the manifest",
		Long: "Removes the values from the manifest; `miabi system apply` (or --apply) makes it live.\n" +
			"A variable Miabi seeds (TZ, MIABI_LOG_LEVEL) comes back at its default rather than\n" +
			"disappearing, and the output says so.",
		Args:          cobra.MinimumNArgs(1),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(_ *cobra.Command, args []string) error {
			return withStackEnvSession(o, func(sess *host.Session) error {
				ctx, cancel := stackCtx()
				defer cancel()
				return stackcmd.EnvUnset(ctx, sess.Svc, sess.Manifest, args, o.options(), cliUI{})
			})
		},
	}
	stackEnvWriteFlags(c, o)
	return c
}

func stackEnvWriteFlags(c *cobra.Command, o *stackEnvOpts) {
	c.Flags().BoolVar(&o.apply, "apply", false, "converge the stack right after saving")
	// The flag stays so existing scripts keep working.
	c.Flags().BoolVar(&o.noApply, "no-apply", false, "")
	_ = c.Flags().MarkDeprecated("no-apply", "saving without applying is now the default")
	c.Flags().BoolVarP(&o.yes, "yes", "y", false, "skip the confirmation prompt")
}

func withStackEnvSession(o *stackEnvOpts, run func(*host.Session) error) error {
	sess, err := openHost(o.file)
	if err != nil {
		return err
	}
	defer func() { _ = sess.Close() }()
	return run(sess)
}
