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
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/miabi-io/cli/internal/api"
	"github.com/miabi-io/cli/internal/ui"
	"github.com/spf13/cobra"
)

var (
	certName     string
	certWildcard bool
	certNoRenew  bool
	certCertFile string
	certKeyFile  string
	certDomain   string
	certRmYes    bool
)

func init() {
	certIssueCmd.Flags().StringVar(&certName, "name", "", "certificate name (default: the domain, as a slug)")
	certIssueCmd.Flags().BoolVar(&certWildcard, "wildcard", false, "also issue for *.<domain>")
	certIssueCmd.Flags().BoolVar(&certNoRenew, "no-auto-renew", false, "do not renew before expiry")
	_ = certIssueCmd.RegisterFlagCompletionFunc("name", cobra.NoFileCompletions)
	certIssueCmd.ValidArgsFunction = completeDomains

	for _, c := range []*cobra.Command{certImportCmd, certReplaceCmd} {
		c.Flags().StringVar(&certCertFile, "cert", "", "PEM certificate chain, leaf first (\"-\" reads stdin)")
		c.Flags().StringVar(&certKeyFile, "key", "", "PEM private key (\"-\" reads stdin)")
		_ = c.MarkFlagRequired("cert")
		_ = c.MarkFlagRequired("key")
	}

	certAttachCmd.Flags().StringVar(&certDomain, "domain", "", "the domain whose routes serve the certificate (required)")
	certDetachCmd.Flags().StringVar(&certDomain, "domain", "", "the domain to detach from (required)")
	for _, c := range []*cobra.Command{certAttachCmd, certDetachCmd} {
		_ = c.MarkFlagRequired("domain")
		_ = c.RegisterFlagCompletionFunc("domain", completeDomains)
	}

	certRmCmd.Flags().BoolVarP(&certRmYes, "yes", "y", false, "skip the confirmation prompt")

	for _, c := range []*cobra.Command{certGetCmd, certReplaceCmd, certReissueCmd, certRmCmd, certAttachCmd} {
		c.ValidArgsFunction = completeCertificates
	}
	certCmd.AddCommand(certLsCmd, certGetCmd, certIssueCmd, certImportCmd, certReplaceCmd, certReissueCmd, certAttachCmd, certDetachCmd, certRmCmd)
	rootCmd.AddCommand(certCmd)
}

var certCmd = &cobra.Command{
	Use:     "certificates",
	Aliases: []string{"certificate", "certs", "cert"},
	Short:   "Manage the workspace's TLS certificates",
	Long: "Issue certificates over DNS-01 through a domain's DNS provider, import your own, and\n" +
		"attach one to a domain so every route under it serves it. Private keys are write-only:\n" +
		"they are sent to Miabi and never shown again. To keep certificates in Git, declare\n" +
		"`kind: Certificate` and use `miabi apply`.",
	Example: "  miabi certificates ls\n" +
		"  miabi certificates issue example.com --wildcard\n" +
		"  miabi certificates import partner --cert partner.crt --key partner.key\n" +
		"  miabi certificates attach example-com --domain example.com\n" +
		"  miabi certificates get example-com",
}

var certLsCmd = &cobra.Command{
	Use:     "ls",
	Aliases: []string{"list"},
	Short:   "List certificates with their status and expiry",
	RunE: func(_ *cobra.Command, _ []string) error {
		ctx, c, ws, err := listContext()
		if err != nil {
			return err
		}
		certs, err := c.Certificates(ctx, ws)
		if err != nil {
			return err
		}
		if structured() {
			return emit(certs)
		}
		if len(certs) == 0 {
			ui.Info("No certificates in this workspace. Issue one: miabi certificates issue <domain>")
			return nil
		}
		t := ui.NewTable("NAME", "SOURCE", "STATUS", "NAMES", "EXPIRES")
		for _, cert := range certs {
			t.Row(cert.Name, cert.Source, cert.Status, strings.Join(certNames(cert), ", "), certExpiry(cert.NotAfter))
		}
		t.Print()
		return nil
	},
}

// An ACME certificate still issuing has no DNS names yet: show what it asked for.
func certNames(cert api.Certificate) []string {
	if len(cert.DNSNames) > 0 {
		return cert.DNSNames
	}
	return cert.RequestedNames
}

