CREATE EXTENSION IF NOT EXISTS pgcrypto;
CREATE TABLE users(id SERIAL PRIMARY KEY, username TEXT UNIQUE NOT NULL, password_hash TEXT NOT NULL,
  role TEXT NOT NULL CHECK(role IN('admin','clerk','sha_officer','ward','management')), active BOOL NOT NULL DEFAULT true);
CREATE TABLE patients(id SERIAL PRIMARY KEY, patient_number TEXT UNIQUE NOT NULL, first_name TEXT NOT NULL,
  last_name TEXT NOT NULL, phone TEXT NOT NULL DEFAULT '');
CREATE TABLE admissions(id SERIAL PRIMARY KEY, admission_number TEXT UNIQUE NOT NULL,
  patient_id INT NOT NULL REFERENCES patients, department TEXT NOT NULL,
  preference TEXT NOT NULL CHECK(preference IN('SHA','CASH','ASSISTANCE')),
  sms_consent BOOL NOT NULL, consent_at TIMESTAMPTZ, consent_source TEXT,
  created_by INT NOT NULL REFERENCES users, created_at TIMESTAMPTZ NOT NULL DEFAULT now());
CREATE SEQUENCE sha_ref_seq;
CREATE TABLE sha_referrals(id SERIAL PRIMARY KEY, reference TEXT UNIQUE NOT NULL,
  admission_id INT UNIQUE NOT NULL REFERENCES admissions, status TEXT NOT NULL DEFAULT 'NEW_REFERRAL',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now());
CREATE TABLE sha_status_history(id SERIAL PRIMARY KEY, referral_id INT NOT NULL REFERENCES sha_referrals,
  previous_status TEXT, new_status TEXT NOT NULL, changed_by INT REFERENCES users,
  notes TEXT NOT NULL, changed_at TIMESTAMPTZ NOT NULL DEFAULT now());
-- Outbox: a sender job (next phase) delivers PENDING rows.
CREATE TABLE notifications(id SERIAL PRIMARY KEY, referral_id INT NOT NULL REFERENCES sha_referrals,
  template TEXT NOT NULL, recipient TEXT NOT NULL, message TEXT NOT NULL,
  attempts INT NOT NULL DEFAULT 0, next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  provider_response TEXT NOT NULL DEFAULT '', error TEXT NOT NULL DEFAULT '', status TEXT NOT NULL DEFAULT 'PENDING',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now());
CREATE UNIQUE INDEX one_off_sms ON notifications(referral_id,template)
  WHERE template IN('INITIAL','ASSISTANCE','REMINDER');
CREATE TABLE preference_changes(id SERIAL PRIMARY KEY, admission_id INT NOT NULL REFERENCES admissions,
  previous TEXT NOT NULL, new TEXT NOT NULL, reason TEXT NOT NULL,
  changed_by INT NOT NULL REFERENCES users, changed_at TIMESTAMPTZ NOT NULL DEFAULT now());
ALTER TABLE users ADD COLUMN department TEXT NOT NULL DEFAULT '';
CREATE TABLE ward_actions(id SERIAL PRIMARY KEY, admission_id INT NOT NULL REFERENCES admissions,
  staff_id INT NOT NULL REFERENCES users, action TEXT NOT NULL, remarks TEXT NOT NULL, at TIMESTAMPTZ NOT NULL DEFAULT now());
CREATE TABLE desk_alerts(id SERIAL PRIMARY KEY, admission_id INT NOT NULL REFERENCES admissions, kind TEXT NOT NULL,
  raised_by INT NOT NULL REFERENCES users, created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  resolved_at TIMESTAMPTZ, resolved_by INT REFERENCES users, resolution TEXT);
CREATE UNIQUE INDEX one_open_alert ON desk_alerts(admission_id,kind) WHERE resolved_at IS NULL;
