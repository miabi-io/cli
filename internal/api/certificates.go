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
	"strconv"
	"time"
)

// Certificate never carries its PEM or key.
type Certificate struct {
	ID             uint              `json:"id"`
	Name           string            `json:"name"`
	DisplayName    string            `json:"display_name"`
	Source         string            `json:"source"`
	Status         string            `json:"status"`
	CommonName     string            `json:"common_name"`
	DNSNames       []string          `json:"dns_names"`
	Issuer         string            `json:"issuer"`
	NotBefore      time.Time         `json:"not_before"`
	NotAfter       time.Time         `json:"not_after"`
	RequestedNames []string          `json:"requested_names,omitempty"`
	AutoRenew      bool              `json:"auto_renew"`
	LastError      string            `json:"last_error,omitempty"`
	IssueAttempts  int               `json:"issue_attempts"`
	NextRetryAt    *time.Time        `json:"next_retry_at,omitempty"`
	Metadata       map[string]string `json:"metadata,omitempty"`
	CreatedAt      time.Time         `json:"created_at"`
}

type CertificateRef struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
}

type IssueCertificateRequest struct {
	DomainID        uint   `json:"domain_id"`
	Name            string `json:"name,omitempty"`
	IncludeWildcard bool   `json:"include_wildcard"`
	AutoRenew       bool   `json:"auto_renew"`
}

type ImportCertificateRequest struct {
	Name    string `json:"name"`
	CertPEM string `json:"cert_pem"`
	KeyPEM  string `json:"key_pem"`
}

type ReplaceCertificateRequest struct {
	CertPEM string `json:"cert_pem"`
	KeyPEM  string `json:"key_pem"`
}

func (c *Client) certPath(ws string, suffix string) string {
	return fmt.Sprintf("/api/v1/workspaces/%s/certificates%s", ws, suffix)
}

func (c *Client) Certificates(ctx context.Context, ws string) ([]Certificate, error) {
	var out []Certificate
	return out, c.get(ctx, c.certPath(ws, ""), &out)
}

func (c *Client) Certificate(ctx context.Context, ws string, id uint) (*Certificate, error) {
	var out Certificate
	return &out, c.get(ctx, c.certPath(ws, fmt.Sprintf("/%d", id)), &out)
}

func (c *Client) IssueCertificate(ctx context.Context, ws string, req IssueCertificateRequest) (*Certificate, error) {
	var out Certificate
	return &out, c.post(ctx, c.certPath(ws, "/issue"), req, &out)
}

func (c *Client) ImportCertificate(ctx context.Context, ws string, req ImportCertificateRequest) (*Certificate, error) {
	var out Certificate
	return &out, c.post(ctx, c.certPath(ws, ""), req, &out)
}

func (c *Client) ReplaceCertificate(ctx context.Context, ws string, id uint, req ReplaceCertificateRequest) (*Certificate, error) {
	var out Certificate
	return &out, c.put(ctx, c.certPath(ws, fmt.Sprintf("/%d", id)), req, &out)
}

func (c *Client) ReissueCertificate(ctx context.Context, ws string, id uint) (*Certificate, error) {
	var out Certificate
	return &out, c.post(ctx, c.certPath(ws, fmt.Sprintf("/%d/reissue", id)), nil, &out)
}

func (c *Client) DeleteCertificate(ctx context.Context, ws string, id uint) error {
	return c.del(ctx, c.certPath(ws, fmt.Sprintf("/%d", id)), nil)
}

func (c *Client) CertificateRoutes(ctx context.Context, ws string, id uint) ([]CertificateRef, error) {
	var out []CertificateRef
	return out, c.get(ctx, c.certPath(ws, fmt.Sprintf("/%d/usage", id)), &out)
}

func (c *Client) CertificateDomains(ctx context.Context, ws string, id uint) ([]CertificateRef, error) {
	var out []CertificateRef
	return out, c.get(ctx, c.certPath(ws, fmt.Sprintf("/%d/usage/domains", id)), &out)
}

// ResolveCertificate takes a name or a numeric id.
func (c *Client) ResolveCertificate(ctx context.Context, ws, ref string) (*Certificate, error) {
	if id, err := strconv.ParseUint(ref, 10, 64); err == nil {
		return c.Certificate(ctx, ws, uint(id))
	}
	certs, err := c.Certificates(ctx, ws)
	if err != nil {
		return nil, err
	}
	for i := range certs {
		if certs[i].Name == ref {
			return &certs[i], nil
		}
	}
	return nil, fmt.Errorf("certificate %q not found in this workspace", ref)
}

// ResolveDomain takes a hostname or a numeric id.
func (c *Client) ResolveDomain(ctx context.Context, ws, ref string) (*Domain, error) {
	domains, err := c.Domains(ctx, ws, "")
	if err != nil {
		return nil, err
	}
	id, _ := strconv.ParseUint(ref, 10, 64)
	for i := range domains {
		if domains[i].Name == ref || (id > 0 && domains[i].ID == uint(id)) {
			return &domains[i], nil
		}
	}
	return nil, fmt.Errorf("domain %q not found in this workspace", ref)
}

// SetDomainCertificate attaches certID to the domain, or detaches its certificate when certID is nil.
func (c *Client) SetDomainCertificate(ctx context.Context, ws string, domainID uint, certID *uint) (*Domain, error) {
	var out Domain
	body := map[string]any{"certificate_id": certID}
	return &out, c.put(ctx, fmt.Sprintf("/api/v1/workspaces/%s/domains/%d/certificate", ws, domainID), body, &out)
}
