// SPDX-License-Identifier: Elastic-2.0
package metadata

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
)

type DownloadableVideo struct {
	ID   string
	Name string
}

var jellyfinItemID = regexp.MustCompile(`^[a-fA-F0-9]{32}$|^[a-fA-F0-9]{8}(-[a-fA-F0-9]{4}){3}-[a-fA-F0-9]{12}$`)

func (p MediaServer) SearchVideos(ctx context.Context, term string) ([]DownloadableVideo, error) {
	if p.Kind != "jellyfin" {
		return nil, errors.New("Jellyfin connection required")
	}
	q := url.Values{
		"Recursive": {"true"}, "IncludeItemTypes": {"Movie,Episode,Video"},
		"Limit": {"100"}, "SortBy": {"SortName"}, "SearchTerm": {term},
	}
	var page jellyfinItemPage
	if err := readJSON(ctx, p.client(), p.BaseURL+"/Items?"+q.Encode(), p.headers(), &page); err != nil {
		return nil, errors.New("could not list Jellyfin videos")
	}
	result := make([]DownloadableVideo, 0, len(page.Items))
	for _, item := range page.Items {
		if jellyfinItemID.MatchString(item.ID) {
			name := item.Name
			if item.SeriesName != "" {
				name = item.SeriesName + " · " + name
				if item.Season != nil && item.Number != nil {
					name += fmt.Sprintf(" (S%02dE%02d)", *item.Season, *item.Number)
				}
			} else if item.Year != 0 {
				name += fmt.Sprintf(" (%d)", item.Year)
			}
			result = append(result, DownloadableVideo{ID: item.ID, Name: name})
		}
	}
	return result, nil
}

func (p MediaServer) DownloadVideo(ctx context.Context, id string) (io.ReadCloser, string, int64, error) {
	if !jellyfinItemID.MatchString(id) {
		return nil, "", 0, errors.New("invalid Jellyfin item ID")
	}
	client := *p.client()
	client.Timeout = 0 // The transfer context covers the complete stream, including large files.
	res, err := p.transferRequest(ctx, &client, http.MethodGet, "/Items/"+id+"/Download")
	if err != nil {
		return nil, "", 0, err
	}
	_, params, err := mime.ParseMediaType(res.Header.Get("Content-Disposition"))
	if err != nil || params["filename"] == "" || res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, "", 0, errors.New("Jellyfin did not provide an original video file")
	}
	return res.Body, params["filename"], res.ContentLength, nil
}

func (p MediaServer) ScanLibrary(ctx context.Context) error {
	res, err := p.transferRequest(ctx, p.client(), http.MethodPost, "/Library/Refresh")
	if err != nil {
		return err
	}
	return res.Body.Close()
}

func (p MediaServer) transferRequest(ctx context.Context, client *http.Client, method, endpoint string) (*http.Response, error) {
	if p.Kind != "jellyfin" {
		return nil, errors.New("Jellyfin connection required")
	}
	req, err := http.NewRequestWithContext(ctx, method, p.BaseURL+endpoint, nil)
	if err != nil {
		return nil, errors.New("invalid Jellyfin connection")
	}
	for key, value := range p.headers() {
		req.Header.Set(key, value)
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, errors.New("could not reach Jellyfin")
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		res.Body.Close()
		return nil, fmt.Errorf("Jellyfin returned HTTP %d", res.StatusCode)
	}
	return res, nil
}
