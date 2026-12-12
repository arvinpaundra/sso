DROP TABLE logout_deliveries;
DROP TABLE sign_out_requests;
DROP TABLE session_clients;
DROP INDEX sessions_sid_key;
ALTER TABLE sessions DROP COLUMN sid;
