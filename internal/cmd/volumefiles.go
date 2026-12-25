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
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/miabi-io/cli/internal/api"
	"github.com/miabi-io/cli/internal/ui"
	"github.com/spf13/cobra"
)

func init() {
	volLsFilesCmd.Flags().StringVar(&volFilePath, "path", "", "only list entries under this directory")
	volCpCmd.Flags().BoolVarP(&volCpForce, "force", "f", false, "when downloading, overwrite local files that exist")
	volCpCmd.Flags().StringVar(&volCpChown, "chown", "", "when uploading, numeric uid[:gid] to own the files (default root)")
	volRmFileCmd.Flags().BoolVarP(&volFileRmYes, "yes", "y", false, "skip the confirmation prompt")

	volLsFilesCmd.ValidArgsFunction = completeVolumes
	volRmFileCmd.ValidArgsFunction = completeVolumeFiles

	volCmd.AddCommand(volLsFilesCmd, volCpCmd, volRmFileCmd)
}

var (
	volFilePath  string
	volCpForce   bool
	volCpChown   string
	volFileRmYes bool
)

var volLsFilesCmd = &cobra.Command{
	Use:     "ls-files <volume> [--path <dir>]",
	Aliases: []string{"files"},
	Short:   "List the files stored in a volume",
	Long: "Lists a volume's contents recursively, relative to its root. The panel reads\n" +
		"the volume with a short-lived helper container, so the first call on a node may\n" +
		"pause while that image is pulled, and the listing is capped at 5000 entries.",
	Example: "  miabi volumes ls-files web-data\n" +
		"  miabi volumes ls-files web-data --path uploads",
	Args: cobra.ExactArgs(1),
	RunE: func(_ *cobra.Command, args []string) error {
		ctx := context.Background()
		c, ws, id, err := volumeConn(ctx, args[0])
		if err != nil {
			return err
		}
		all, err := c.VolumeFiles(ctx, ws, id)
		if err != nil {
			return err
		}
		// Truncation is a property of what the panel sent; measuring it after the --path filter would hide it.
		truncated := len(all) >= api.MaxListedVolumeFiles
		files := filterFiles(all, volFilePath)
		sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
		if structured() {
			return emit(files)
		}
		if len(files) == 0 {
			if volFilePath != "" {
				ui.Info("Nothing under %s in %s.", volFilePath, args[0])
			} else {
				ui.Info("Volume %s is empty.", args[0])
			}
			if truncated {
				ui.Warn("The listing hit the panel's %d-entry cap — entries under that path may exist beyond it.", api.MaxListedVolumeFiles)
			}
			return nil
		}
		t := ui.NewTable("PATH", "SIZE", "MODIFIED")
		for _, f := range files {
			t.Row(filePathCell(f), fileSizeCell(f), fileAgeCell(f))
		}
		t.Print()
		if truncated {
			ui.Warn("The listing hit the panel's %d-entry cap — some files are not shown.", api.MaxListedVolumeFiles)
		}
		return nil
	},
}

