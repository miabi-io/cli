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
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/miabi-io/cli/internal/api"
)

func TestCertExpiry(t *testing.T) {
	if got := certExpiry(time.Time{}); got != "-" {
		t.Errorf("zero = %q", got)
	}
	if got := certExpiry(time.Now().Add(-time.Hour)); !strings.HasPrefix(got, "expired ") {
		t.Errorf("past = %q", got)
	}
	if got := certExpiry(time.Now().Add(30*24*time.Hour + time.Hour)); !strings.HasSuffix(got, "(30d)") {
		t.Errorf("future = %q", got)
	}
}

func TestCertNamesFallsBackToRequested(t *testing.T) {
	issuing := api.Certificate{RequestedNames: []string{"example.com", "*.example.com"}}
	if got := certNames(issuing); len(got) != 2 {
		t.Errorf("issuing = %v", got)
	}
	issued := api.Certificate{DNSNames: []string{"example.com"}, RequestedNames: []string{"x"}}
	if got := certNames(issued); got[0] != "example.com" {
		t.Errorf("issued = %v", got)
	}
}

func TestReadCertAndKey(t *testing.T) {
	dir := t.TempDir()
	certFile, keyFile, junk := filepath.Join(dir, "c.pem"), filepath.Join(dir, "k.pem"), filepath.Join(dir, "j.txt")
	_ = os.WriteFile(certFile, []byte("-----BEGIN CERTIFICATE-----\nx\n-----END CERTIFICATE-----\n"), 0o600)
	_ = os.WriteFile(keyFile, []byte("-----BEGIN PRIVATE KEY-----\nx\n-----END PRIVATE KEY-----\n"), 0o600)
	_ = os.WriteFile(junk, []byte("hello"), 0o600)

	certCertFile, certKeyFile = certFile, keyFile
	if c, k, err := readCertAndKey(); err != nil || !strings.Contains(c, "CERTIFICATE") || !strings.Contains(k, "PRIVATE KEY") {
		t.Fatalf("read = %q, %q, %v", c, k, err)
	}
	certKeyFile = junk
	if _, _, err := readCertAndKey(); err == nil || !strings.Contains(err.Error(), "--key") {
		t.Errorf("junk key err = %v", err)
	}
	certCertFile, certKeyFile = "-", "-"
	if _, _, err := readCertAndKey(); err == nil {
		t.Error("both on stdin should be refused")
	}
}

func TestRetryIn(t *testing.T) {
	if got := retryIn(time.Now().Add(15 * time.Minute)); got != "in 15m" {
		t.Errorf("15m = %q", got)
	}
	if got := retryIn(time.Now().Add(-time.Minute)); got != "any moment" {
		t.Errorf("past = %q", got)
	}
	if got := retryIn(time.Now().Add(3*time.Hour + time.Minute)); got != "in 3h" {
		t.Errorf("3h = %q", got)
	}
}
