// SPDX-License-Identifier: Elastic-2.0
package main

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/tendstead/lookout/internal/library"
	"github.com/tendstead/lookout/internal/metadata"
	"github.com/tendstead/lookout/internal/transfer"
)

type transferSettings struct {
	TokenFile    string `toml:"token_file"`
	Destinations []struct {
		ID       string `toml:"id"`
		Name     string `toml:"name"`
		Path     string `toml:"path"`
		SFTP     string `toml:"sftp_server"`
		Jellyfin string `toml:"jellyfin_server"`
	} `toml:"destinations"`
}

func (s fileSettings) loadTransfers(raw transferSettings, dir string) (*transfer.Config, error) {
	if raw.TokenFile == "" || len(raw.Destinations) == 0 {
		return nil, errors.New("transfers requires a token_file and at least one destination")
	}
	tokenBytes, err := os.ReadFile(configRelative(dir, raw.TokenFile))
	if err != nil {
		return nil, errors.New("could not read the transfers token file")
	}
	token := strings.TrimSpace(string(tokenBytes))
	clear(tokenBytes)
	if len(token) < 24 || len(token) > 128 || strings.ContainsFunc(token, unicode.IsSpace) {
		return nil, errors.New("the transfers token must be 24–128 characters without whitespace")
	}
	config := &transfer.Config{Token: token}
	jellyfin := make(map[string]metadata.MediaServer)
	for _, media := range s.connections {
		if media.Kind != "jellyfin" {
			continue
		}
		jellyfin[media.ServerID] = media
		config.Sources = append(config.Sources, transfer.Source{ID: media.ServerID, Name: s.servers[media.ServerID].Name, Kind: "jellyfin", Media: media})
	}
	sftp := make(map[string]library.SSHConfig)
	for _, server := range s.catalogue.Servers {
		if server.Type != "sftp" {
			continue
		}
		sftp[server.ID] = server.SSH
		for _, root := range server.Roots {
			config.Sources = append(config.Sources, transfer.Source{
				ID: server.ID + "/" + root.ID, Name: server.Name + " · " + root.Label,
				Kind: "sftp", Root: root.Path, SSH: server.SSH,
			})
		}
	}
	if len(config.Sources) == 0 {
		return nil, errors.New("transfers needs a configured Jellyfin or SFTP source")
	}

	ids := make(map[string]bool)
	for index, value := range raw.Destinations {
		id := strings.TrimSpace(value.ID)
		name := strings.TrimSpace(value.Name)
		if id == "" || len(id) > 100 || ids[id] || name == "" || len(name) > 100 {
			return nil, fmt.Errorf("transfer destination %d needs a unique id and a name", index+1)
		}
		ids[id] = true
		dest := transfer.Destination{ID: id, Name: name, Root: value.Path}
		if value.SFTP != "" {
			ssh, ok := sftp[value.SFTP]
			if !ok || !path.IsAbs(value.Path) || path.Clean(value.Path) != value.Path || value.Path == "/" {
				return nil, fmt.Errorf("transfer destination %d needs a configured SFTP server and a dedicated absolute path", index+1)
			}
			dest.SSH = &ssh
		} else if !filepath.IsAbs(value.Path) || filepath.Clean(value.Path) != value.Path || value.Path == string(filepath.Separator) {
			return nil, fmt.Errorf("transfer destination %d needs a dedicated absolute local path", index+1)
		}
		if value.Jellyfin != "" {
			media, ok := jellyfin[value.Jellyfin]
			if !ok {
				return nil, fmt.Errorf("transfer destination %d references an unknown Jellyfin server", index+1)
			}
			dest.Media = &media
		}
		config.Destinations = append(config.Destinations, dest)
	}
	return config, nil
}
