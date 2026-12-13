// SPDX-License-Identifier: Elastic-2.0
package transfer

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/tendstead/lookout/internal/library"
	"github.com/tendstead/lookout/internal/metadata"
)

type Source struct {
	ID, Name, Kind, Root string
	SSH                  library.SSHConfig
	Media                metadata.MediaServer
}

type Destination struct {
	ID, Name, Root string
	SSH            *library.SSHConfig
	Media          *metadata.MediaServer
}

type Config struct {
	Token        string
	Sources      []Source
	Destinations []Destination
}

type Choice struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Kind          string `json:"kind"`
	ScanAvailable bool   `json:"scan_available,omitempty"`
}

type Entry struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Directory bool   `json:"directory,omitempty"`
}

type Request struct {
	Source      string `json:"source"`
	Item        string `json:"item"`
	Destination string `json:"destination"`
	Folder      string `json:"folder"`
	Scan        bool   `json:"scan"`
}

type Status struct {
	State  string `json:"state"`
	Name   string `json:"name,omitempty"`
	Bytes  int64  `json:"bytes,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
	Scan   string `json:"scan,omitempty"`
	Error  string `json:"error,omitempty"`
}

var ErrBusy = errors.New("a transfer is already running")
var ErrRequest = errors.New("select a valid source, video, and destination")

type Service struct {
	ctx    context.Context
	token  [sha256.Size]byte
	config Config
	mu     sync.Mutex
	status Status
}

func New(ctx context.Context, config Config) *Service {
	token := sha256.Sum256([]byte(config.Token))
	config.Token = ""
	return &Service{ctx: ctx, token: token, config: config, status: Status{State: "idle"}}
}

func (s *Service) Authorized(token string) bool {
	if token == "" {
		return false
	}
	digest := sha256.Sum256([]byte(token))
	return subtle.ConstantTimeCompare(digest[:], s.token[:]) == 1
}

func (s *Service) Choices() ([]Choice, []Choice) {
	sources := make([]Choice, 0, len(s.config.Sources))
	destinations := make([]Choice, 0, len(s.config.Destinations))
	for _, source := range s.config.Sources {
		sources = append(sources, Choice{ID: source.ID, Name: source.Name, Kind: source.Kind})
	}
	for _, destination := range s.config.Destinations {
		kind := "local"
		if destination.SSH != nil {
			kind = "sftp"
		}
		destinations = append(destinations, Choice{ID: destination.ID, Name: destination.Name, Kind: kind, ScanAvailable: destination.Media != nil})
	}
	return sources, destinations
}

func (s *Service) source(id string) (Source, bool) {
	for _, source := range s.config.Sources {
		if source.ID == id {
			return source, true
		}
	}
	return Source{}, false
}

func (s *Service) List(ctx context.Context, sourceID, folder, query string) ([]Entry, error) {
	source, ok := s.source(sourceID)
	if !ok || !validRelative(folder) || len(query) > 250 {
		return nil, ErrRequest
	}
	return source.list(ctx, folder, query)
}

func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

func (s *Service) Start(req Request) error {
	source, ok := s.source(req.Source)
	if !ok || req.Item == "" || !validRelative(req.Item) || !validRelative(req.Folder) {
		return ErrRequest
	}
	var target Destination
	for _, destination := range s.config.Destinations {
		if destination.ID == req.Destination {
			target = destination
			break
		}
	}
	if target.ID == "" || (req.Scan && target.Media == nil) {
		return ErrRequest
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.status.State == "copying" {
		return ErrBusy
	}
	s.status = Status{State: "copying"}
	go s.run(source, target, req)
	return nil
}

func (s *Service) run(source Source, target Destination, req Request) {
	ctx, cancel := context.WithTimeout(s.ctx, 8*time.Hour)
	defer cancel()

	status, err := copyVideo(ctx, source, target, req)
	if err != nil {
		status = Status{State: "failed", Error: err.Error()}
	}
	s.mu.Lock()
	s.status = status
	s.mu.Unlock()
}

func copyVideo(ctx context.Context, source Source, target Destination, req Request) (Status, error) {
	reader, name, size, closeConnection, err := source.open(ctx, req.Item)
	if err != nil {
		return Status{}, err
	}
	defer closeConnection()
	defer reader.Close()
	if !mediaName(name) {
		return Status{}, errors.New("the source did not return a supported video filename")
	}

	destination, err := target.open(ctx, req.Folder)
	if err != nil {
		return Status{}, err
	}
	defer destination.close()
	if _, err := destination.stat(name); err == nil {
		return Status{}, errors.New("a destination file with this name already exists")
	} else if !errors.Is(err, os.ErrNotExist) {
		return Status{}, errors.New("could not check the destination file")
	}
	var nonce [16]byte
	rand.Read(nonce[:])
	temp := ".lookout-" + hex.EncodeToString(nonce[:]) + ".partial"
	file, err := destination.create(temp)
	if err != nil {
		return Status{}, errors.New("could not create a staging file in the destination")
	}
	defer destination.remove(temp)
	digest := sha256.New()
	count, copyErr := io.Copy(io.MultiWriter(file, digest), reader)
	if err := errors.Join(copyErr, file.Close(), ctx.Err()); err != nil {
		return Status{}, errors.New("copy interrupted before publication")
	}
	if count == 0 || (size >= 0 && count != size) {
		return Status{}, errors.New("the copied byte count did not match the source")
	}
	info, err := destination.stat(temp)
	if err != nil || info.Size() != count {
		return Status{}, errors.New("the staged file size could not be verified")
	}
	if err := destination.publish(temp, name); err != nil {
		if _, exists := destination.stat(name); exists == nil {
			return Status{}, errors.New("a destination file with this name already exists")
		}
		return Status{}, errors.New("could not publish the file without replacing an existing entry; the destination must support hard links")
	}
	status := Status{State: "copied", Name: name, Bytes: count, SHA256: hex.EncodeToString(digest.Sum(nil))}
	if req.Scan {
		scan, cancel := context.WithTimeout(ctx, 25*time.Second)
		defer cancel()
		status.Scan = "requested"
		if err := target.Media.ScanLibrary(scan); err != nil {
			status.Scan = "failed"
		}
	}
	return status, nil
}

func validRelative(value string) bool {
	if len(value) > 4096 || strings.ContainsAny(value, "\\\x00\r\n") {
		return false
	}
	if value == "" {
		return true
	}
	for _, part := range strings.Split(value, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

func mediaName(name string) bool {
	if name == "" || strings.Contains(name, "/") || strings.HasPrefix(name, ".") || !validRelative(name) {
		return false
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".mkv", ".mp4", ".m4v", ".avi", ".mov", ".webm", ".mpeg", ".mpg", ".ts", ".wmv":
		return true
	}
	return false
}

func limitedError(action string, err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("%s timed out or was interrupted", action)
	}
	return fmt.Errorf("could not %s", action)
}
