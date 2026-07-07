// Package postgres implements the RouteRepository interface backed by PostgreSQL.
package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/LJ-3000/emma/internal/domain"
	_ "github.com/lib/pq"
)

// Repository implements domain.RouteRepository using PostgreSQL.
type Repository struct {
	db *sql.DB
}

// New creates a new Postgres-backed repository.
func New(databaseURL, username, password string) (*Repository, error) {
	connectionString, err := databaseURLWithCredentials(databaseURL, username, password)
	if err != nil {
		return nil, err
	}

	db, err := sql.Open("postgres", connectionString)
	if err != nil {
		return nil, fmt.Errorf("opening database: %w", err)
	}
	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("connecting to database: %w", err)
	}
	return &Repository{db: db}, nil
}

func databaseURLWithCredentials(databaseURL, username, password string) (string, error) {
	if username == "" && password == "" {
		return databaseURL, nil
	}

	u, err := url.Parse(databaseURL)
	if err != nil {
		return "", fmt.Errorf("parsing database URL: %w", err)
	}

	if password == "" {
		u.User = url.User(username)
	} else {
		u.User = url.UserPassword(username, password)
	}

	return u.String(), nil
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

const routeColumns = `rr.id, rr.method, rr.path, rr.body_matcher, rr.body_matcher_content_type, rr.body_hash,
	rr.enabled, rs.status, rs.headers, rs.body, rr.created_at, GREATEST(rr.updated_at, rs.updated_at)`

const routeJoin = `route_requests rr JOIN route_responses rs ON rs.route_request_id = rr.id`

func scanRoute(row interface {
	Scan(dest ...interface{}) error
}) (*domain.Route, error) {
	var r domain.Route
	var bodyMatcher []byte
	var bodyMatcherContentType sql.NullString
	var responseBody []byte
	err := row.Scan(
		&r.ID, &r.Method, &r.Path, &bodyMatcher, &bodyMatcherContentType,
		&r.BodyHash, &r.Enabled, &r.ResponseStatus, &r.ResponseHeaders,
		&responseBody, &r.CreatedAt, &r.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	if bodyMatcher != nil {
		s := string(bodyMatcher)
		r.BodyMatcher = &s
	}
	if bodyMatcherContentType.Valid {
		r.BodyMatcherContentType = &bodyMatcherContentType.String
	}
	r.ResponseBody = string(responseBody)
	return &r, nil
}

func optionalStringBytes(s *string) interface{} {
	if s == nil {
		return nil
	}
	return []byte(*s)
}

func createRoute(ctx context.Context, q queryable, route *domain.Route) (*domain.Route, error) {
	row := q.QueryRowContext(ctx, `
		WITH inserted_request AS (
			INSERT INTO route_requests (method, path, body_matcher, body_matcher_content_type, body_hash, enabled)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING *
		), inserted_response AS (
			INSERT INTO route_responses (route_request_id, status, headers, body)
			SELECT id, $7, $8, $9 FROM inserted_request
			RETURNING *
		)
		SELECT `+routeColumns+` FROM inserted_request rr
		JOIN inserted_response rs ON rs.route_request_id = rr.id`,
		route.Method, route.Path, optionalStringBytes(route.BodyMatcher), route.BodyMatcherContentType,
		route.BodyHash, route.Enabled, route.ResponseStatus, route.ResponseHeaders,
		[]byte(route.ResponseBody),
	)
	return scanRoute(row)
}

func getRoute(ctx context.Context, q queryable, id string) (*domain.Route, error) {
	row := q.QueryRowContext(ctx, `SELECT `+routeColumns+` FROM `+routeJoin+` WHERE rr.id = $1`, id)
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
		where = append(where, fmt.Sprintf("rr.enabled = $%d", argN))
		args = append(args, *filter.Enabled)
		argN++
	}
	if filter.Method != nil {
		where = append(where, fmt.Sprintf("rr.method = $%d", argN))
		args = append(args, *filter.Method)
		argN++
	}
	if filter.Path != nil {
		where = append(where, fmt.Sprintf("rr.path = $%d", argN))
		args = append(args, *filter.Path)
		argN++
	}

	query := "SELECT " + routeColumns + " FROM " + routeJoin
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY rr.created_at DESC"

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
	row := q.QueryRowContext(ctx, `
		WITH updated_request AS (
			UPDATE route_requests SET
				method = $2, path = $3, body_matcher = $4, body_matcher_content_type = $5,
				body_hash = $6, enabled = $7
			WHERE id = $1
			RETURNING *
		), updated_response AS (
			UPDATE route_responses SET
				status = $8, headers = $9, body = $10
			WHERE route_request_id = $1
			RETURNING *
		)
		SELECT `+routeColumns+` FROM updated_request rr
		JOIN updated_response rs ON rs.route_request_id = rr.id`,
		id, route.Method, route.Path, optionalStringBytes(route.BodyMatcher), route.BodyMatcherContentType,
		route.BodyHash, route.Enabled, route.ResponseStatus, route.ResponseHeaders,
		[]byte(route.ResponseBody),
	)
	r, err := scanRoute(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return r, err
}

func deleteRoute(ctx context.Context, q queryable, id string) error {
	result, err := q.ExecContext(ctx, `DELETE FROM route_requests WHERE id = $1`, id)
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
			SELECT `+routeColumns+` FROM `+routeJoin+`
			WHERE rr.method = $1 AND rr.path = $2 AND rr.body_hash = $3 AND rr.enabled = true`,
			method, path, bodyHash)
	} else {
		row = q.QueryRowContext(ctx, `
			SELECT `+routeColumns+` FROM `+routeJoin+`
			WHERE rr.method = $1 AND rr.path = $2 AND rr.body_hash IS NULL AND rr.enabled = true`,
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
			SELECT `+routeColumns+` FROM `+routeJoin+`
			WHERE rr.method = $1 AND rr.path = $2 AND rr.body_hash = $3 AND rr.enabled = false
			ORDER BY rr.updated_at DESC LIMIT 1`,
			method, path, bodyHash)
	} else {
		row = q.QueryRowContext(ctx, `
			SELECT `+routeColumns+` FROM `+routeJoin+`
			WHERE rr.method = $1 AND rr.path = $2 AND rr.body_hash IS NULL AND rr.enabled = false
			ORDER BY rr.updated_at DESC LIMIT 1`,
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
		INSERT INTO request_logs (received_at, method, path, query_string, original_request_uri,
			matched_route_request_id, response_status, body_match_type, request_headers,
			request_body, request_body_truncated)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb, $10, $11)`,
		log.Timestamp, log.Method, log.Path, log.QueryString, log.OriginalURI,
		log.MatchedRouteID, log.ResponseStatus, log.BodyMatchType, log.RequestHeaders,
		optionalStringBytes(log.RequestBody), log.BodyTruncated,
	)
	return err
}

func scanRequestLog(row interface {
	Scan(dest ...interface{}) error
}) (*domain.RequestLog, error) {
	var l domain.RequestLog
	var id int64
	var requestHeaders sql.NullString
	var requestBody []byte

	err := row.Scan(
		&id, &l.Timestamp, &l.Method, &l.Path, &l.QueryString, &l.OriginalURI,
		&l.MatchedRouteID, &l.ResponseStatus, &l.BodyMatchType, &requestHeaders,
		&requestBody, &l.BodyTruncated,
	)
	if err != nil {
		return nil, err
	}
	l.ID = strconv.FormatInt(id, 10)
	if requestHeaders.Valid {
		l.RequestHeaders = &requestHeaders.String
	}
	if requestBody != nil {
		s := string(requestBody)
		l.RequestBody = &s
	}
	return &l, nil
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
		where = append(where, fmt.Sprintf("matched_route_request_id = $%d", argN))
		args = append(args, *filter.MatchedRouteID)
		argN++
	}
	if filter.Status != nil {
		where = append(where, fmt.Sprintf("response_status = $%d", argN))
		args = append(args, *filter.Status)
		argN++
	}
	if filter.Since != nil {
		where = append(where, fmt.Sprintf("received_at >= $%d", argN))
		args = append(args, *filter.Since)
		argN++
	}
	if filter.Until != nil {
		where = append(where, fmt.Sprintf("received_at <= $%d", argN))
		args = append(args, *filter.Until)
		argN++
	}

	query := `SELECT id, received_at, method, path, query_string, original_request_uri,
		matched_route_request_id, response_status, body_match_type, request_headers::text,
		request_body, request_body_truncated FROM request_logs`
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY received_at DESC"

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
		l, err := scanRequestLog(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning request log: %w", err)
		}
		logs = append(logs, *l)
	}
	return logs, rows.Err()
}

func getRequestLog(ctx context.Context, q queryable, id string) (*domain.RequestLog, error) {
	row := q.QueryRowContext(ctx, `
		SELECT id, received_at, method, path, query_string, original_request_uri,
			matched_route_request_id, response_status, body_match_type, request_headers::text,
			request_body, request_body_truncated
		FROM request_logs WHERE id = $1`, id)

	l, err := scanRequestLog(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return l, nil
}
