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
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/miabi-io/cli/internal/api"
	"github.com/miabi-io/cli/internal/ui"
)

var ownerRe = regexp.MustCompile(`^\d+(:\d+)?$`)

type volumeTree struct {
	c   *api.Client
	ws  string
	id  uint
	ref string
}

func endsWithSeparator(p string) bool {
	return p != "" && os.IsPathSeparator(p[len(p)-1]) || strings.HasSuffix(p, "/")
}

// contentsOnly reports a path ending in "." such as "./site/.", which copies what is inside the folder.
func contentsOnly(p string) bool {
	return p == "." || strings.HasSuffix(p, "/.") || strings.HasSuffix(p, string(filepath.Separator)+".")
}

func isFolderError(err error) bool {
	var ae *api.APIError
	return errors.As(err, &ae) && ae.Code == api.CodeVolumePathIsDirectory
}

func sizeText(n int64) string {
	if n == 0 {
		return "0B"
	}
	return humanBytes(n)
}

func countFiles(n int) string {
	if n == 1 {
		return "1 file"
	}
	return fmt.Sprintf("%d files", n)
}

// Windows has no Unix permission bits; Go reports every file there as 0666.
func localMode(info fs.FileInfo) fs.FileMode {
	if runtime.GOOS != "windows" {
		return info.Mode().Perm()
	}
	if info.IsDir() {
		return 0o755
	}
	return 0o644
}

func linkEscapes(name, target string) bool {
	target = filepath.ToSlash(target)
	if path.IsAbs(target) || filepath.IsAbs(target) {
		return true
	}
	to := path.Join(path.Dir(name), target)
	return to == ".." || strings.HasPrefix(to, "../")
}

type localEntry struct {
	rel  string
	info fs.FileInfo
	link string
}

type localTree struct {
	root    string
	entries []localEntry
	bytes   int64
	skipped int
}

func scanFolder(dir string) (*localTree, error) {
	// WalkDir does not descend into a root that is itself a link.
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	t := &localTree{root: root}
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == root {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		e := localEntry{rel: filepath.ToSlash(rel), info: info}
		switch {
		case info.Mode()&fs.ModeSymlink != 0:
			if e.link, err = os.Readlink(p); err != nil {
				return err
			}
			if linkEscapes(e.rel, e.link) {
				return fmt.Errorf("%s links to %s, outside the folder, so it would be broken in the volume — remove it or copy its target", p, e.link)
			}
			e.link = filepath.ToSlash(e.link)
		case info.Mode().IsRegular():
			t.bytes += info.Size()
		case !info.IsDir():
			t.skipped++
			return nil
		}
		t.entries = append(t.entries, e)
		if t.bytes > api.MaxVolumeArchiveBytes || len(t.entries) > api.MaxVolumeArchiveEntries {
			return fmt.Errorf("%s is over the panel's limit of %s or %d entries per copy — copy its subfolders separately",
				dir, humanBytes(api.MaxVolumeArchiveBytes), api.MaxVolumeArchiveEntries)
		}
		return nil
	})
	return t, err
}

