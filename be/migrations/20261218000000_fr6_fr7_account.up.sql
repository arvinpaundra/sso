-- Unlinking a Client from an Account, and deleting an Account with a notice to every linked Client.

-- The ID and access tokens of a sign-in name its Auth Request. Revoking it refuses them, and its
-- unused code, for good: linking again starts a new Auth Request.
ALTER TABLE auth_requests ADD COLUMN revoked_at TIMESTAMPTZ;
CREATE INDEX auth_requests_account_id_idx ON auth_requests (account_id, client_id);

-- account_deletion_uri takes the signed notice that an Account was deleted. Only a Client the Operator
-- allowed may delete Accounts.
ALTER TABLE clients
    ADD COLUMN account_deletion_uri TEXT,
    ADD COLUMN can_delete_accounts  BOOLEAN NOT NULL DEFAULT false;

-- The same queue carries both notices. A deletion notice is about the whole Account, so it names no
-- SSO Session.
ALTER TABLE logout_deliveries
    ADD COLUMN event TEXT NOT NULL DEFAULT 'logout',
    ALTER COLUMN sid DROP NOT NULL,
    ADD CONSTRAINT logout_deliveries_event_check CHECK (
        (event = 'logout' AND sid IS NOT NULL) OR (event = 'account_deleted' AND sid IS NULL)
    );
