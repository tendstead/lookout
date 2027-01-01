// SPDX-License-Identifier: Elastic-2.0
package transfer

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tendstead/lookout/internal/metadata"
)

func TestJellyfinTransferPublishesCompleteFileWithoutReplacement(t *testing.T) {
	content := "original video bytes"
	scans := make(chan struct{}, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/Items/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/Download":
			w.Header().Set("Content-Disposition", `attachment; filename="test video.mp4"`)
			fmt.Fprint(w, content)
		case "/Library/Refresh":
			scans <- struct{}{}
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	jellyfin := metadata.MediaServer{Kind: "jellyfin", BaseURL: upstream.URL, Token: "fixture"}
	source := Source{Kind: "jellyfin", Media: jellyfin}
	root := t.TempDir()
	dest := Destination{Root: root, Media: &jellyfin}
	req := Request{Item: strings.Repeat("a", 32), Scan: true}
	result, err := copyVideo(t.Context(), source, dest, req)
	if err != nil {
		t.Fatal(err)
	}
	if result.State != "copied" || result.Name != "test video.mp4" || result.Bytes != int64(len(content)) ||
		result.SHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(content))) || result.Scan != "requested" {
		t.Fatalf("unexpected result: %#v", result)
	}
	select {
	case <-scans:
	default:
		t.Fatal("no scan requested")
	}
	if err := os.WriteFile(filepath.Join(root, result.Name), []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := copyVideo(t.Context(), source, dest, req); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("overwriting should be refused: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(root, result.Name))
	if err != nil || string(data) != "existing" {
		t.Fatalf("existing file changed: %q, %v", data, err)
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 1 {
		t.Fatalf("unexpected staging files: %v, %v", entries, err)
	}
}

func TestInterruptedTransferLeavesNoPublishedFile(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="test.mp4"`)
		w.Header().Set("Content-Length", "100")
		fmt.Fprint(w, "truncated")
	}))
	defer upstream.Close()
	source := Source{Kind: "jellyfin", Media: metadata.MediaServer{Kind: "jellyfin", BaseURL: upstream.URL, Token: "fixture"}}
	root := t.TempDir()
	_, err := copyVideo(t.Context(), source, Destination{Root: root}, Request{Item: strings.Repeat("a", 32)})
	if err == nil {
		t.Fatal("truncated source was accepted")
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 0 {
		t.Fatalf("copy left files behind: %v, %v", entries, err)
	}
}

func TestServiceRejectsEscapingPathsAndConcurrentCopies(t *testing.T) {
	ready := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(ready)
		<-r.Context().Done()
	}))
	defer upstream.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	home := t.TempDir()
	if err := os.Symlink(t.TempDir(), filepath.Join(home, "outside")); err != nil {
		t.Fatal(err)
	}
	if _, err := (Destination{Root: home}).openLocal("outside"); err == nil {
		t.Fatal("symlink escaped the destination root")
	}
	service := New(ctx, Config{
		Sources:      []Source{{ID: "source", Kind: "jellyfin", Media: metadata.MediaServer{Kind: "jellyfin", BaseURL: upstream.URL, Token: "fixture"}}},
		Destinations: []Destination{{ID: "home", Root: home}},
	})
	req := Request{Source: "source", Destination: "home", Item: strings.Repeat("a", 32), Folder: "../outside"}
	if err := service.Start(req); err != ErrRequest {
		t.Fatalf("invalid folder accepted: %v", err)
	}
	req.Folder = ""
	if err := service.Start(req); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ready:
	case <-time.After(5 * time.Second):
		t.Fatal("copy never contacted source")
	}
	if err := service.Start(req); err != ErrBusy {
		t.Fatalf("concurrent copy accepted: %v", err)
	}
	cancel()
}