func (t *localTree) write(tw *tar.Writer) error {
	for _, e := range t.entries {
		hdr := &tar.Header{Name: e.rel, Mode: int64(localMode(e.info)), ModTime: e.info.ModTime()}
		switch {
		case e.info.IsDir():
			hdr.Typeflag, hdr.Name = tar.TypeDir, e.rel+"/"
		case e.link != "":
			hdr.Typeflag, hdr.Linkname = tar.TypeSymlink, e.link
		default:
			f, err := os.Open(filepath.Join(t.root, filepath.FromSlash(e.rel)))
			if err != nil {
				return err
			}
			hdr.Size = e.info.Size()
			err = writeFileEntry(tw, hdr, f)
			_ = f.Close()
			if err != nil {
				return err
			}
			continue
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
	}
	return nil
}

// A growing file is cut at the size announced in its header; a shrinking one cannot be sent.
func writeFileEntry(tw *tar.Writer, hdr *tar.Header, r io.Reader) error {
	hdr.Typeflag = tar.TypeReg
	if err := tw.WriteHeader(hdr); err != nil {
		return err
	}
	if _, err := io.CopyN(tw, r, hdr.Size); errors.Is(err, io.EOF) {
		return fmt.Errorf("%s shrank while it was being copied", hdr.Name)
	} else if err != nil {
		return err
	}
	return nil
}

func sendArchive(ctx context.Context, v volumeTree, dir string, write func(*tar.Writer) error) (*api.VolumeArchiveResult, error) {
	pr, pw := io.Pipe()
	defer func() { _ = pr.Close() }()
	go func() {
		tw := tar.NewWriter(pw)
		err := write(tw)
		if err == nil {
			err = tw.Close()
		}
		_ = pw.CloseWithError(err)
	}()
	return v.c.UploadVolumeArchive(ctx, v.ws, v.id, dir, volCpChown, pr)
}

// remoteFolderDest is the exact path given, unless it ends in a slash: then the folder lands inside it.
func remoteFolderDest(remotePath, name string, contents bool) string {
	dest := path.Clean(remotePath)
	if !contents && (remotePath == "" || strings.HasSuffix(remotePath, "/")) {
		dest = path.Join(remotePath, name)
	}
	if dest == "." {
		return ""
	}
	return dest
}

func localFolderDest(dst, name string, contents bool) string {
	base := filepath.Base(dst)
	if !contents && (endsWithSeparator(dst) || base == "." || base == "..") {
		return filepath.Join(dst, name)
	}
	return filepath.Clean(dst)
}

func uploadFolder(ctx context.Context, src, volRef, remotePath string) error {
	abs, err := filepath.Abs(src)
	if err != nil {
		return err
	}
	dest := remoteFolderDest(remotePath, filepath.Base(abs), contentsOnly(src))
	tree, err := scanFolder(src)
	if err != nil {
		return err
	}
	c, ws, id, err := volumeConn(ctx, volRef)
	if err != nil {
		return err
	}
	sp := ui.NewSpinner(fmt.Sprintf("Uploading %s to %s", src, volRef))
	sp.Start()
	res, err := sendArchive(ctx, volumeTree{c: c, ws: ws, id: id}, dest, tree.write)
	sp.Stop()
	if err != nil {
		return err
	}
	if tree.skipped > 0 {
		ui.Warn("Skipped %d sockets, pipes or devices.", tree.skipped)
	}
	ui.Success("Uploaded %s to %s:/%s %s", countFiles(res.Files), volRef, res.Path, ui.Dim("("+sizeText(res.Bytes)+")"))
	return nil
}

// refuseUnreportedFolder covers servers that answer a folder download with an empty file.
func (v volumeTree) refuseUnreportedFolder(ctx context.Context, remotePath string) error {
	files, err := v.c.VolumeFiles(ctx, v.ws, v.id)
	if err != nil {
		return fmt.Errorf("%s came back empty and could not be checked: %w", remotePath, err)
	}
	for _, f := range files {
		if f.IsDir && f.Path == path.Clean(remotePath) {
			return api.ErrFolderCopyUnsupported
		}
	}
	return nil
}

func (v volumeTree) downloadFolder(ctx context.Context, remotePath, dst string) error {
	if dst == "-" {
		return fmt.Errorf("only a single file can be written to stdout, not a folder")
	}
	folder := strings.TrimPrefix(path.Clean("/"+remotePath), "/")
	local := localFolderDest(dst, path.Base(folder), contentsOnly(remotePath) || folder == "")

	body, err := v.c.DownloadVolumeArchive(ctx, v.ws, v.id, folder)
	if err != nil {
		return err
	}
	defer func() { _ = body.Close() }()
	sp := ui.NewSpinner(fmt.Sprintf("Downloading %s from %s", remotePath, v.ref))
	sp.Start()
	got, err := receiveFolder(body, local, volCpForce)
	sp.Stop()
	if err != nil {
		return err
	}
	if len(got.skipped) > 0 {
		ui.Warn("Skipped %d symbolic links that point outside the folder, e.g. %s.", len(got.skipped), got.skipped[0])
	}
	ui.Success("Wrote %s to %s %s", countFiles(got.files), ui.Bold(local), ui.Dim("("+sizeText(got.bytes)+")"))
	return nil
}

type received struct {
	files   int
	bytes   int64
	skipped []string
}

// receiveFolder unpacks beside the final files first, so a conflict or a broken transfer changes nothing.
func receiveFolder(r io.Reader, dst string, force bool) (got *received, err error) {
	_, statErr := os.Stat(dst)
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return nil, err
	}
	// os.Root keeps hostile names and links in the volume from writing outside dst.
	root, err := os.OpenRoot(dst)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	stagePath, err := os.MkdirTemp(dst, ".miabi-download-*")
	if err != nil {
		return nil, err
	}
	stageName := filepath.Base(stagePath)
	defer func() {
		_ = os.RemoveAll(stagePath)
		if err != nil && errors.Is(statErr, fs.ErrNotExist) {
			// Remove, not RemoveAll: it fails harmlessly if anything else is in there.
			_ = os.Remove(dst)
		}
	}()
	stage, err := root.OpenRoot(stageName)
	if err != nil {
		return nil, err
	}
	defer func() { _ = stage.Close() }()

	if got, err = extractTar(r, stage); err != nil {
		return nil, err
	}
	if err = checkConflicts(stage, root, dst, force); err != nil {
		return nil, err
	}
	return got, mergeStage(stage, root, stageName)
}

