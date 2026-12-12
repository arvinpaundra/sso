-- How a Google sign-in for this Auth Request ended without signing the Person in. The app reads it
-- back through the API, so the email never travels in a URL.
ALTER TABLE auth_requests
    ADD COLUMN google_outcome       TEXT CHECK (google_outcome IN ('cancelled', 'email_has_password', 'email_not_verified')),
    ADD COLUMN google_outcome_email TEXT NOT NULL DEFAULT '';