func certExpiry(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	days := int(time.Until(t).Hours() / 24)
	switch {
	case time.Now().After(t):
		return "expired " + t.Format("2006-01-02")
	case days < 1:
		return t.Format("2006-01-02") + " (today)"
	}
	return fmt.Sprintf("%s (%dd)", t.Format("2006-01-02"), days)
}

func retryIn(t time.Time) string {
	d := time.Until(t).Round(time.Minute)
	switch {
	case d <= 0:
		return "any moment"
	case d < time.Hour:
		return fmt.Sprintf("in %dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("in %dh", int(d.Hours()))
	}
	return "on " + t.Local().Format("2006-01-02 15:04")
}

var certGetCmd = &cobra.Command{
	Use:     "get <certificate>",
	Aliases: []string{"show"},
	Short:   "Show a certificate and what serves it",
	Args:    cobra.ExactArgs(1),
	RunE: func(_ *cobra.Command, args []string) error {
		ctx, c, ws, err := listContext()
		if err != nil {
			return err
		}
		cert, err := c.ResolveCertificate(ctx, ws, args[0])
		if err != nil {
			return err
		}
		routes, err := c.CertificateRoutes(ctx, ws, cert.ID)
		if err != nil {
			return err
		}
		domains, err := c.CertificateDomains(ctx, ws, cert.ID)
		if err != nil {
			return err
		}
		if structured() {
			return emit(struct {
				*api.Certificate
				Routes  []api.CertificateRef `json:"routes"`
				Domains []api.CertificateRef `json:"domains"`
			}{cert, routes, domains})
		}
		ui.Detail("Name:     %s", ui.Bold(cert.Name))
		ui.Detail("Source:   %s", cert.Source)
		ui.Detail("Status:   %s", cert.Status)
		ui.Detail("Names:    %s", strings.Join(certNames(*cert), ", "))
		if cert.Issuer != "" {
			ui.Detail("Issuer:   %s", cert.Issuer)
		}
		ui.Detail("Expires:  %s", certExpiry(cert.NotAfter))
		if cert.Source == "acme" {
			renew := "yes"
			if !cert.AutoRenew {
				renew = "no"
			}
			ui.Detail("Renews:   %s", renew)
		}
		if cert.LastError != "" {
			ui.Warn("Last error: %s", cert.LastError)
		}
		if cert.NextRetryAt != nil {
			ui.Detail("%s", ui.Dim("Retries by itself "+retryIn(*cert.NextRetryAt)+"; retry now: miabi certificates reissue "+cert.Name))
		}
		if v := cert.Metadata["miabi.io/managed-by"]; v != "" {
			ui.Detail("%s", ui.Dim("Managed by "+v+": change it in its manifest, or the next apply undoes the change."))
		}
		if len(domains) == 0 && len(routes) == 0 {
			ui.Detail("Used by:  %s", ui.Dim("nothing"))
			return nil
		}
		for _, d := range domains {
			ui.Detail("Used by:  domain %s %s", d.Name, ui.Dim("(served to its routes)"))
		}
		for _, r := range routes {
			ui.Detail("Used by:  route %s", r.Name)
		}
		return nil
	},
}

var certIssueCmd = &cobra.Command{
	Use:   "issue <domain> [--wildcard] [--name N]",
	Short: "Issue a certificate for a domain over DNS-01",
	Long: "Requests a certificate for a verified domain through its DNS provider. Issuance runs in\n" +
		"the background: follow it with `miabi certificates get`. Issuing again under the same\n" +
		"name replaces the request, and the current certificate keeps serving until the new one\n" +
		"arrives.",
	Example: "  miabi certificates issue example.com --wildcard\n" +
		"  miabi certificates issue shop.example.com --name shop",
	Args: cobra.ExactArgs(1),
	RunE: func(_ *cobra.Command, args []string) error {
		ctx, c, ws, err := listContext()
		if err != nil {
			return err
		}
		d, err := c.ResolveDomain(ctx, ws, strings.ToLower(args[0]))
		if err != nil {
			return err
		}
		cert, err := c.IssueCertificate(ctx, ws, api.IssueCertificateRequest{
			DomainID: d.ID, Name: certName, IncludeWildcard: certWildcard, AutoRenew: !certNoRenew,
		})
		if err != nil {
			return err
		}
		if structured() {
			return emit(cert)
		}
		ui.Success("Issuing %s for %s", ui.Bold(cert.Name), strings.Join(cert.RequestedNames, ", "))
		ui.Detail("%s", ui.Dim("Follow it: miabi certificates get "+cert.Name))
		return nil
	},
}

var certImportCmd = &cobra.Command{
	Use:   "import <name> --cert F --key F",
	Short: "Import a certificate you bring",
	Long: "Stores a certificate and its private key. The key must match the certificate, and a\n" +
		"verified domain in the workspace must cover its names. Read the key from a file or\n" +
		"stdin (--key -) so it stays out of your shell history.",
	Example: "  miabi certificates import partner --cert partner.crt --key partner.key\n" +
		"  vault read -field=key tls/partner | miabi certificates import partner --cert partner.crt --key -",
	Args: cobra.ExactArgs(1),
	RunE: func(_ *cobra.Command, args []string) error {
		certPEM, keyPEM, err := readCertAndKey()
		if err != nil {
			return err
		}
		ctx, c, ws, err := listContext()
		if err != nil {
			return err
		}
		cert, err := c.ImportCertificate(ctx, ws, api.ImportCertificateRequest{Name: args[0], CertPEM: certPEM, KeyPEM: keyPEM})
		if err != nil {
			return err
		}
		if structured() {
			return emit(cert)
		}
		ui.Success("Imported %s for %s, expires %s", ui.Bold(cert.Name), strings.Join(cert.DNSNames, ", "), certExpiry(cert.NotAfter))
		return nil
	},
}

var certReplaceCmd = &cobra.Command{
	Use:   "replace <certificate> --cert F --key F",
	Short: "Replace an imported certificate and its key",
	Long: "Swaps an imported certificate for a renewed one. Every route and domain serving it picks\n" +
		"up the new one; nothing has to be re-attached.",
	Example: "  miabi certificates replace partner --cert partner-2027.crt --key partner-2027.key",
	Args:    cobra.ExactArgs(1),
	RunE: func(_ *cobra.Command, args []string) error {
		certPEM, keyPEM, err := readCertAndKey()
		if err != nil {
			return err
		}
		ctx, c, ws, err := listContext()
		if err != nil {
			return err
		}
		cur, err := c.ResolveCertificate(ctx, ws, args[0])
		if err != nil {
			return err
		}
		cert, err := c.ReplaceCertificate(ctx, ws, cur.ID, api.ReplaceCertificateRequest{CertPEM: certPEM, KeyPEM: keyPEM})
		if err != nil {
			return err
		}
		if structured() {
			return emit(cert)
		}
		ui.Success("Replaced %s, expires %s", ui.Bold(cert.Name), certExpiry(cert.NotAfter))
		return nil
	},
}

var certReissueCmd = &cobra.Command{
	Use:     "reissue <certificate>",
	Aliases: []string{"renew", "retry"},
	Short:   "Retry a failed issued certificate, or renew an active one now",
	Long: "Requests an issued certificate again now, with the same names. The current certificate\n" +
		"keeps serving until the new one arrives. Certificate authorities limit how often the same\n" +
		"names can be issued, so renew only when needed.",
	Args: cobra.ExactArgs(1),
	RunE: func(_ *cobra.Command, args []string) error {
		ctx, c, ws, err := listContext()
		if err != nil {
			return err
		}
		cur, err := c.ResolveCertificate(ctx, ws, args[0])
		if err != nil {
			return err
		}
		cert, err := c.ReissueCertificate(ctx, ws, cur.ID)
		if err != nil {
			return err
		}
		if structured() {
			return emit(cert)
		}
		ui.Success("Reissuing %s", ui.Bold(cert.Name))
		ui.Detail("%s", ui.Dim("Follow it: miabi certificates get "+cert.Name))
		return nil
	},
}

var certAttachCmd = &cobra.Command{
	Use:   "attach <certificate> --domain D",
	Short: "Serve a certificate on every route under a domain",
	Long: "Attaches the certificate to the domain: every route under it serves the certificate\n" +
		"unless the route sets TLS of its own. A route with a host it does not cover keeps a\n" +
		"gateway ACME certificate. The certificate must be for the domain or a name under it.",
	Example: "  miabi certificates attach example-com --domain example.com",
	Args:    cobra.ExactArgs(1),
	RunE: func(_ *cobra.Command, args []string) error {
		ctx, c, ws, err := listContext()
		if err != nil {
			return err
		}
		cert, err := c.ResolveCertificate(ctx, ws, args[0])
		if err != nil {
			return err
		}
		d, err := c.ResolveDomain(ctx, ws, strings.ToLower(certDomain))
		if err != nil {
			return err
		}
		out, err := c.SetDomainCertificate(ctx, ws, d.ID, &cert.ID)
		if err != nil {
			return err
		}
		if structured() {
			return emit(out)
		}
		ui.Success("Routes under %s now serve %s", ui.Bold(out.Name), ui.Bold(cert.Name))
		if cert.Status != "active" || len(cert.DNSNames) == 0 {
			ui.Detail("%s", ui.Dim("Not issued yet: its routes keep gateway ACME certificates until it is."))
		}
		return nil
	},
}

var certDetachCmd = &cobra.Command{
	Use:     "detach --domain D",
	Short:   "Stop serving a domain's certificate on its routes",
	Example: "  miabi certificates detach --domain example.com",
	Args:    cobra.NoArgs,
	RunE: func(_ *cobra.Command, _ []string) error {
		ctx, c, ws, err := listContext()
		if err != nil {
			return err
		}
		d, err := c.ResolveDomain(ctx, ws, strings.ToLower(certDomain))
		if err != nil {
			return err
		}
		if d.CertificateID == nil {
			ui.Info("%s has no certificate attached.", d.Name)
			return nil
		}
		out, err := c.SetDomainCertificate(ctx, ws, d.ID, nil)
		if err != nil {
			return err
		}
		if structured() {
			return emit(out)
		}
		ui.Success("Detached %s from %s; its routes get gateway ACME certificates", ui.Bold(d.CertificateName), ui.Bold(out.Name))
		return nil
	},
}

var certRmCmd = &cobra.Command{
	Use:   "rm <certificate>",
	Short: "Delete a certificate",
	Long:  "Refused while a route or a domain still serves it: detach it there first.",
	Args:  cobra.ExactArgs(1),
	RunE: func(_ *cobra.Command, args []string) error {
		ctx, c, ws, err := listContext()
		if err != nil {
			return err
		}
		cert, err := c.ResolveCertificate(ctx, ws, args[0])
		if err != nil {
			return err
		}
		if !certRmYes && !structured() && !ui.Confirm(fmt.Sprintf("Delete certificate %s?", ui.Bold(cert.Name))) {
			ui.Info("Aborted")
			return nil
		}
		if err := c.DeleteCertificate(ctx, ws, cert.ID); err != nil {
			return err
		}
		if structured() {
			return emit(map[string]any{"deleted": cert.Name})
		}
		ui.Success("Deleted %s", ui.Bold(cert.Name))
		return nil
	},
}

func readCertAndKey() (certPEM, keyPEM string, err error) {
	if certCertFile == "-" && certKeyFile == "-" {
		return "", "", errors.New("--cert and --key can't both read stdin")
	}
	if certPEM, err = readPEMFile(certCertFile); err != nil {
		return "", "", fmt.Errorf("--cert: %w", err)
	}
	if keyPEM, err = readPEMFile(certKeyFile); err != nil {
		return "", "", fmt.Errorf("--key: %w", err)
	}
	return certPEM, keyPEM, nil
}

func readPEMFile(path string) (string, error) {
	var data []byte
	var err error
	if path == "-" {
		data, err = io.ReadAll(io.LimitReader(os.Stdin, 1<<20))
	} else {
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return "", err
	}
	if !strings.Contains(string(data), "-----BEGIN ") {
		return "", errors.New("no PEM block found")
	}
	return string(data), nil
}

func completeCertificates(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	ctx, c, ws, err := listContext()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	certs, err := c.Certificates(ctx, ws)
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var out []string
	for _, cert := range certs {
		if strings.HasPrefix(cert.Name, toComplete) {
			out = append(out, cert.Name)
		}
	}
	return out, cobra.ShellCompDirectiveNoFileComp
}

func completeDomains(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	ctx, c, ws, err := listContext()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	domains, err := c.Domains(ctx, ws, "")
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var out []string
	for _, d := range domains {
		if strings.HasPrefix(d.Name, toComplete) {
			out = append(out, d.Name)
		}
	}
	return out, cobra.ShellCompDirectiveNoFileComp
}
