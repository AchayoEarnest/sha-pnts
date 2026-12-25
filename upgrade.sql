-- Safe to run more than once.
CREATE TABLE IF NOT EXISTS audit_logs(id BIGSERIAL PRIMARY KEY, user_id INT NOT NULL REFERENCES users,
  method TEXT NOT NULL, path TEXT NOT NULL, at TIMESTAMPTZ NOT NULL DEFAULT now());
