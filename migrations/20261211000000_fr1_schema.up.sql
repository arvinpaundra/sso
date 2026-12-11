-- FR-1: accounts and identities, clients and connections, SSO Sessions, auth requests and codes, sign-in failures.
-- Only hashes of session IDs, codes and client secrets are stored.
-- Nothing is deleted (ADR 21): rows end with deleted_at, or with their own end column (revoked_at, used_at, cleared_at).
-- Foreign keys never cascade. Unique indexes skip deleted rows.

CREATE TABLE accounts (
    id                 BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    subject            TEXT        NOT NULL UNIQUE,
    name               TEXT        NOT NULL,
    email              TEXT        NOT NULL,
    email_confirmed_at TIMESTAMPTZ,
    password_hash      TEXT,
    picture_url        TEXT,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at         TIMESTAMPTZ
);

-- Emails are stored lower-cased. Only one live Account signs in with a password per email;
-- Google-only Accounts may share an email, since Accounts are never joined by email.
CREATE UNIQUE INDEX accounts_password_email_key ON accounts (email) WHERE password_hash IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX accounts_email_idx ON accounts (email) WHERE deleted_at IS NULL;

CREATE TABLE identities (
    id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    account_id       BIGINT      NOT NULL REFERENCES accounts (id),
    provider         TEXT        NOT NULL,
    provider_subject TEXT        NOT NULL,
    email            TEXT        NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at       TIMESTAMPTZ
);

-- A deleted Identity's provider subject is masked, so the same Google login gets a fresh Account.
CREATE UNIQUE INDEX identities_provider_subject_key ON identities (provider, provider_subject) WHERE deleted_at IS NULL;
CREATE INDEX identities_account_id_idx ON identities (account_id);

CREATE TABLE clients (
    id                        BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    client_id                 TEXT        NOT NULL,
    name                      TEXT        NOT NULL,
    logo_url                  TEXT,
    secret_hash               TEXT        NOT NULL,
    redirect_uris             TEXT[]      NOT NULL,
    post_logout_redirect_uris TEXT[]      NOT NULL DEFAULT '{}',
    backchannel_logout_uri    TEXT,
    created_at                TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at                TIMESTAMPTZ
);

CREATE UNIQUE INDEX clients_client_id_key ON clients (client_id) WHERE deleted_at IS NULL;

CREATE TABLE connections (
    account_id    BIGINT      NOT NULL REFERENCES accounts (id),
    client_id     BIGINT      NOT NULL REFERENCES clients (id),
    first_used_at TIMESTAMPTZ NOT NULL,
    last_used_at  TIMESTAMPTZ NOT NULL,
    revoked_at    TIMESTAMPTZ,
    PRIMARY KEY (account_id, client_id)
);

CREATE TABLE sessions (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    id_hash      BYTEA       NOT NULL UNIQUE,
    account_id   BIGINT      NOT NULL REFERENCES accounts (id),
    created_at   TIMESTAMPTZ NOT NULL,
    last_used_at TIMESTAMPTZ NOT NULL,
    revoked_at   TIMESTAMPTZ
);

CREATE INDEX sessions_account_id_idx ON sessions (account_id) WHERE revoked_at IS NULL;

CREATE TABLE auth_requests (
    id                    UUID        PRIMARY KEY,
    client_id             BIGINT      NOT NULL REFERENCES clients (id),
    redirect_uri          TEXT        NOT NULL,
    state                 TEXT        NOT NULL DEFAULT '',
    nonce                 TEXT        NOT NULL DEFAULT '',
    scopes                TEXT[]      NOT NULL,
    response_type         TEXT        NOT NULL,
    code_challenge        TEXT        NOT NULL,
    code_challenge_method TEXT        NOT NULL,
    prompt                TEXT[]      NOT NULL DEFAULT '{}',
    login_hint            TEXT        NOT NULL DEFAULT '',
    max_age_seconds       INTEGER,
    account_id            BIGINT      REFERENCES accounts (id),
    session_id            BIGINT      REFERENCES sessions (id),
    auth_time             TIMESTAMPTZ,
    done                  BOOLEAN     NOT NULL DEFAULT false,
    created_at            TIMESTAMPTZ NOT NULL,
    expires_at            TIMESTAMPTZ NOT NULL
);

CREATE TABLE authorization_codes (
    code_hash       BYTEA       PRIMARY KEY,
    auth_request_id UUID        NOT NULL REFERENCES auth_requests (id),
    expires_at      TIMESTAMPTZ NOT NULL,
    used_at         TIMESTAMPTZ
);

CREATE INDEX authorization_codes_auth_request_id_idx ON authorization_codes (auth_request_id);

-- A password reset clears an email's failures (cleared_at) instead of deleting them.
CREATE TABLE sign_in_failures (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email      TEXT        NOT NULL,
    failed_at  TIMESTAMPTZ NOT NULL,
    cleared_at TIMESTAMPTZ
);

CREATE INDEX sign_in_failures_email_failed_at_idx ON sign_in_failures (email, failed_at) WHERE cleared_at IS NULL;
