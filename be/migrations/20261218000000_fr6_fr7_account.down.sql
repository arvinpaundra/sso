DELETE FROM logout_deliveries WHERE event = 'account_deleted';

ALTER TABLE logout_deliveries
    DROP CONSTRAINT logout_deliveries_event_check,
    ALTER COLUMN sid SET NOT NULL,
    DROP COLUMN event;

ALTER TABLE clients
    DROP COLUMN can_delete_accounts,
    DROP COLUMN account_deletion_uri;

DROP INDEX auth_requests_account_id_idx;

ALTER TABLE auth_requests DROP COLUMN revoked_at;
