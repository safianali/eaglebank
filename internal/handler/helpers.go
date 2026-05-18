package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"sort"
	"strings"

	"github.com/eaglebank/internal/model"
)

const maxBodySize = 1 << 20

var errRequestBodyTooLarge = errors.New("request body too large")
var errUnsupportedMediaType = errors.New("unsupported media type")

type nullFieldError struct {
	field string
}

func (e nullFieldError) Error() string {
	return "null is not allowed for " + e.field
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(model.ErrorResponse{Message: message})
}

func writeBadRequest(w http.ResponseWriter, message string, details []model.BadRequestDetail) {
	if details == nil {
		details = []model.BadRequestDetail{}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	json.NewEncoder(w).Encode(model.BadRequestErrorResponse{
		Message: message,
		Details: details,
	})
}

func writeDecodeError(w http.ResponseWriter, err error) {
	if errors.Is(err, errRequestBodyTooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, "Request body too large")
		return
	}
	if errors.Is(err, errUnsupportedMediaType) {
		writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}
	var nullErr nullFieldError
	if errors.As(err, &nullErr) {
		writeBadRequest(w, "Invalid details supplied", []model.BadRequestDetail{
			{Field: nullErr.field, Message: "null is not allowed", Type: "nullable"},
		})
		return
	}
	writeBadRequest(w, "Invalid request body", nil)
}

// decodeJSON enforces the API's strict request-body contract in one place:
// JSON content type, a bounded body, no unknown fields, no trailing values, and
// no explicit nulls for non-nullable OpenAPI fields.
func decodeJSON(w http.ResponseWriter, r *http.Request, v interface{}) error {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || !strings.EqualFold(mediaType, "application/json") {
		return errUnsupportedMediaType
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxBodySize)
	data, err := io.ReadAll(r.Body)
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			return errRequestBodyTooLarge
		}
		return err
	}

	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			return errRequestBodyTooLarge
		}
		return err
	}

	if err := dec.Decode(&struct{}{}); err != io.EOF {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			return errRequestBodyTooLarge
		}
		return errors.New("request body must contain a single JSON value")
	}

	var raw interface{}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	// The second pass is small because the body is capped at 1 MiB, and it lets
	// pointer fields distinguish "omitted" from explicit JSON null consistently.
	if field, ok := findNullField(raw, ""); ok {
		return nullFieldError{field: field}
	}

	return nil
}

func findNullField(v interface{}, path string) (string, bool) {
	switch x := v.(type) {
	case nil:
		if path == "" {
			path = "body"
		}
		return path, true
	case map[string]interface{}:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fieldPath := k
			if path != "" {
				fieldPath = path + "." + k
			}
			if field, ok := findNullField(x[k], fieldPath); ok {
				return field, true
			}
		}
	case []interface{}:
		for i, item := range x {
			fieldPath := fmt.Sprintf("%s[%d]", path, i)
			if path == "" {
				fieldPath = fmt.Sprintf("body[%d]", i)
			}
			if field, ok := findNullField(item, fieldPath); ok {
				return field, true
			}
		}
	}
	return "", false
}
