// SPDX-License-Identifier: Elastic-2.0
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/tendstead/lookout/internal/transfer"
)

const transferPath = "/api/v1/transfers"

func WithTransfers(service *transfer.Service) Option {
	return func(o *apiOptions) { o.transfers = service }
}

func (o apiOptions) serveTransfers(w http.ResponseWriter, r *http.Request) bool {
	path := r.URL.Path
	if path != transferPath && path != transferPath+"/files" && path != transferPath+"/status" {
		return false
	}
	if o.transfers == nil {
		apiError(w, http.StatusNotFound, "not_found", "Not found")
		return true
	}
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || !o.transfers.Authorized(token) {
		apiError(w, http.StatusUnauthorized, "transfer_token", "Enter the transfer access token")
		return true
	}
	switch path {
	case transferPath + "/status":
		if readMethod(w, r) {
			jsonResponse(w, http.StatusOK, o.transfers.Status())
		}
	case transferPath + "/files":
		if !readMethod(w, r) {
			break
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		query := r.URL.Query()
		items, err := o.transfers.List(ctx, query.Get("source"), query.Get("folder"), query.Get("q"))
		if err != nil {
			apiError(w, http.StatusBadRequest, "transfer_source", err.Error())
			break
		}
		jsonResponse(w, http.StatusOK, map[string]any{"items": items})
	case transferPath:
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			sources, destinations := o.transfers.Choices()
			jsonResponse(w, http.StatusOK, map[string]any{"sources": sources, "destinations": destinations})
			break
		}
		if !writeRequest(w, r) {
			break
		}
		var request transfer.Request
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&request); err != nil || decoder.Decode(new(any)) != io.EOF {
			apiError(w, http.StatusBadRequest, "invalid_transfer", "Invalid transfer request")
			break
		}
		if err := o.transfers.Start(request); err != nil {
			code := http.StatusBadRequest
			if errors.Is(err, transfer.ErrBusy) {
				code = http.StatusConflict
			}
			apiError(w, code, "transfer_request", err.Error())
			break
		}
		jsonResponse(w, http.StatusAccepted, map[string]string{"state": "copying"})
	}
	return true
}
