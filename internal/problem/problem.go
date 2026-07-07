// Package problem provides RFC 7807 problem+json response helpers.
package problem

import (
	"encoding/json"
	"net/http"
)

// Problem represents an RFC 7807 problem+json response.
type Problem struct {
	Type               string `json:"type"`
	Title              string `json:"title"`
	Status             int    `json:"status"`
	Detail             string `json:"detail,omitempty"`
	ConflictingRouteID string `json:"conflicting_route_id,omitempty"`

	// Results is used for bulk/import error responses.
	Results []BulkResult `json:"results,omitempty"`
}

// BulkResult represents the outcome of a single item in a bulk operation.
type BulkResult struct {
	Index int      `json:"index"`
	Status int     `json:"status"`
	ID     string  `json:"id,omitempty"`
	Action string  `json:"action,omitempty"`
	ExistingID string `json:"existing_id,omitempty"`
	Error  *Problem `json:"error,omitempty"`
}

// Write writes a Problem as an HTTP response.
func Write(w http.ResponseWriter, p *Problem) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(p.Status)
	json.NewEncoder(w).Encode(p)
}

// New creates a new Problem.
func New(status int, title, detail string) *Problem {
	return &Problem{
		Type:   "about:blank",
		Title:  title,
		Status: status,
		Detail: detail,
	}
}

// BadRequest creates a 400 problem.
func BadRequest(detail string) *Problem {
	return New(http.StatusBadRequest, "Bad Request", detail)
}

// NotFound creates a 404 problem.
func NotFound(detail string) *Problem {
	return New(http.StatusNotFound, "Not Found", detail)
}

// Conflict creates a 409 problem with a conflicting route ID.
func Conflict(conflictingID string) *Problem {
	return &Problem{
		Type:               "about:blank",
		Title:              "Conflict",
		Status:             http.StatusConflict,
		Detail:             "An enabled route already exists for this method, path, and body matcher.",
		ConflictingRouteID: conflictingID,
	}
}

// InternalError creates a 500 problem.
func InternalError(detail string) *Problem {
	return New(http.StatusInternalServerError, "Internal Server Error", detail)
}
