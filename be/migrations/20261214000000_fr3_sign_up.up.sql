-- Confirmation Links. Only the SHA-256 of each token is stored. A link ends when it is used
-- (used_at) or when a newer one for the same Account replaces it (revoked_at). It remembers the
-- Client and the Auth Request the Person started from, so opening it can return them there.
CREATE TABLE email_confirmations (
    id              BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    token_hash      BYTEA       NOT NULL UNIQUE,
    account_id      BIGINT      NOT NULL REFERENCES accounts (id),
    client_id       BIGINT      REFERENCES clients (id),
    auth_request_id UUID        REFERENCES auth_requests (id),
    created_at      TIMESTAMPTZ NOT NULL,
    expires_at      TIMESTAMPTZ NOT NULL,
    used_at         TIMESTAMPTZ,
    revoked_at      TIMESTAMPTZ
);

CREATE INDEX email_confirmations_account_id_idx ON email_confirmations (account_id, created_at);

-- Where the Client starts its own sign-in (OpenID Connect third-party initiated login). A Person
-- whose Auth Request expired is sent there, and the Client asks again.
ALTER TABLE clients ADD COLUMN initiate_login_uri TEXT;
