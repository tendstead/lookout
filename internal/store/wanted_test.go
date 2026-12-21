package store

import (
	"context"
	"fmt"
	"github.com/tendstead/lookout/internal/library"
	"testing"
	"time"
)

func TestWantedBaselineServerArrivalAndStaleness(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	if e := s.Migrate(ctx); e != nil {
		t.Fatal(e)
	}
	identityFixture(t, s, "a", "Film", "tt1")
	w, e := s.AddWanted(ctx, Wanted{Name: "Film", Category: "movie", ProviderIDs: map[string]string{"imdb": "tt1"}})
	if e != nil {
		t.Fatal(e)
	}
	if e = s.RefreshWanted(ctx, true); e != nil {
		t.Fatal(e)
	}
	d, e := s.ClaimWantedNotification(ctx, time.Now())
	if e != nil || d != nil {
		t.Fatal("historical arrival", d, e)
	}
	identityFixture(t, s, "b", "Film", "tt1")
	if e = s.RefreshWanted(ctx, true); e != nil {
		t.Fatal(e)
	}
	d, e = s.ClaimWantedNotification(ctx, time.Now())
	if e != nil || d == nil || d.ServerName != "b" || d.Title != "Film" {
		t.Fatal(d, e)
	}
	if e = s.MarkWantedNotification(ctx, d.ID, true, time.Minute, time.Now()); e != nil {
		t.Fatal(e)
	}
	if e = s.RefreshWanted(ctx, true); e != nil {
		t.Fatal(e)
	}
	d, e = s.ClaimWantedNotification(ctx, time.Now())
	if e != nil || d != nil {
		t.Fatal("duplicate", d, e)
	}
	s.pool.Exec(ctx, `UPDATE library_sources SET last_success=now()-interval '2 days'`)
	items, e := s.ListWanted(ctx)
	if e != nil || len(items) != 1 || items[0].ID != w.ID || items[0].Status != "uncertain" {
		t.Fatal(items, e)
	}
}
func TestWantedAbsentAndEpisodeTargets(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	if e := s.Migrate(ctx); e != nil {
		t.Fatal(e)
	}
	s.EnsureSource(ctx, library.Root{ID: "shows", Path: "/shows", Category: "series"})
	scan, _ := s.StartScan(ctx, "shows")
	season, episode := 2, 3
	s.Observe(ctx, scan, library.FileObservation{SourceID: "shows", Group: "Show", RelativePath: "s2e3", Category: "series", Title: library.Metadata{Title: "Show", ProviderIDs: map[string]string{"tvdb": "5"}}, Season: season, Episodes: []int{episode}, Numbering: "season_episode"})
	s.FinishScan(ctx, scan, "shows", library.ScanStats{Media: 1}, nil)
	for _, n := range []int{3, 4} {
		v, e := s.AddWanted(ctx, Wanted{Name: "Show", Category: "series", ProviderIDs: map[string]string{"tvdb": "5"}, Season: &season, Episode: &n})
		if e != nil {
			t.Fatal(e)
		}
		_ = v
	}
	items, e := s.ListWanted(ctx)
	if e != nil {
		t.Fatal(e)
	}
	statuses := map[int]string{}
	for _, v := range items {
		statuses[*v.Episode] = v.Status
	}
	if statuses[3] != "available" || statuses[4] != "missing" {
		t.Fatal(items)
	}
}

func TestWantedEpisodeArrivalsAreCoalescedPerServer(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	if e := s.Migrate(ctx); e != nil {
		t.Fatal(e)
	}
	s.EnsureSource(ctx, library.Root{ID: "shows", Path: "/shows", Category: "series"})
	_, e := s.AddWanted(ctx, Wanted{Name: "Show", Category: "series", ProviderIDs: map[string]string{"tvdb": "5"}})
	if e != nil {
		t.Fatal(e)
	}
	scan, _ := s.StartScan(ctx, "shows")
	for _, ep := range []int{1, 2} {
		if e = s.Observe(ctx, scan, library.FileObservation{SourceID: "shows", Group: "Show", RelativePath: fmt.Sprint(ep), Category: "series", Title: library.Metadata{Title: "Show", ProviderIDs: map[string]string{"tvdb": "5"}}, Season: 1, Episodes: []int{ep}, Numbering: "season_episode"}); e != nil {
			t.Fatal(e)
		}
	}
	if e = s.FinishScan(ctx, scan, "shows", library.ScanStats{Media: 2}, nil); e != nil {
		t.Fatal(e)
	}
	if e = s.RefreshWanted(ctx, true); e != nil {
		t.Fatal(e)
	}
	d, e := s.ClaimWantedNotification(ctx, time.Now())
	if e != nil || d == nil || len(d.WantedIDs) != 2 {
		t.Fatal(d, e)
	}
	if e = s.MarkWantedNotification(ctx, d.ID, true, time.Minute, time.Now(), d.WantedIDs...); e != nil {
		t.Fatal(e)
	}
	d, e = s.ClaimWantedNotification(ctx, time.Now())
	if e != nil || d != nil {
		t.Fatal("arrival flood", d, e)
	}
}

