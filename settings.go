package main

import (
	"context"
	"database/sql"
	"net/http"
	"strconv"
	"time"
)

type settings struct {
	CoordinatorPhone string `json:"coordinator_phone"`
	ReminderHours    string `json:"reminder_hours"`
}

func (s settings) valid() bool {
	if s.CoordinatorPhone != "" && !phoneRe.MatchString(s.CoordinatorPhone) {
		return false
	}
	h, err := strconv.Atoi(s.ReminderHours)
	return s.ReminderHours == "" || (err == nil && h >= 1 && h <= 72)
}

func getSettings(w http.ResponseWriter, r *http.Request) {
	var s settings
	err := db.QueryRowContext(r.Context(), `SELECT
		COALESCE((SELECT value FROM system_settings WHERE key='coordinator_phone'),''),
		COALESCE((SELECT value FROM system_settings WHERE key='reminder_hours'),'')`).Scan(&s.CoordinatorPhone, &s.ReminderHours)
	if err != nil {
		oops(w, err)
		return
	}
	reply(w, 200, s)
}

func putSettings(w http.ResponseWriter, r *http.Request) {
	var s settings
	if !decode(w, r, &s) {
		return
	}
	if !s.valid() {
		fail(w, 422, "use a Kenyan mobile number and 1 to 72 hours")
		return
	}
	_, err := db.ExecContext(r.Context(), `INSERT INTO system_settings(key,value)
		VALUES('coordinator_phone',$1),('reminder_hours',$2)
		ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value`, s.CoordinatorPhone, s.ReminderHours)
	if err != nil {
		oops(w, err)
		return
	}
	reply(w, 200, s)
}

// reminderAfter prefers the administrator's setting over the environment default.
func reminderAfter(ctx context.Context, fallback time.Duration) time.Duration {
	var v string
	if db.QueryRowContext(ctx, `SELECT value FROM system_settings WHERE key='reminder_hours'`).Scan(&v) == nil {
		if h, err := strconv.Atoi(v); err == nil && h > 0 {
			return time.Duration(h) * time.Hour
		}
	}
	return fallback
}

// notifyCoordinator queues a message carrying only the reference, never patient details.
func notifyCoordinator(ctx context.Context, tx *sql.Tx, admissionID int) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO notifications(referral_id,template,recipient,message)
		SELECT s.id,'COORDINATOR',c.value,
			'SHA-PNTS: case '||s.reference||' is approaching discharge with SHA processing unresolved.'
		FROM sha_referrals s JOIN system_settings c ON c.key='coordinator_phone' AND c.value<>''
		WHERE s.admission_id=$1`, admissionID)
	return err
}
