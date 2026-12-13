// SPDX-License-Identifier: Elastic-2.0
package httpapi

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tendstead/lookout/internal/transfer"
)

func TestTransferRoutesRequireOptInAndTokenInReadOnlyMode(t *testing.T) {
	const token = "fixture-token-for-tests-only"
	service := transfer.New(t.Context(), transfer.Config{
		Token:   token,
		Sources: []transfer.Source{{ID: "source", Name: "Source", Kind: "jellyfin"}},
	})
	for _, test := range []struct {
		method, path, bearer, origin, body string
		enabled                            bool
		code                               int
	}{
		{method: "GET", path: transferPath, code: 404},
		{method: "GET", path: transferPath, enabled: true, code: 401},
		{method: "GET", path: transferPath, bearer: token, enabled: true, code: 200},
		{method: "GET", path: transferPath + "/files?source=unknown", bearer: token, enabled: true, code: 400},
		{method: "GET", path: transferPath + "/status", bearer: "incorrect", enabled: true, code: 401},
		{method: "POST", path: transferPath, bearer: token, origin: "https://another.example", body: "{}", enabled: true, code: 403},
		{method: "POST", path: transferPath, bearer: token, body: `{"url":"https://unexpected.example"}`, enabled: true, code: 400},
		{method: "POST", path: "/api/v1/sources", bearer: token, body: "{}", enabled: true, code: 405},
	} {
		opts := []Option{WithReadOnly()}
		if test.enabled {
			opts = append(opts, WithTransfers(service))
		}
		handler := NewHandler(func(context.Context) error { return nil }, nil, opts...)
		req := httptest.NewRequest(test.method, "https://lookout.example"+test.path, strings.NewReader(test.body))
		req.Header.Set("Content-Type", "application/json")
		if test.origin != "" {
			req.Header.Set("Origin", test.origin)
		}
		if test.bearer != "" {
			req.Header.Set("Authorization", "Bearer "+test.bearer)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		if response.Code != test.code || strings.Contains(response.Body.String(), token) {
			t.Errorf("%s %s with feature enabled=%t: got %d %q, want %d", test.method, test.path, test.enabled, response.Code, response.Body, test.code)
		}
	}
}
