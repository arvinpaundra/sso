-- Sign-out: the public sid of each SSO Session, the Clients signed in during it, Sign-out Requests
-- waiting for the Person's confirmation, and the back-channel logout notices owed to Clients.

-- sid names the SSO Session to Clients, in ID tokens and logout tokens; the id is never shown.
ALTER TABLE sessions ADD COLUMN sid UUID NOT NULL DEFAULT gen_random_uuid();
CREATE UNIQUE INDEX sessions_sid_key ON sessions (sid);

CREATE TABLE session_clients (
    session_id         BIGINT      NOT NULL REFERENCES sessions (id),
    client_id          BIGINT      NOT NULL REFERENCES clients (id),
    first_signed_in_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (session_id, client_id)
);

CREATE TABLE sign_out_requests (
    id                       UUID        PRIMARY KEY,
    session_id               BIGINT      NOT NULL REFERENCES sessions (id),
    client_id                BIGINT      REFERENCES clients (id),
    post_logout_redirect_uri TEXT        NOT NULL DEFAULT '',
    state                    TEXT        NOT NULL DEFAULT '',
    created_at               TIMESTAMPTZ NOT NULL,
    expires_at               TIMESTAMPTZ NOT NULL,
    used_at                  TIMESTAMPTZ
);

-- Written in the same transaction that revokes the SSO Session, so a crash never loses a notice.
-- A notice ends delivered (delivered_at) or given up after its last retry (failed_at).
CREATE TABLE logout_deliveries (
    id              BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    client_id       BIGINT      NOT NULL REFERENCES clients (id),
    account_id      BIGINT      NOT NULL REFERENCES accounts (id),
    sid             UUID        NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL,
    attempts        INTEGER     NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ NOT NULL,
    delivered_at    TIMESTAMPTZ,
    failed_at       TIMESTAMPTZ
);

CREATE INDEX logout_deliveries_due_idx ON logout_deliveries (next_attempt_at) WHERE delivered_at IS NULL AND failed_at IS NULL;
