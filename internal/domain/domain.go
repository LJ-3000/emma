// Package domain defines the core types and repository interface for the EMMA MockAPI service.
package domain

import (
	"context"
	"time"
)

// Route represents a mock route configuration.
type Route struct {
	ID                     string    `json:"id"`
	Method                 string    `json:"method"`
	Path                   string    `json:"path"`
	BodyMatcher            *string   `json:"body_matcher,omitempty"`
	BodyMatcherContentType *string   `json:"body_matcher_content_type,omitempty"`
	BodyHash               []byte    `json:"body_hash,omitempty"`
	Enabled                bool      `json:"enabled"`
	ResponseStatus         int       `json:"response_status"`
	ResponseHeaders        string    `json:"response_headers"`
	ResponseBody           string    `json:"response_body"`
	CreatedAt              time.Time `json:"created_at"`
	UpdatedAt              time.Time `json:"updated_at"`
}

// RouteInput represents the input for creating or updating a route.
type RouteInput struct {
	Method                 string         `json:"method"`
	Path                   string         `json:"path"`
	BodyMatcher            *string        `json:"body_matcher,omitempty"`
	BodyMatcherContentType *string        `json:"body_matcher_content_type,omitempty"`
	Enabled                *bool          `json:"enabled,omitempty"`
	Response               ResponseInput  `json:"response"`
}

// ResponseInput represents the response configuration for a route.
type ResponseInput struct {
	Status  int    `json:"status"`
	Headers string `json:"headers"`
	Body    string `json:"body"`
}

// RequestLog represents a logged request.
type RequestLog struct {
	ID             string    `json:"id"`
	Timestamp      time.Time `json:"timestamp"`
	Method         string    `json:"method"`
	Path           string    `json:"path"`
	QueryString    string    `json:"query_string"`
	OriginalURI    string    `json:"original_uri"`
	MatchedRouteID *string   `json:"matched_route_id,omitempty"`
	ResponseStatus int       `json:"response_status"`
	BodyMatchType  string    `json:"body_match_type"`
	RequestHeaders *string   `json:"request_headers,omitempty"`
	RequestBody    *string   `json:"request_body,omitempty"`
	BodyTruncated  bool      `json:"body_truncated"`
}

// LogFilter specifies filtering criteria for request logs.
type LogFilter struct {
	Method         *string
	PathPrefix     *string
	MatchedRouteID *string
	Status         *int
	Since          *time.Time
	Until          *time.Time
	Limit          int
	Offset         int
}

// RouteFilter specifies filtering criteria for routes.
type RouteFilter struct {
	Enabled *bool
	Method  *string
	Path    *string
	Limit   int
	Offset  int
}

// RouteRepository defines the storage interface for mock routes and request logs.
type RouteRepository interface {
	// CreateRoute inserts a new route. Returns the created route.
	CreateRoute(ctx context.Context, route *Route) (*Route, error)

	// GetRoute retrieves a route by ID.
	GetRoute(ctx context.Context, id string) (*Route, error)

	// ListRoutes lists routes with optional filtering.
	ListRoutes(ctx context.Context, filter RouteFilter) ([]Route, error)

	// UpdateRoute updates an existing route by ID. Returns the updated route.
	UpdateRoute(ctx context.Context, id string, route *Route) (*Route, error)

	// DeleteRoute hard-deletes a route by ID.
	DeleteRoute(ctx context.Context, id string) error

	// FindRouteByKey finds an enabled route by (method, path, body_hash).
	// If bodyHash is nil, finds the catch-all route.
	FindRouteByKey(ctx context.Context, method, path string, bodyHash []byte) (*Route, error)

	// FindDisabledRouteByKey finds a disabled route by (method, path, body_hash).
	FindDisabledRouteByKey(ctx context.Context, method, path string, bodyHash []byte) (*Route, error)

	// CreateRequestLog inserts a request log entry.
	CreateRequestLog(ctx context.Context, log *RequestLog) error

	// ListRequestLogs lists request logs with filtering.
	ListRequestLogs(ctx context.Context, filter LogFilter) ([]RequestLog, error)

	// GetRequestLog retrieves a request log by ID.
	GetRequestLog(ctx context.Context, id string) (*RequestLog, error)

	// BeginTx starts a transaction and returns a transactional repository.
	BeginTx(ctx context.Context) (TxRouteRepository, error)
}

// TxRouteRepository is a RouteRepository that operates within a transaction.
type TxRouteRepository interface {
	RouteRepository
	Commit() error
	Rollback() error
}
