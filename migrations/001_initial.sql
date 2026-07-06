-- EMMA MockAPI: Initial Schema
-- Postgres migration for mock routes and request logs

CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

-- Mock routes table
CREATE TABLE mock_routes (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    method          TEXT NOT NULL,
    path            TEXT NOT NULL,
    body_matcher    TEXT,
    body_matcher_content_type TEXT,
    body_hash       BYTEA,
    enabled         BOOLEAN NOT NULL DEFAULT TRUE,
    response_status INTEGER NOT NULL,
    response_headers TEXT NOT NULL DEFAULT '',
    response_body   TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),

    -- body_matcher_content_type required when body_matcher is present
    CONSTRAINT chk_body_matcher_content_type
        CHECK (body_matcher IS NULL OR body_matcher_content_type IS NOT NULL)
);

-- One enabled route per exact (method, path, body_hash)
CREATE UNIQUE INDEX uq_enabled_route_body
    ON mock_routes (method, path, body_hash)
    WHERE enabled = TRUE AND body_hash IS NOT NULL;

-- One enabled catch-all per (method, path) where body_hash IS NULL
CREATE UNIQUE INDEX uq_enabled_route_catchall
    ON mock_routes (method, path)
    WHERE enabled = TRUE AND body_hash IS NULL;

-- Lookup index for matching
CREATE INDEX idx_mock_routes_lookup
    ON mock_routes (method, path, enabled);

-- Request logs table
CREATE TABLE request_logs (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    timestamp       TIMESTAMPTZ NOT NULL DEFAULT now(),
    method          TEXT NOT NULL,
    path            TEXT NOT NULL,
    query_string    TEXT NOT NULL DEFAULT '',
    original_uri    TEXT NOT NULL DEFAULT '',
    matched_route_id UUID REFERENCES mock_routes(id) ON DELETE SET NULL,
    response_status INTEGER NOT NULL,
    body_match_type TEXT NOT NULL DEFAULT 'none',
    request_headers TEXT,
    request_body    TEXT,
    body_truncated  BOOLEAN NOT NULL DEFAULT FALSE,

    CONSTRAINT chk_body_match_type
        CHECK (body_match_type IN ('specific', 'catchall', 'none'))
);

-- Indexes for log filtering
CREATE INDEX idx_request_logs_timestamp ON request_logs (timestamp);
CREATE INDEX idx_request_logs_method ON request_logs (method);
CREATE INDEX idx_request_logs_path ON request_logs (path);
CREATE INDEX idx_request_logs_matched_route ON request_logs (matched_route_id);
CREATE INDEX idx_request_logs_status ON request_logs (response_status);