var volCpCmd = &cobra.Command{
	Use:   "cp <src> <dst>",
	Short: "Copy a file or folder into or out of a volume",
	Long: "Copies a file or a folder, with exactly one side qualified as\n" +
		"<volume>:<path>. The other side is a local path (for a single file, \"-\" is\n" +
		"stdin when uploading, stdout when downloading). Paths inside a volume are\n" +
		"relative to its root, so a leading slash is optional.\n\n" +
		"The destination is the exact path to write, whether or not it exists. End it\n" +
		"with a slash to copy into that folder under the source's own name, or end the\n" +
		"source with \"/.\" to copy only the folder's contents.\n\n" +
		"Folders are merged: files with the same name are replaced and nothing else is\n" +
		"deleted. Uploading overwrites files in the volume; downloading refuses to\n" +
		"overwrite local files unless --force. Uploaded files belong to root unless\n" +
		"--chown says otherwise. The panel accepts files up to 512 MiB, and folders up\n" +
		"to 2 GiB.",
	Example: "  miabi volumes cp ./nginx.conf web-data:/conf/nginx.conf\n" +
		"  miabi volumes cp ./site web-data:/app/site --chown 1000:1000\n" +
		"  miabi volumes cp ./site/. web-data:/\n" +
		"  miabi volumes cp web-data:/app/site ./site\n" +
		"  miabi volumes cp web-data:/dump.sql - | gzip > dump.sql.gz",
	Args: cobra.ExactArgs(2),
	RunE: func(_ *cobra.Command, args []string) error {
		srcVol, srcPath, srcRemote := splitVolumeRef(args[0])
		dstVol, dstPath, dstRemote := splitVolumeRef(args[1])
		switch {
		case srcRemote == dstRemote && srcRemote:
			return fmt.Errorf("cannot copy between two volumes — download to a local file first")
		case srcRemote == dstRemote:
			return fmt.Errorf("one side must name a volume as <volume>:<path>")
		}
		if volCpChown != "" && (srcRemote || !ownerRe.MatchString(volCpChown)) {
			return fmt.Errorf("--chown takes a numeric uid or uid:gid, and only applies when uploading")
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if srcRemote {
			return downloadFromVolume(ctx, srcVol, srcPath, args[1])
		}
		return uploadToVolume(ctx, args[0], dstVol, dstPath)
	},
}

var volRmFileCmd = &cobra.Command{
	Use:     "rm-file <volume> <path>",
	Aliases: []string{"delete-file"},
	Short:   "Delete a file or directory from a volume",
	Long: "Removes one entry from the volume. A directory is removed recursively with\n" +
		"everything under it, which is why this asks before acting.",
	Example: "  miabi volumes rm-file web-data conf/nginx.conf\n" +
		"  miabi volumes rm-file web-data uploads --yes",
	Args: cobra.ExactArgs(2),
	RunE: func(_ *cobra.Command, args []string) error {
		ctx := context.Background()
		c, ws, id, err := volumeConn(ctx, args[0])
		if err != nil {
			return err
		}
		target := strings.TrimPrefix(args[1], "/")
		if target == "" {
			return fmt.Errorf("a path inside the volume is required")
		}
		if !volFileRmYes && !structured() {
			prompt := fmt.Sprintf("Delete %s from volume %s?", ui.Bold(target), args[0])
			// A directory takes everything under it, so say how much that is.
			if files, ferr := c.VolumeFiles(ctx, ws, id); ferr == nil {
				if n := countUnder(files, target); n > 0 {
					prompt = fmt.Sprintf("Delete %s from volume %s, and the %d entries under it? This cannot be undone.",
						ui.Bold(target), args[0], n)
				}
			}
			if !ui.Confirm(prompt) {
				ui.Info("Aborted.")
				return nil
			}
		}
		if err := c.DeleteVolumeFile(ctx, ws, id, target); err != nil {
			return err
		}
		ui.Success("Deleted %s from %s", ui.Bold(target), ui.Bold(args[0]))
		return nil
	},
}

func downloadFromVolume(ctx context.Context, volRef, remotePath, dst string) error {
	c, ws, id, err := volumeConn(ctx, volRef)
	if err != nil {
		return err
	}
	src := volumeTree{c: c, ws: ws, id: id, ref: volRef}
	if remotePath == "" || strings.HasSuffix(remotePath, "/") || contentsOnly(remotePath) {
		return src.downloadFolder(ctx, remotePath, dst)
	}
	remotePath = strings.TrimPrefix(remotePath, "/")
	// Resolve the destination first so a name collision fails before minutes of transfer.
	local := dst
	if local != "-" {
		if info, serr := os.Stat(local); endsWithSeparator(local) || (serr == nil && info.IsDir()) {
			local = filepath.Join(local, path.Base(remotePath))
		}
		if info, serr := os.Stat(local); serr == nil && !info.IsDir() && !volCpForce {
			return fmt.Errorf("%s already exists — pass --force to overwrite it", local)
		}
	}

	body, err := c.OpenVolumeFile(ctx, ws, id, remotePath)
	if isFolderError(err) {
		return src.downloadFolder(ctx, remotePath, dst)
	}
	if err != nil {
		return err
	}
	defer func() { _ = body.Close() }()
	if local == "-" {
		n, err := io.Copy(os.Stdout, body)
		if err == nil && n == 0 {
			return src.refuseUnreportedFolder(ctx, remotePath)
		}
		return err
	}

	if err := os.MkdirAll(filepath.Dir(local), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(local), ".miabi-download-*")
	if err != nil {
		return err
	}
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
	}()

	sp := ui.NewSpinner(fmt.Sprintf("Downloading %s from %s", remotePath, volRef))
	sp.Start()
	n, err := io.Copy(tmp, body)
	sp.Stop()
	if err != nil {
		return err
	}
	if n == 0 {
		if err := src.refuseUnreportedFolder(ctx, remotePath); err != nil {
			return err
		}
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), local); err != nil {
		return err
	}
	ui.Success("Wrote %s %s", ui.Bold(local), ui.Dim("("+sizeText(n)+")"))
	return nil
}