func extractTar(r io.Reader, stage *os.Root) (*received, error) {
	got := &received{}
	links := map[string]string{}
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("the download was cut off: %w", err)
		}
		slashed := path.Clean(hdr.Name)
		name := filepath.FromSlash(slashed)
		if parent := filepath.Dir(name); parent != "." {
			if err := stage.MkdirAll(parent, 0o755); err != nil {
				return nil, err
			}
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			// The owner bits keep a read-only folder from blocking its own contents.
			if err := stage.Mkdir(name, fs.FileMode(hdr.Mode).Perm()|0o700); err != nil && !errors.Is(err, fs.ErrExist) {
				return nil, err
			}
		case tar.TypeReg:
			if err := extractFile(stage, name, hdr, tr); err != nil {
				return nil, err
			}
			got.files++
			got.bytes += hdr.Size
		case tar.TypeLink:
			if err := stage.Link(filepath.FromSlash(path.Clean(hdr.Linkname)), name); err != nil {
				return nil, err
			}
			got.files++
		case tar.TypeSymlink:
			if linkEscapes(slashed, hdr.Linkname) {
				got.skipped = append(got.skipped, slashed)
				continue
			}
			links[name] = hdr.Linkname
		}
	}
	// Last, so no file is ever written through a link.
	for name, target := range links {
		if err := stage.Symlink(filepath.FromSlash(target), name); err != nil {
			return nil, err
		}
		got.files++
	}
	return got, nil
}

func extractFile(stage *os.Root, name string, hdr *tar.Header, r io.Reader) error {
	f, err := stage.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, fs.FileMode(hdr.Mode).Perm())
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("%s clashes with another name in the folder that differs only in case", hdr.Name)
	}
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return stage.Chtimes(name, hdr.ModTime, hdr.ModTime)
}

func checkConflicts(stage, root *os.Root, dst string, force bool) error {
	var clashes []string
	err := fs.WalkDir(stage.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == "." {
			return err
		}
		name := filepath.FromSlash(p)
		if d.IsDir() {
			info, err := root.Stat(name)
			if errors.Is(err, fs.ErrNotExist) {
				return fs.SkipDir
			}
			if err != nil {
				return err
			}
			if !info.IsDir() {
				return fmt.Errorf("%s is a file here but a folder in the volume", filepath.Join(dst, name))
			}
			return nil
		}
		info, err := root.Lstat(name)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.IsDir() {
			return fmt.Errorf("%s is a folder here but a file in the volume", filepath.Join(dst, name))
		}
		clashes = append(clashes, filepath.Join(dst, name))
		return nil
	})
	if err != nil {
		return err
	}
	switch {
	case force || len(clashes) == 0:
		return nil
	case len(clashes) == 1:
		return fmt.Errorf("%s already exists — pass --force to overwrite it", clashes[0])
	default:
		return fmt.Errorf("%d files already exist, e.g. %s — pass --force to overwrite them", len(clashes), clashes[0])
	}
}

func mergeStage(stage, root *os.Root, stageName string) error {
	return fs.WalkDir(stage.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == "." {
			return err
		}
		name := filepath.FromSlash(p)
		if !d.IsDir() {
			return root.Rename(filepath.Join(stageName, name), name)
		}
		if _, err := root.Stat(name); !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err := root.Rename(filepath.Join(stageName, name), name); err != nil {
			return err
		}
		return fs.SkipDir
	})
}
