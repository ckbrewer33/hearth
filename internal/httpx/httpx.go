// Package httpx holds the small JSON helpers every API handler uses.
package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
)

// maxBody caps JSON request bodies. Hearth's requests are tiny; this stops a runaway client.
// (Photo uploads have their own, larger limit.)
const maxBody = 1 << 20 // 1 MiB

// JSON writes v as a JSON response with the given status.
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("write json response", "err", err)
	}
}

// Error writes {"error": msg} with the given status.
func Error(w http.ResponseWriter, status int, msg string) {
	JSON(w, status, map[string]string{"error": msg})
}

// InternalError logs err with the feature's name and sends the client a generic 500.
func InternalError(w http.ResponseWriter, feature string, err error) {
	slog.Error(feature, "err", err)
	Error(w, http.StatusInternalServerError, "something went wrong")
}

// Decode reads a JSON request body into dst. It rejects unknown fields and
// trailing data, so typos in a client show up as errors instead of being ignored.
// On failure it has already written a 400 response; the handler should just return.
func Decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		Error(w, http.StatusBadRequest, fmt.Sprintf("invalid JSON body: %v", err))
		return false
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		Error(w, http.StatusBadRequest, "invalid JSON body: expected a single JSON object")
		return false
	}
	return true
}

// PathID reads the positive integer path value {id}. On failure it has
// already written a 400 response; the handler should just return.
func PathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		Error(w, http.StatusBadRequest, "invalid id")
		return 0, false
	}
	return id, true
}
