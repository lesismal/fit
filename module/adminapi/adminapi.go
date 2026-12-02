// Package adminapi is what the Admin API's endpoints share, the ones
// package admin serves and the ones a module's package adds with
// module.RegisterAdmin: answers in JSON, errors as {"error": "..."}, and
// request bodies read within the API's limit. It imports nothing of fit's,
// so that a module's package can use it without linking the Admin API.
package adminapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// ConsoleUserHeader names the console's user on a request the console
// sends to the Admin API for them.
const ConsoleUserHeader = "Fit-Console-User"

// ConsoleHostHeader carries the host the browser addressed the console at,
// on a request the console sends to the Admin API: the host of the URLs the
// media pages are handed.
const ConsoleHostHeader = "Fit-Console-Host"

// User is who asks: the console's user, or admin-api.
func User(r *http.Request) string {
	if u := r.Header.Get(ConsoleUserHeader); u != "" {
		return u
	}
	return "admin-api"
}

// ErrorBody is how an error is answered.
type ErrorBody struct {
	Error string `json:"error"`
}

// WriteError answers status with msg as the error.
func WriteError(w http.ResponseWriter, status int, msg string) {
	WriteJSON(w, status, ErrorBody{Error: msg})
}

// WriteJSON answers status with v as JSON, and a line break after it.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		status, data = http.StatusInternalServerError, []byte(`{"error":"encoding the answer failed"}`)
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)+1))
	w.WriteHeader(status)
	_, _ = w.Write(append(data, '\n'))
}

// ReadBody reads a request's body, which must be one of types and no larger
// than limit, max_config_bytes. It answers the request itself when it
// cannot.
func ReadBody(w http.ResponseWriter, r *http.Request, limit int64, types ...string) ([]byte, bool) {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || !slices.Contains(types, mt) {
		WriteError(w, http.StatusUnsupportedMediaType, "the body must be sent as "+strings.Join(types, " or "))
		return nil, false
	}
	if r.ContentLength > limit {
		WriteError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("the body is larger than max_config_bytes, %d", limit))
		return nil, false
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			WriteError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("the body is larger than max_config_bytes, %d", limit))
			return nil, false
		}
		WriteError(w, http.StatusBadRequest, "reading the body: "+err.Error())
		return nil, false
	}
	return data, true
}

// ReadJSON decodes the request's JSON body, no larger than limit, into v;
// an empty body leaves v as it is. It answers the request itself when it
// cannot.
func ReadJSON(w http.ResponseWriter, r *http.Request, limit int64, v any) bool {
	if r.ContentLength == 0 {
		return true
	}
	data, ok := ReadBody(w, r, limit, "application/json")
	if !ok {
		return false
	}
	if err := json.Unmarshal(data, v); err != nil {
		WriteError(w, http.StatusBadRequest, "the body: "+err.Error())
		return false
	}
	return true
}
