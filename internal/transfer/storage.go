// SPDX-License-Identifier: Elastic-2.0
package transfer

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/tendstead/lookout/internal/library"
)

func (source Source) list(ctx context.Context, folder, query string) ([]Entry, error) {
	result := make([]Entry, 0)
	if source.Kind == "jellyfin" {
		items, err := source.Media.SearchVideos(ctx, query)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			result = append(result, Entry{ID: item.ID, Name: item.Name})
		}
		return result, nil
	}
	remote, err := library.Connect(ctx, source.SSH)
	if err != nil {
		return nil, err
	}
	defer remote.Close()
	location, err := remotePath(ctx, remote, source.Root, folder)
	if err != nil {
		return nil, err
	}
	query = strings.ToLower(query)
	entries, err := remote.ReadDir(ctx, location)
	if err != nil {
		return nil, limitedError("list the SFTP folder", err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") || !validRelative(entry.Name()) || strings.Contains(entry.Name(), "/") {
			continue
		}
		if (entry.IsDir() || (entry.Mode().IsRegular() && mediaName(entry.Name()))) && strings.Contains(strings.ToLower(entry.Name()), query) {
			result = append(result, Entry{ID: path.Join(folder, entry.Name()), Name: entry.Name(), Directory: entry.IsDir()})
		}
	}
	slices.SortFunc(result, func(a, b Entry) int {
		if a.Directory != b.Directory {
			if a.Directory {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return result[:min(len(result), 300)], nil
}

func (source Source) open(ctx context.Context, id string) (io.ReadCloser, string, int64, func(), error) {
	if source.Kind == "jellyfin" {
		file, name, size, err := source.Media.DownloadVideo(ctx, id)
		return file, name, size, func() {}, err
	}
	remote, err := library.Connect(ctx, source.SSH)
	if err != nil {
		return nil, "", 0, nil, err
	}
	closeRemote := func() { remote.Close() }
	location, err := remotePath(ctx, remote, source.Root, id)
	if err != nil {
		closeRemote()
		return nil, "", 0, nil, err
	}
	info, err := remote.Lstat(ctx, location)
	if err != nil || !info.Mode().IsRegular() {
		closeRemote()
		return nil, "", 0, nil, errors.New("SFTP source is unavailable or is not a regular file")
	}
	file, err := remote.Open(ctx, location)
	if err != nil {
		closeRemote()
		return nil, "", 0, nil, limitedError("open the SFTP source file", err)
	}
	return file, path.Base(id), info.Size(), closeRemote, nil
}

// Resolve both paths on the SFTP host. Symlinks may resolve inside the root.
func remotePath(ctx context.Context, remote *library.SFTPReader, root, relative string) (string, error) {
	base, err := remote.RealPath(ctx, root)
	if err != nil {
		return "", limitedError("resolve the configured SFTP root", err)
	}
	location, err := remote.RealPath(ctx, path.Join(base, relative))
	if err != nil {
		return "", limitedError("resolve the requested SFTP path", err)
	}
	if !path.IsAbs(base) || !path.IsAbs(location) || (location != base && !strings.HasPrefix(location, strings.TrimRight(base, "/")+"/")) {
		return "", errors.New("the SFTP path is outside the configured root")
	}
	return location, nil
}

type folder struct {
	create  func(string) (io.WriteCloser, error)
	stat    func(string) (fs.FileInfo, error)
	publish func(string, string) error
	remove  func(string) error
	close   func()
}

type stagedFile struct{ *os.File }

func (f stagedFile) Close() error {
	return errors.Join(f.Sync(), f.File.Close())
}

func (target Destination) open(ctx context.Context, relative string) (folder, error) {
	if target.SSH == nil {
		return target.openLocal(relative)
	}
	remote, err := library.Connect(ctx, *target.SSH)
	if err != nil {
		return folder{}, err
	}
	directory, err := remotePath(ctx, remote, target.Root, relative)
	if err != nil {
		remote.Close()
		return folder{}, err
	}
	if !remote.SupportsTransferPublish() {
		remote.Close()
		return folder{}, errors.New("the SFTP destination does not support OpenSSH hard links for no-overwrite publication")
	}
	return folder{
		create: func(name string) (io.WriteCloser, error) {
			return remote.CreateTransferFile(path.Join(directory, name))
		},
		stat: func(name string) (fs.FileInfo, error) { return remote.Lstat(ctx, path.Join(directory, name)) },
		publish: func(staging, final string) error {
			return remote.PublishTransferFile(path.Join(directory, staging), path.Join(directory, final))
		},
		remove: func(name string) error { return remote.RemoveTransferFile(path.Join(directory, name)) },
		close:  func() { remote.Close() },
	}, nil
}

func (target Destination) openLocal(relative string) (folder, error) {
	root, err := os.OpenRoot(target.Root)
	if err != nil {
		return folder{}, limitedError("open the configured destination folder", err)
	}
	if relative != "" {
		sub, err := root.OpenRoot(relative)
		root.Close()
		if err != nil {
			return folder{}, limitedError("open the destination subfolder", err)
		}
		root = sub
	}
	return folder{
		create: func(name string) (io.WriteCloser, error) {
			file, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
			if err != nil {
				return nil, err
			}
			return stagedFile{file}, nil
		},
		stat: root.Lstat, publish: root.Link, remove: root.Remove, close: func() { root.Close() },
	}, nil
}
