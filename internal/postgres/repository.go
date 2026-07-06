// Package postgres implements the RouteRepository interface backed by PostgreSQL.
package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/LJ-3000/emma/internal/domain"
	_ "github.com/lib/pq"
)

// Repository implements domain.RouteRepository using PostgreSQL.
type Repository struct {
	db *sql.DB
}

// New creates a new Postgres-backed repository.
func New(databaseURL string) (*Repository, error) {
	db, err := sql.Open("postgres", databaseURL)
	if err != nil {
		return nil, fmt.Errorf("opening database: %w", err)
	}
	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("connecting to database: %w", err)
	}
	return &Repository{db: db}, nil
}

// Close closes the database connection.
func (r *Repository) Close() error {
	return r.db.Close()
}

func (r *Repository) CreateRoute(ctx context.Context, route *domain.Route) (*domain.Route, error) {
	return createRoute(ctx, r.db, route)
}

func (r *Repository) GetRoute(ctx context.Context, id string) (*domain.Route, error) {
	return getRoute(ctx, r.db, id)
}

func (r *Repository) ListRoutes(ctx context.Context, filter domain.RouteFilter) ([]domain.Route, error) {
	return listRoutes(ctx, r.db, filter)
}

func (r *Repository) UpdateRoute(ctx context.Context, id string, route *domain.Route) (*domain.Route, error) {
	return updateRoute(ctx, r.db, id, route)
}

func (r *Repository) DeleteRoute(ctx context.Context, id string) error {
	return deleteRoute(ctx, r.db, id)
}

func (r *Repository) FindRouteByKey(ctx context.Context, method, path string, bodyHash []byte) (*domain.Route, error) {
	return findRouteByKey(ctx, r.db, method, path, bodyHash)
}

func (r *Repository) FindDisabledRouteByKey(ctx context.Context, method, path string, bodyHash []byte) (*domain.Route, error) {
	return findDisabledRouteByKey(ctx, r.db, method, path, bodyHash)
}

func (r *Repository) CreateRequestLog(ctx context.Context, log *domain.RequestLog) error {
	return createRequestLog(ctx, r.db, log)
}

func (r *Repository) ListRequestLogs(ctx context.Context, filter domain.LogFilter) ([]domain.RequestLog, error) {
	return listRequestLogs(ctx, r.db, filter)
}

func (r *Repository) GetRequestLog(ctx context.Context, id string) (*domain.RequestLog, error) {
	return getRequestLog(ctx, r.db, id)
}

func (r *Repository) BeginTx(ctx context.Context) (domain.TxRouteRepository, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("beginning transaction: %w", err)
	}
	return &txRepository{tx: tx}, nil
}

// queryable abstracts *sql.DB and *sql.Tx.
type queryable interface {
	QueryContext(ctx context.Context, query string, args ...interface{}) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...interface{}) *sql.Row
	ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error)
}

// txRepository implements domain.TxRouteRepository.
type txRepository struct {
	tx *sql.Tx
}

func (t *txRepository) CreateRoute(ctx context.Context, route *domain.Route) (*domain.Route, error) {
	return createRoute(ctx, t.tx, route)
}

func (t *txRepository) GetRoute(ctx context.Context, id string) (*domain.Route, error) {
	return getRoute(ctx, t.tx, id)
}

func (t *txRepository) ListRoutes(ctx context.Context, filter domain.RouteFilter) ([]domain.Route, error) {
	return listRoutes(ctx, t.tx, filter)
}

func (t *txRepository) UpdateRoute(ctx context.Context, id string, route *domain.Route) (*domain.Route, error) {
	return updateRoute(ctx, t.tx, id, route)
}

func (t *txRepository) DeleteRoute(ctx context.Context, id string) error {
	return deleteRoute(ctx, t.tx, id)
}

func (t *txRepository) FindRouteByKey(ctx context.Context, method, path string, bodyHash []byte) (*domain.Route, error) {
	return findRouteByKey(ctx, t.tx, method, path, bodyHash)
}

func (t *txRepository) FindDisabledRouteByKey(ctx context.Context, method, path string, bodyHash []byte) (*domain.Route, error) {
	return findDisabledRouteByKey(ctx, t.tx, method, path, bodyHash)
}

func (t *txRepository) CreateRequestLog(ctx context.Context, log *domain.RequestLog) error {
	return createRequestLog(ctx, t.tx, log)
}

func (t *txRepository) ListRequestLogs(ctx context.Context, filter domain.LogFilter) ([]domain.RequestLog, error) {
	return listRequestLogs(ctx, t.tx, filter)
}