func TestWantedDestination(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	identityFixture(t, s, "shared", "Film", "tt1")
	identityFixture(t, s, "home", "Other", "tt2")
	request := Wanted{Name: "Film", Category: "movie", ProviderIDs: map[string]string{"imdb": "tt1"}, DestinationServerID: "home"}
	first, err := s.AddWanted(ctx, request)
	if err != nil || first.Status != "missing" || len(first.Servers) != 2 || first.Servers[1].Status != "available" {
		t.Fatal(first, err)
	}
	again, err := s.AddWanted(ctx, request)
	if err != nil || first.ID != again.ID {
		t.Fatal(again, err)
	}
	check := func(status string, notify bool) {
		t.Helper()
		items, err := s.ListWanted(ctx)
		if err != nil || len(items) != 1 || items[0].DestinationServerID != "home" || items[0].Status != status {
			t.Fatal(items, err)
		}
		if err = s.RefreshWanted(ctx, true); err != nil {
			t.Fatal(err)
		}
		d, err := s.ClaimWantedNotification(ctx, time.Now())
		if err != nil || (d != nil) != notify || d != nil && d.ServerName != "home" {
			t.Fatal(d, err)
		}
	}
	check("missing", false)
	// A new third-party copy after the baseline must not enqueue a notification.
	identityFixture(t, s, "another", "Film", "tt1")
	check("missing", false)
	identityFixture(t, s, "home", "Film", "tt1")
	if _, err = s.pool.Exec(ctx, `UPDATE library_sources SET last_success=now()-interval '30 days' WHERE server_id='home'`); err != nil {
		t.Fatal(err)
	}
	check("uncertain", false)
	if _, err = s.pool.Exec(ctx, `UPDATE library_sources SET last_success=now(), status='error' WHERE server_id='home'`); err != nil {
		t.Fatal(err)
	}
	check("uncertain", false)
	if _, err = s.pool.Exec(ctx, `UPDATE library_sources SET status='ready' WHERE server_id='home'`); err != nil {
		t.Fatal(err)
	}
	check("available", true)
	request.DestinationServerID = ""
	all, err := s.AddWanted(ctx, request)
	if err != nil || all.ID == first.ID || all.Status != "available" {
		t.Fatal(all, err)
	}
}

func TestWantedDestinationNumberedEpisodes(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	observe := func(server string, episodes ...int) {
		t.Helper()
		if err := s.EnsureServer(ctx, server, server); err != nil {
			t.Fatal(err)
		}
		if err := s.EnsureSource(ctx, library.Root{ID: server, ServerID: server, Path: "/shows", Category: "series"}); err != nil {
			t.Fatal(err)
		}
		scan, err := s.StartScan(ctx, server)
		if err != nil {
			t.Fatal(err)
		}
		if err = s.Observe(ctx, scan, library.FileObservation{SourceID: server, RelativePath: "Show.mkv", Group: "Show", Category: "series", Title: library.Metadata{Title: "Show", ProviderIDs: map[string]string{"tvdb": "5"}}, Season: 1, Episodes: episodes, Numbering: "nfo"}); err != nil {
			t.Fatal(err)
		}
		if err = s.FinishScan(ctx, scan, server, library.ScanStats{Media: 1}, nil); err != nil {
			t.Fatal(err)
		}
	}
	observe("shared", 1, 2, 3)
	observe("home", 1)
	season := 1
	for _, episode := range []int{2, 3} {
		request := Wanted{Name: "Show", Category: "series", DestinationServerID: "home", Season: &season, Episode: &episode, ProviderIDs: map[string]string{"tvdb": "5"}}
		v, err := s.AddWanted(ctx, request)
		if err != nil || v.Status != "missing" || len(v.Servers) != 2 || v.Servers[1].Status != "available" {
			t.Fatal(v, err)
		}
	}
	observe("home", 1, 2)
	items, err := s.ListWanted(ctx)
	if err != nil || len(items) != 2 {
		t.Fatal(items, err)
	}
	for _, item := range items {
		if item.Status != map[int]string{2: "available", 3: "missing"}[*item.Episode] {
			t.Fatal(item)
		}
	}
}
