-- Emails are compared without regard to case (a phone may capitalise the first letter):
-- they are stored in lower case, and two accounts may not differ only in case.
UPDATE users SET email = lower(email) WHERE email <> lower(email);
CREATE UNIQUE INDEX IF NOT EXISTS users_email_lower_idx ON users (lower(email));
