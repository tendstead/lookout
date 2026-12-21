package httpapi

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tendstead/lookout/internal/store"
)

type wantedFixture struct{ MultiServerStore }

func (wantedFixture) AddWanted(_ context.Context, v store.Wanted) (store.Wanted, error) {
	return v, nil
}

func TestWantedDestinationAPI(t *testing.T) {
	h := NewHandler(func(context.Context) error { return nil }, nil, WithMultiServer(wantedFixture{}), WithConfiguredSources(map[string]string{"home": "plex"}, nil))
	for id, code := range map[string]int{"home": 201, "unknown": 400} {
		body := `{"name":"Film","category":"movie","destination_server_id":"` + id + `"}`
		r := httptest.NewRequest("POST", "/api/v1/wanted", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != code || code == 201 && !strings.Contains(w.Body.String(), `"destination_server_id":"home"`) {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}

func (wantedFixture) ListWanted(context.Context) ([]store.Wanted, error) {
	return []store.Wanted{{Name: "Film", Category: "movie", DestinationServerID: "home", Status: "uncertain", Servers: []store.WantedServer{{ServerID: "home", Name: "Home Library", Status: "uncertain"}}}}, nil
}

func TestReadOnlyWantedDestination(t *testing.T) {
	h := NewHandler(func(context.Context) error { return nil }, nil, WithMultiServer(wantedFixture{}), WithReadOnly())
	post := httptest.NewRequest("POST", "/api/v1/wanted", strings.NewReader(`{"name":"Film","category":"movie","destination_server_id":"home"}`))
	post.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, post)
	if w.Code != 405 || !strings.Contains(w.Body.String(), "read_only") {
		t.Fatal(w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/wanted", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"destination_server_id":"home"`) || !strings.Contains(w.Body.String(), `"name":"Home Library"`) {
		t.Fatal(w.Code, w.Body.String())
	}
}