// uploadToVolume creates the remote file's parent directories as needed.
func uploadToVolume(ctx context.Context, src, volRef, remotePath string) error {
	remotePath = strings.TrimPrefix(remotePath, "/")
	into := remotePath == "" || strings.HasSuffix(remotePath, "/")

	var (
		body io.Reader
		size int64
		mode = os.FileMode(0o644)
	)
	if src == "-" {
		if into {
			return fmt.Errorf("the destination must name a file when reading stdin, e.g. %s:/conf/app.conf", volRef)
		}
		data, err := readAllStdin()
		if err != nil {
			return err
		}
		body, size = bytes.NewReader(data), int64(len(data))
	} else {
		info, err := os.Stat(src)
		if err != nil {
			return err
		}
		if info.IsDir() {
			return uploadFolder(ctx, src, volRef, remotePath)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s is not a regular file or a folder", src)
		}
		if into {
			remotePath = path.Join(remotePath, filepath.Base(src))
		}
		f, err := os.Open(src)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		body, size, mode = f, info.Size(), localMode(info)
	}
	if size > api.MaxVolumeUploadBytes {
		return fmt.Errorf("%s is %s — the panel rejects uploads over %s",
			src, humanBytes(size), humanBytes(api.MaxVolumeUploadBytes))
	}
	c, ws, id, err := volumeConn(ctx, volRef)
	if err != nil {
		return err
	}
	subdir, name := path.Split(remotePath)
	sp := ui.NewSpinner(fmt.Sprintf("Uploading %s to %s", name, volRef))
	sp.Start()
	dest := path.Clean(remotePath)
	if volCpChown == "" {
		dest, err = c.UploadVolumeFile(ctx, ws, id, strings.TrimSuffix(subdir, "/"), name, body)
	} else {
		// Only the archive endpoint can set an owner.
		_, err = sendArchive(ctx, volumeTree{c: c, ws: ws, id: id}, strings.TrimSuffix(subdir, "/"), func(tw *tar.Writer) error {
			return writeFileEntry(tw, &tar.Header{Name: name, Mode: int64(mode), Size: size, ModTime: time.Now()}, body)
		})
	}
	sp.Stop()
	if err != nil {
		return err
	}
	label := src
	if label == "-" {
		label = "stdin"
	}
	ui.Success("Uploaded %s to %s:%s %s", ui.Bold(label), volRef, dest, ui.Dim("("+sizeText(size)+")"))
	return nil
}

// Unlike readFileOrStdin, readAllStdin keeps the trailing newline: volume files are copied byte for byte.
func readAllStdin() ([]byte, error) { return io.ReadAll(os.Stdin) }

// A single-letter prefix is a Windows drive, not a volume, so "C:\src" stays a local path.
func splitVolumeRef(arg string) (vol, p string, remote bool) {
	head, tail, ok := strings.Cut(arg, ":")
	if !ok || head == "" {
		return "", arg, false
	}
	if len(head) == 1 && isDriveLetter(head[0]) {
		return "", arg, false
	}
	return head, tail, true
}

func isDriveLetter(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

// filterFiles keeps the entries under dir (the directory itself included).
func filterFiles(files []api.VolumeFile, dir string) []api.VolumeFile {
	dir = strings.Trim(dir, "/")
	if dir == "" {
		return files
	}
	out := make([]api.VolumeFile, 0, len(files))
	for _, f := range files {
		if f.Path == dir || strings.HasPrefix(f.Path, dir+"/") {
			out = append(out, f)
		}
	}
	return out
}

func countUnder(files []api.VolumeFile, dir string) int {
	dir = strings.Trim(dir, "/")
	n := 0
	for _, f := range files {
		if strings.HasPrefix(f.Path, dir+"/") {
			n++
		}
	}
	return n
}

func filePathCell(f api.VolumeFile) string {
	if f.IsDir {
		return f.Path + "/"
	}
	return f.Path
}

func fileSizeCell(f api.VolumeFile) string {
	if f.IsDir {
		return "-"
	}
	if f.Size == 0 {
		return "0B"
	}
	return humanBytes(f.Size)
}

// A zero epoch means the helper could not stat the file, which is not "1970".
func fileAgeCell(f api.VolumeFile) string {
	if f.ModTime <= 0 {
		return "-"
	}
	age := ui.Age(time.Unix(f.ModTime, 0))
	if age != "just now" {
		age += " ago"
	}
	return age
}

func completeVolumeFiles(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) == 0 {
		return completeVolumes(nil, args, toComplete)
	}
	if len(args) > 1 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	ctx := context.Background()
	c, ws, id, err := volumeConn(ctx, args[0])
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	files, err := c.VolumeFiles(ctx, ws, id)
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var out []string
	for _, f := range files {
		if strings.HasPrefix(f.Path, toComplete) {
			out = append(out, f.Path)
		}
	}
	return out, cobra.ShellCompDirectiveNoFileComp
}