func (t *txRepository) GetRequestLog(ctx context.Context, id string) (*domain.RequestLog, error) {
	return getRequestLog(ctx, t.tx, id)
}

func (t *txRepository) BeginTx(ctx context.Context) (domain.TxRouteRepository, error) {
	return nil, fmt.Errorf("nested transactions not supported")
}

func (t *txRepository) Commit() error   { return t.tx.Commit() }
func (t *txRepository) Rollback() error { return t.tx.Rollback() }

// --- Shared query implementations ---

const routeColumns = `id, method, path, body_matcher, body_matcher_content_type, body_hash,
	enabled, response_status, response_headers, response_body, created_at, updated_at`

func scanRoute(row interface{ Scan(dest ...interface{}) error }) (*domain.Route, error) {
	var r domain.Route
	err := row.Scan(
		&r.ID, &r.Method, &r.Path, &r.BodyMatcher, &r.BodyMatcherContentType,
		&r.BodyHash, &r.Enabled, &r.ResponseStatus, &r.ResponseHeaders,
		&r.ResponseBody, &r.CreatedAt, &r.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func createRoute(ctx context.Context, q queryable, route *domain.Route) (*domain.Route, error) {
	now := time.Now().UTC()
	row := q.QueryRowContext(ctx, `
		INSERT INTO mock_routes (method, path, body_matcher, body_matcher_content_type, body_hash,
			enabled, response_status, response_headers, response_body, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING `+routeColumns,
		route.Method, route.Path, route.BodyMatcher, route.BodyMatcherContentType,
		route.BodyHash, route.Enabled, route.ResponseStatus, route.ResponseHeaders,
		route.ResponseBody, now, now,
	)
	return scanRoute(row)
}

func getRoute(ctx context.Context, q queryable, id string) (*domain.Route, error) {
	row := q.QueryRowContext(ctx, `SELECT `+routeColumns+` FROM mock_routes WHERE id = $1`, id)
	r, err := scanRoute(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return r, err
}

func listRoutes(ctx context.Context, q queryable, filter domain.RouteFilter) ([]domain.Route, error) {
	var where []string
	var args []interface{}
	argN := 1

	if filter.Enabled != nil {
		where = append(where, fmt.Sprintf("enabled = $%d", argN))
		args = append(args, *filter.Enabled)
		argN++
	}
	if filter.Method != nil {
		where = append(where, fmt.Sprintf("method = $%d", argN))
		args = append(args, *filter.Method)
		argN++
	}
	if filter.Path != nil {
		where = append(where, fmt.Sprintf("path = $%d", argN))
		args = append(args, *filter.Path)
		argN++
	}

	query := "SELECT " + routeColumns + " FROM mock_routes"
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY created_at DESC"

	limit := filter.Limit
	if limit <= 0 {
		limit = 100
	}
	query += fmt.Sprintf(" LIMIT $%d OFFSET $%d", argN, argN+1)
	args = append(args, limit, filter.Offset)

	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("listing routes: %w", err)
	}
	defer rows.Close()

	var routes []domain.Route
	for rows.Next() {
		r, err := scanRoute(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning route: %w", err)
		}
		routes = append(routes, *r)
	}
	return routes, rows.Err()
}

func updateRoute(ctx context.Context, q queryable, id string, route *domain.Route) (*domain.Route, error) {
	now := time.Now().UTC()
	row := q.QueryRowContext(ctx, `
		UPDATE mock_routes SET
			method = $2, path = $3, body_matcher = $4, body_matcher_content_type = $5,
			body_hash = $6, enabled = $7, response_status = $8, response_headers = $9,
			response_body = $10, updated_at = $11
		WHERE id = $1
		RETURNING `+routeColumns,
		id, route.Method, route.Path, route.BodyMatcher, route.BodyMatcherContentType,
		route.BodyHash, route.Enabled, route.ResponseStatus, route.ResponseHeaders,
		route.ResponseBody, now,
	)
	r, err := scanRoute(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return r, err
}

func deleteRoute(ctx context.Context, q queryable, id string) error {
	result, err := q.ExecContext(ctx, `DELETE FROM mock_routes WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("deleting route: %w", err)
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func findRouteByKey(ctx context.Context, q queryable, method, path string, bodyHash []byte) (*domain.Route, error) {
	var row *sql.Row
	if bodyHash != nil {
		row = q.QueryRowContext(ctx, `
			SELECT `+routeColumns+` FROM mock_routes
			WHERE method = $1 AND path = $2 AND body_hash = $3 AND enabled = true`,
			method, path, bodyHash)
	} else {
		row = q.QueryRowContext(ctx, `
			SELECT `+routeColumns+` FROM mock_routes
			WHERE method = $1 AND path = $2 AND body_hash IS NULL AND enabled = true`,
			method, path)
	}
	r, err := scanRoute(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return r, err
}

func findDisabledRouteByKey(ctx context.Context, q queryable, method, path string, bodyHash []byte) (*domain.Route, error) {
	var row *sql.Row
	if bodyHash != nil {
		row = q.QueryRowContext(ctx, `
			SELECT `+routeColumns+` FROM mock_routes
			WHERE method = $1 AND path = $2 AND body_hash = $3 AND enabled = false
			ORDER BY updated_at DESC LIMIT 1`,
			method, path, bodyHash)
	} else {
		row = q.QueryRowContext(ctx, `
			SELECT `+routeColumns+` FROM mock_routes
			WHERE method = $1 AND path = $2 AND body_hash IS NULL AND enabled = false
			ORDER BY updated_at DESC LIMIT 1`,
			method, path)
	}
	r, err := scanRoute(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return r, err
}

func createRequestLog(ctx context.Context, q queryable, log *domain.RequestLog) error {
	_, err := q.ExecContext(ctx, `
		INSERT INTO request_logs (timestamp, method, path, query_string, original_uri,
			matched_route_id, response_status, body_match_type, request_headers,
			request_body, body_truncated)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		log.Timestamp, log.Method, log.Path, log.QueryString, log.OriginalURI,
		log.MatchedRouteID, log.ResponseStatus, log.BodyMatchType, log.RequestHeaders,
		log.RequestBody, log.BodyTruncated,
	)
	return err
}

func listRequestLogs(ctx context.Context, q queryable, filter domain.LogFilter) ([]domain.RequestLog, error) {
	var where []string
	var args []interface{}
	argN := 1

	if filter.Method != nil {
		where = append(where, fmt.Sprintf("method = $%d", argN))
		args = append(args, *filter.Method)
		argN++
	}
	if filter.PathPrefix != nil {
		where = append(where, fmt.Sprintf("path LIKE $%d", argN))
		args = append(args, *filter.PathPrefix+"%")
		argN++
	}
	if filter.MatchedRouteID != nil {
		where = append(where, fmt.Sprintf("matched_route_id = $%d", argN))
		args = append(args, *filter.MatchedRouteID)
		argN++
	}
	if filter.Status != nil {
		where = append(where, fmt.Sprintf("response_status = $%d", argN))
		args = append(args, *filter.Status)
		argN++
	}
	if filter.Since != nil {
		where = append(where, fmt.Sprintf("timestamp >= $%d", argN))
		args = append(args, *filter.Since)
		argN++
	}
	if filter.Until != nil {
		where = append(where, fmt.Sprintf("timestamp <= $%d", argN))
		args = append(args, *filter.Until)
		argN++
	}

	query := `SELECT id, timestamp, method, path, query_string, original_uri,
		matched_route_id, response_status, body_match_type, request_headers,
		request_body, body_truncated FROM request_logs`
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY timestamp DESC"

	limit := filter.Limit
	if limit <= 0 {
		limit = 100
	}
	query += fmt.Sprintf(" LIMIT $%d OFFSET $%d", argN, argN+1)
	args = append(args, limit, filter.Offset)

	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("listing request logs: %w", err)
	}
	defer rows.Close()

	var logs []domain.RequestLog
	for rows.Next() {
		var l domain.RequestLog
		err := rows.Scan(
			&l.ID, &l.Timestamp, &l.Method, &l.Path, &l.QueryString, &l.OriginalURI,
			&l.MatchedRouteID, &l.ResponseStatus, &l.BodyMatchType, &l.RequestHeaders,
			&l.RequestBody, &l.BodyTruncated,
		)
		if err != nil {
			return nil, fmt.Errorf("scanning request log: %w", err)
		}
		logs = append(logs, l)
	}
	return logs, rows.Err()
}

func getRequestLog(ctx context.Context, q queryable, id string) (*domain.RequestLog, error) {
	row := q.QueryRowContext(ctx, `
		SELECT id, timestamp, method, path, query_string, original_uri,
			matched_route_id, response_status, body_match_type, request_headers,
			request_body, body_truncated
		FROM request_logs WHERE id = $1`, id)

	var l domain.RequestLog
	err := row.Scan(
		&l.ID, &l.Timestamp, &l.Method, &l.Path, &l.QueryString, &l.OriginalURI,
		&l.MatchedRouteID, &l.ResponseStatus, &l.BodyMatchType, &l.RequestHeaders,
		&l.RequestBody, &l.BodyTruncated,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &l, nil
}
