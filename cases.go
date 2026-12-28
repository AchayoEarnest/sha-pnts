package main

import (
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
)

// search uses POST so names and phone numbers never appear in access logs.
func search(w http.ResponseWriter, r *http.Request) {
	var in struct{ Q string }
	if !decode(w, r, &in) {
		return
	}
	q := strings.TrimSpace(in.Q)
	if len(q) < 3 {
		fail(w, 422, "enter at least 3 characters")
		return
	}
	rows, err := db.QueryContext(r.Context(), `SELECT a.id,COALESCE(s.id,0),p.first_name,p.last_name,p.patient_number,p.phone,
		a.admission_number,a.department,a.preference,COALESCE(s.reference,''),COALESCE(s.status,'')
		FROM patients p JOIN admissions a ON a.patient_id=p.id LEFT JOIN sha_referrals s ON s.admission_id=a.id
		WHERE strpos(lower(p.patient_number||' '||p.first_name||' '||p.last_name||' '||p.phone||' '||a.admission_number),lower($1))>0
		ORDER BY a.created_at DESC LIMIT 20`, q)
	if err != nil {
		oops(w, err)
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var aid, rid int
		var first, last, pn, phone, an, dept, pref, ref, st string
		if err := rows.Scan(&aid, &rid, &first, &last, &pn, &phone, &an, &dept, &pref, &ref, &st); err != nil {
			oops(w, err)
			return
		}
		out = append(out, map[string]any{"admission_id": aid, "referral_id": rid, "first_name": first, "last_name": last,
			"patient_number": pn, "phone": phone, "admission_number": an, "department": dept,
			"preference": pref, "reference": ref, "status": st})
	}
	if err := rows.Err(); err != nil {
		oops(w, err)
		return
	}
	reply(w, 200, out)
}

func changePreference(w http.ResponseWriter, r *http.Request) {
	aid, idErr := strconv.Atoi(chi.URLParam(r, "id"))
	var in struct{ Preference, Reason string }
	if !decode(w, r, &in) {
		return
	}
	if idErr != nil || !slices.Contains([]string{"SHA", "CASH", "ASSISTANCE"}, in.Preference) || strings.TrimSpace(in.Reason) == "" {
		fail(w, 422, "preference and reason are required")
		return
	}
	ctx, uid := r.Context(), r.Context().Value(ctxKey{}).(claims).UID
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		oops(w, err)
		return
	}
	defer tx.Rollback()
	var old string
	err = tx.QueryRowContext(ctx, `SELECT preference FROM admissions WHERE id=$1 FOR UPDATE`, aid).Scan(&old)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 404, "admission not found")
		return
	} else if err != nil {
		oops(w, err)
		return
	}
	if old == in.Preference {
		fail(w, 409, "that preference is already recorded")
		return
	}
	var rid int
	var ref, st string
	err = tx.QueryRowContext(ctx, `SELECT id,reference,status FROM sha_referrals WHERE admission_id=$1 FOR UPDATE`, aid).Scan(&rid, &ref, &st)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		oops(w, err)
		return
	}
	_, err = tx.ExecContext(ctx, `UPDATE admissions SET preference=$1 WHERE id=$2`, in.Preference, aid)
	if err == nil {
		_, err = tx.ExecContext(ctx, `INSERT INTO preference_changes(admission_id,previous,new,reason,changed_by)
			VALUES($1,$2,$3,$4,$5)`, aid, old, in.Preference, in.Reason, uid)
	}
	next, alert := "", false
	switch {
	case err != nil:
	case in.Preference == "CASH":
		if rid != 0 && st != "COMPLETED" && st != "DECLINED" {
			next = "DECLINED"
		}
		if err == nil && rid != 0 {
			_, err = tx.ExecContext(ctx, `UPDATE notifications SET status='CANCELLED' WHERE referral_id=$1 AND status='PENDING'`, rid)
		}
	case rid == 0:
		err = tx.QueryRowContext(ctx, `INSERT INTO sha_referrals(reference,admission_id) VALUES(
			'SHA-'||to_char(now() AT TIME ZONE 'Africa/Nairobi','YYYY')||'-'||lpad(nextval('sha_ref_seq')::text,6,'0'),$1)
			RETURNING id,reference`, aid).Scan(&rid, &ref)
		if err == nil {
			_, err = tx.ExecContext(ctx, `INSERT INTO sha_status_history(referral_id,new_status,changed_by,notes)
				VALUES($1,'NEW_REFERRAL',$2,$3)`, rid, uid, in.Reason)
		}
		if err == nil {
			err = enqueue(ctx, tx, rid, "INITIAL")
		}
		alert = true
	case st == "DECLINED":
		next, alert = "NEW_REFERRAL", true
	}
	if err == nil && next != "" {
		_, err = tx.ExecContext(ctx, `UPDATE sha_referrals SET status=$1 WHERE id=$2`, next, rid)
		if err == nil {
			_, err = tx.ExecContext(ctx, `INSERT INTO sha_status_history(referral_id,previous_status,new_status,changed_by,notes)
				VALUES($1,$2,$3,$4,$5)`, rid, st, next, uid, in.Reason)
		}
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		oops(w, err)
		return
	}
	if alert {
		publish(ref)
	}
	reply(w, 200, map[string]string{"preference": in.Preference, "referral_reference": ref})
}

func history(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		fail(w, 422, "invalid id")
		return
	}
	rows, err := db.QueryContext(r.Context(), `SELECT h.changed_at,COALESCE(u.username,'system'),h.new_status,h.notes
		FROM sha_status_history h LEFT JOIN users u ON u.id=h.changed_by WHERE h.referral_id=$1
		UNION ALL SELECT c.changed_at,u.username,'PAYMENT_'||c.new,c.reason FROM preference_changes c
		JOIN users u ON u.id=c.changed_by JOIN sha_referrals s ON s.admission_id=c.admission_id WHERE s.id=$1
		UNION ALL SELECT i.at,u.username,'CONTACT_'||i.kind,i.notes FROM sha_interactions i
		JOIN users u ON u.id=i.staff_id WHERE i.referral_id=$1
		ORDER BY 1`, id)
	if err != nil {
		oops(w, err)
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var at time.Time
		var by, event, notes string
		if err := rows.Scan(&at, &by, &event, &notes); err != nil {
			oops(w, err)
			return
		}
		out = append(out, map[string]any{"at": at, "by": by, "event": event, "notes": notes})
	}
	if err := rows.Err(); err != nil {
		oops(w, err)
		return
	}
	reply(w, 200, out)
}
