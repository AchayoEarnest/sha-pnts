package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"
)

// Provider is the adapter a real SMS service (e.g. Africa's Talking) implements.
type Provider interface {
	Send(ctx context.Context, to, message string) (response string, err error)
}

// mockProvider sends nothing and logs no patient data.
type mockProvider struct{}

func (mockProvider) Send(context.Context, string, string) (string, error) { return "mock accepted", nil }

const maxAttempts = 5

var templates = map[string]string{
	"INITIAL":       "Dear %s, you have indicated that you intend to use SHA for your hospital admission. Kindly visit the SHA office within this hospital for assistance with verification and processing. Your reference is %s. Thank you.",
	"ASSISTANCE":    "Dear %s, you asked for help with payment options. Kindly visit the SHA office within this hospital. Your reference is %s. Thank you.",
	"REMINDER":      "Dear %s, this is a reminder to visit the SHA office within the hospital. Kindly seek assistance as soon as possible. Reference: %s.",
	"PROCESSING":    "Dear %s, your SHA request is being processed by our hospital SHA desk. Contact the desk if you need help. Reference: %s.",
	"DOCUMENTATION": "Dear %s, additional information or documents are needed for your SHA request. Kindly visit the SHA office within the hospital. Reference: %s.",
	"COMPLETED":     "Dear %s, the SHA processing steps recorded by our hospital SHA desk have been completed. Contact the hospital if you need help. Reference: %s.",
}

// enqueue adds a message to the outbox only if this admission has SMS consent.
func enqueue(ctx context.Context, tx *sql.Tx, referralID int, kind string) error {
	var name, phone, ref, pref string
	var consent bool
	err := tx.QueryRowContext(ctx, `SELECT p.first_name,p.phone,s.reference,a.preference,a.sms_consent
		FROM sha_referrals s JOIN admissions a ON a.id=s.admission_id JOIN patients p ON p.id=a.patient_id
		WHERE s.id=$1`, referralID).Scan(&name, &phone, &ref, &pref, &consent)
	if err != nil || !consent || phone == "" {
		return err
	}
	if kind == "INITIAL" && pref == "ASSISTANCE" {
		kind = "ASSISTANCE"
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO notifications(referral_id,template,recipient,message)
		VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING`, referralID, kind, phone, fmt.Sprintf(templates[kind], name, ref))
	return err
}

func queueReminders(ctx context.Context, after time.Duration) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT s.id FROM sha_referrals s JOIN admissions a ON a.id=s.admission_id
		WHERE a.preference='SHA' AND a.sms_consent AND s.status IN('NEW_REFERRAL','NOTIFICATION_SENT','AWAITING_VISIT')
		AND s.created_at < now()-make_interval(secs => $1)
		AND NOT EXISTS(SELECT 1 FROM notifications n WHERE n.referral_id=s.id AND n.template='REMINDER')
		LIMIT 50`, after.Seconds())
	if err != nil {
		return err
	}
	var ids []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		if err := enqueue(ctx, tx, id, "REMINDER"); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// sendOne leases one due message, so a crash means a later retry rather than a lost message.
func sendOne(ctx context.Context, p Provider) (bool, error) {
	var id, rid, attempts int
	var kind, to, msg string
	err := db.QueryRowContext(ctx, `UPDATE notifications SET attempts=attempts+1, next_attempt_at=now()+interval '2 minutes'
		WHERE id=(SELECT id FROM notifications WHERE status='PENDING' AND next_attempt_at<=now()
		ORDER BY id LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING id,referral_id,attempts,template,recipient,message`).Scan(&id, &rid, &attempts, &kind, &to, &msg)
	if err == sql.ErrNoRows {
		return false, nil
	} else if err != nil {
		return false, err
	}
	sendCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	res, sendErr := p.Send(sendCtx, to, msg)
	status, detail := "SENT", ""
	if sendErr != nil {
		status, detail = "PENDING", sendErr.Error()
		if attempts >= maxAttempts {
			status = "FAILED"
		}
	}
	_, err = db.ExecContext(ctx, `UPDATE notifications SET status=$1,provider_response=$2,error=$3,
		next_attempt_at=now()+make_interval(mins => $4) WHERE id=$5`, status, res, detail, attempts*2, id)
	if err == nil && status == "SENT" && (kind == "INITIAL" || kind == "ASSISTANCE") {
		_, err = db.ExecContext(ctx, `WITH u AS (UPDATE sha_referrals SET status='NOTIFICATION_SENT'
			WHERE id=$1 AND status='NEW_REFERRAL' RETURNING id)
			INSERT INTO sha_status_history(referral_id,previous_status,new_status,notes)
			SELECT id,'NEW_REFERRAL','NOTIFICATION_SENT','First SMS accepted by provider' FROM u`, rid)
	}
	return true, err
}

func startWorker() {
	if v := os.Getenv("SMS_PROVIDER"); v != "" && v != "mock" {
		log.Fatal("only the mock SMS provider is implemented")
	}
	after := 2 * time.Hour
	if v := os.Getenv("REMINDER_AFTER"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			log.Fatal("invalid REMINDER_AFTER")
		}
		after = d
	}
	go func() {
		for range time.Tick(10 * time.Second) {
			ctx := context.Background()
			if queueReminders(ctx, after) != nil {
				log.Println("reminder job failed")
			}
			for i := 0; i < 20; i++ {
				more, err := sendOne(ctx, mockProvider{})
				if err != nil {
					log.Println("notification job failed")
				}
				if !more || err != nil {
					break
				}
			}
		}
	}()
}

// deliveries lists recent message outcomes, without phone numbers or message text.
func deliveries(w http.ResponseWriter, r *http.Request) {
	rows, err := db.QueryContext(r.Context(), `SELECT s.reference,n.template,n.status,n.attempts,n.error,n.created_at
		FROM notifications n JOIN sha_referrals s ON s.id=n.referral_id ORDER BY n.id DESC LIMIT 100`)
	if err != nil {
		oops(w, err)
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var ref, kind, status, detail string
		var attempts int
		var at time.Time
		if err := rows.Scan(&ref, &kind, &status, &attempts, &detail, &at); err != nil {
			oops(w, err)
			return
		}
		out = append(out, map[string]any{"reference": ref, "template": kind, "status": status,
			"attempts": attempts, "error": detail, "created_at": at})
	}
	if err := rows.Err(); err != nil {
		oops(w, err)
		return
	}
	reply(w, 200, out)
}
