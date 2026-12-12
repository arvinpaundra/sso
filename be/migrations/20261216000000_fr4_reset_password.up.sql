-- Reset Links. Only the SHA-256 of each token is stored. A link ends when it is used (used_at) or
-- when a newer one for the same Account replaces it (revoked_at). It remembers the Client and the
-- Auth Request the Person started from, so a reset can return them there.
-- An Account that signs in only with Google gets a notice instead of a link. The notice is a row with
-- no token, so it can never be opened, and it counts towards the same limit of one email a minute.
CREATE TABLE password_resets (
    id              BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    token_hash      BYTEA       UNIQUE,
    account_id      BIGINT      NOT NULL REFERENCES accounts (id),
    client_id       BIGINT      REFERENCES clients (id),
    auth_request_id UUID        REFERENCES auth_requests (id),
    created_at      TIMESTAMPTZ NOT NULL,
    expires_at      TIMESTAMPTZ NOT NULL,
    used_at         TIMESTAMPTZ,
    revoked_at      TIMESTAMPTZ
);

CREATE INDEX password_resets_account_id_idx ON password_resets (account_id, created_at);
