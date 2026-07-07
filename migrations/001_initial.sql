-- EMMA MockAPI v1: Postgres schema (split route model)

CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- Shared trigger function: auto-maintain updated_at on any UPDATE
CREATE OR REPLACE FUNCTION touch_updated_at() RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at := NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- route_requests: matching criteria (the request side of a Route)
-- The id of this table is the public Route id returned by the API.
CREATE TABLE route_requests (
    id                          UUID          PRIMARY KEY DEFAULT gen_random_uuid(),

    -- Matching key
    method                      TEXT          NOT NULL,
    path                        TEXT          NOT NULL,
    body_matcher                BYTEA         NULL,
    body_matcher_content_type   TEXT          NULL,
    body_hash                   BYTEA         NULL,

    -- Lifecycle
    enabled                     BOOLEAN       NOT NULL DEFAULT TRUE,
    created_at                  TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at                  TIMESTAMPTZ   NOT NULL DEFAULT NOW(),

    -- Invariants
    CONSTRAINT rq_method_uppercase           CHECK (method = UPPER(method)),
    CONSTRAINT rq_method_known               CHECK (method IN ('GET','HEAD','OPTIONS','POST','PUT','PATCH','DELETE')),
    CONSTRAINT rq_path_starts_with_slash     CHECK (path LIKE '/%'),
    CONSTRAINT rq_path_not_reserved_prefix   CHECK (path NOT LIKE '/\_mockapi/%' ESCAPE '\'),
    CONSTRAINT rq_body_matcher_trio_present  CHECK (
        (body_matcher IS NULL AND body_matcher_content_type IS NULL AND body_hash IS NULL)
        OR
        (body_matcher IS NOT NULL AND body_matcher_content_type IS NOT NULL AND body_hash IS NOT NULL)
    ),
    CONSTRAINT rq_body_hash_length           CHECK (body_hash IS NULL OR octet_length(body_hash) = 32)
);

CREATE UNIQUE INDEX ux_route_requests_enabled_specific
    ON route_requests (method, path, body_hash)
    WHERE enabled = TRUE AND body_hash IS NOT NULL;

CREATE UNIQUE INDEX ux_route_requests_enabled_catchall
    ON route_requests (method, path)
    WHERE enabled = TRUE AND body_hash IS NULL;

CREATE INDEX ix_route_requests_method_path ON route_requests (method, path);
CREATE INDEX ix_route_requests_enabled     ON route_requests (enabled) WHERE enabled = TRUE;

CREATE TRIGGER trg_route_requests_touch_updated_at
    BEFORE UPDATE ON route_requests
    FOR EACH ROW EXECUTE FUNCTION touch_updated_at();

-- route_responses: payload to return (the response side of a Route)
CREATE TABLE route_responses (
    id                UUID          PRIMARY KEY DEFAULT gen_random_uuid(),
    route_request_id  UUID          NOT NULL UNIQUE
                                    REFERENCES route_requests(id) ON DELETE CASCADE,

    status            SMALLINT      NOT NULL CHECK (status BETWEEN 100 AND 599),
    headers           TEXT          NOT NULL DEFAULT '',
    body              BYTEA         NOT NULL DEFAULT ''::BYTEA,

    created_at        TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ   NOT NULL DEFAULT NOW()
);

CREATE TRIGGER trg_route_responses_touch_updated_at
    BEFORE UPDATE ON route_responses
    FOR EACH ROW EXECUTE FUNCTION touch_updated_at();

-- request_logs: every public request, matched or not
CREATE TABLE request_logs (
    id                        BIGSERIAL    PRIMARY KEY,
    received_at               TIMESTAMPTZ  NOT NULL DEFAULT NOW(),

    method                    TEXT         NOT NULL,
    path                      TEXT         NOT NULL,
    original_request_uri      TEXT         NOT NULL,
    query_string              TEXT         NOT NULL DEFAULT '',

    request_headers           JSONB        NULL,
    request_body              BYTEA        NULL,
    request_body_truncated    BOOLEAN      NOT NULL DEFAULT FALSE,

    matched_route_request_id  UUID         NULL
                                           REFERENCES route_requests(id) ON DELETE SET NULL,
    body_match_type           TEXT         NOT NULL
                                           CHECK (body_match_type IN ('specific','catchall','none')),
    response_status           SMALLINT     NOT NULL
);

CREATE INDEX ix_request_logs_received_at
    ON request_logs (received_at DESC);

CREATE INDEX ix_request_logs_method_path
    ON request_logs (method, path);

CREATE INDEX ix_request_logs_status
    ON request_logs (response_status);

CREATE INDEX ix_request_logs_matched_route
    ON request_logs (matched_route_request_id)
    WHERE matched_route_request_id IS NOT NULL;
