-- The name Google sent at the last sign-in. An Account whose name still equals it follows Google; one
-- whose name differs was changed by the Person, and keeps it. NULL means no name was recorded yet.
ALTER TABLE identities ADD COLUMN name TEXT;

-- No Person could change a name before this column, so every name so far is the one Google sent.
UPDATE identities
SET name = accounts.name
FROM accounts
WHERE accounts.id = identities.account_id AND identities.deleted_at IS NULL;
