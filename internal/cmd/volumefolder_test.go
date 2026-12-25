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
	"archive/tar"
	"bytes"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func tarOf(t *testing.T, hdrs ...tar.Header) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, h := range hdrs {
		if h.Typeflag == tar.TypeReg {
			h.Size = int64(len(h.Name))
		}
		h.ModTime = time.Unix(1700000000, 0)
		if err := tw.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg {
			_, _ = io.WriteString(tw, h.Name)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return &buf
}

func regular(name string) tar.Header {
	return tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: 0o644}
}

func put(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func contentOf(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func assertNoStaging(t *testing.T, dir string) {
	t.Helper()
	if left, _ := filepath.Glob(filepath.Join(dir, ".miabi-download-*")); len(left) > 0 {
		t.Errorf("staging left behind: %v", left)
	}
}

func TestFolderDestinations(t *testing.T) {
	for _, tt := range []struct {
		dst      string
		contents bool
		want     string
	}{
		{"app/site", false, "app/site"},
		{"app/", false, "app/site"},
		{"", false, "site"},
		{"", true, ""},
		{"app/", true, "app"},
		{".", false, ""},
	} {
		if got := remoteFolderDest(tt.dst, "site", tt.contents); got != tt.want {
			t.Errorf("remote %q contents=%t = %q, want %q", tt.dst, tt.contents, got, tt.want)
		}
	}
	for _, tt := range []struct {
		dst      string
		contents bool
		want     string
	}{
		{"./out", false, "out"},
		{"out/", false, "out/site"},
		{".", false, "site"},
		{"..", false, "../site"},
		{".", true, "."},
	} {
		if got := filepath.ToSlash(localFolderDest(tt.dst, "site", tt.contents)); got != tt.want {
			t.Errorf("local %q contents=%t = %q, want %q", tt.dst, tt.contents, got, tt.want)
		}
	}
	for p, want := range map[string]bool{".": true, "./site/.": true, "site": false, "site/": false, "..": false, "a.": false} {
		if contentsOnly(p) != want {
			t.Errorf("contentsOnly(%q) = %t", p, !want)
		}
	}
}

func TestReceiveFolderMerges(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "site")
	put(t, filepath.Join(dst, "keep.txt"), "mine")
	put(t, filepath.Join(dst, "css", "old.css"), "mine")
	got, err := receiveFolder(tarOf(t,
		tar.Header{Name: "css/", Typeflag: tar.TypeDir, Mode: 0o500},
		regular("css/new.css"), regular("js/deep/a.js"),
		tar.Header{Name: "latest", Typeflag: tar.TypeSymlink, Linkname: "css/new.css"},
		tar.Header{Name: "hard", Typeflag: tar.TypeLink, Linkname: "css/new.css"},
		tar.Header{Name: "abs", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"},
	), dst, false)
	if err != nil {
		t.Fatal(err)
	}
	for p, want := range map[string]string{
		"keep.txt": "mine", "css/old.css": "mine", "css/new.css": "css/new.css",
		"js/deep/a.js": "js/deep/a.js", "latest": "css/new.css", "hard": "css/new.css",
	} {
		if c := contentOf(t, filepath.Join(dst, p)); c != want {
			t.Errorf("%s = %q, want %q", p, c, want)
		}
	}
	if got.files != 4 || len(got.skipped) != 1 || got.skipped[0] != "abs" {
		t.Errorf("received = %+v", got)
	}
	if _, err := os.Lstat(filepath.Join(dst, "abs")); !os.IsNotExist(err) {
		t.Error("an escaping link was created")
	}
	assertNoStaging(t, dst)
}

func TestReceiveFolderConflicts(t *testing.T) {
	dst := t.TempDir()
	put(t, filepath.Join(dst, "z.txt"), "mine")
	if _, err := receiveFolder(tarOf(t, regular("a.txt"), regular("z.txt")), dst, false); err == nil || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("err = %v, want a --force hint", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "a.txt")); !os.IsNotExist(err) || contentOf(t, filepath.Join(dst, "z.txt")) != "mine" {
		t.Error("a refused download changed the folder")
	}
	assertNoStaging(t, dst)
	if _, err := receiveFolder(tarOf(t, regular("a.txt"), regular("z.txt")), dst, true); err != nil {
		t.Fatal(err)
	}
	if contentOf(t, filepath.Join(dst, "z.txt")) != "z.txt" {
		t.Error("--force did not overwrite")
	}
	if _, err := receiveFolder(tarOf(t, regular("z.txt/x")), dst, true); err == nil {
		t.Error("--force replaced a file with a folder")
	}
}

func TestReceiveFolderStaysInside(t *testing.T) {
	parent := t.TempDir()
	dst := filepath.Join(parent, "out")
	for name, buf := range map[string]*bytes.Buffer{
		"dotdot":   tarOf(t, regular("../evil")),
		"absolute": tarOf(t, regular("/evil")),
		"cut off":  bytes.NewBuffer(tarOf(t, regular("a"), regular("b")).Bytes()[:1200]),
	} {
		if _, err := receiveFolder(buf, dst, true); err == nil {
			t.Errorf("%s: accepted", name)
		}
		if _, err := os.Stat(dst); !os.IsNotExist(err) {
			t.Errorf("%s: left %s behind", name, dst)
		}
	}
	// A link already in the local folder must not carry the download elsewhere.
	outside := filepath.Join(parent, "outside")
	put(t, filepath.Join(outside, "x"), "mine")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dst, "d")); err != nil {
		t.Skip(err)
	}
	if _, err := receiveFolder(tarOf(t, regular("d/x")), dst, true); err == nil || contentOf(t, filepath.Join(outside, "x")) != "mine" {
		t.Errorf("wrote through a link: %v", err)
	}
}

func TestScanAndWriteFolder(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "sub", "a b.txt"), "hello")
	if err := os.Mkdir(filepath.Join(dir, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("sub/a b.txt", filepath.Join(dir, "link")); err != nil {
		t.Skip(err)
	}
	tree, err := scanFolder(dir)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	if err := tree.write(tw); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "copy")
	if _, err := receiveFolder(&buf, dst, false); err != nil {
		t.Fatal(err)
	}
	if contentOf(t, filepath.Join(dst, "link")) != "hello" {
		t.Error("link or file lost")
	}
	if info, err := os.Stat(filepath.Join(dst, "empty")); err != nil || !info.IsDir() {
		t.Error("empty folder lost")
	}

	if err := os.Symlink("../../etc", filepath.Join(dir, "sub", "out")); err != nil {
		t.Fatal(err)
	}
	if _, err := scanFolder(dir); err == nil || !strings.Contains(err.Error(), "outside the folder") {
		t.Errorf("escaping link: %v", err)
	}
}

func TestWriteFileEntryDetectsShrinking(t *testing.T) {
	err := writeFileEntry(tar.NewWriter(io.Discard), &tar.Header{Name: "log", Size: 10, Mode: int64(fs.FileMode(0o644))}, strings.NewReader("abc"))
	if err == nil || !strings.Contains(err.Error(), "shrank") {
		t.Fatalf("err = %v", err)
	}
}
