package main

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
)

func list(w http.ResponseWriter, r *http.Request, query string, args ...any) {
	rows, err := db.QueryContext(r.Context(), query, args...)
	if err != nil {
		oops(w, err)
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id int
		var name, adm, dept, ref, status, note string
		var at time.Time
		if err := rows.Scan(&id, &name, &adm, &dept, &ref, &status, &note, &at); err != nil {
			oops(w, err)
			return
		}
		out = append(out, map[string]any{"id": id, "name": name, "admission_number": adm, "department": dept,
			"reference": ref, "status": status, "note": note, "at": at})
	}
	if err := rows.Err(); err != nil {
		oops(w, err)
		return
	}
	reply(w, 200, out)
}

const openCase = ` s.status NOT IN('COMPLETED','DECLINED') `

// wardPatients shows only the signed-in staff member's department.
func wardPatients(w http.ResponseWriter, r *http.Request) {
	list(w, r, `SELECT a.id,p.first_name||' '||p.last_name,a.admission_number,a.department,s.reference,s.status,
		COALESCE((SELECT action FROM ward_actions x WHERE x.admission_id=a.id ORDER BY x.id DESC LIMIT 1),''),a.created_at
		FROM admissions a JOIN patients p ON p.id=a.patient_id JOIN sha_referrals s ON s.admission_id=a.id
		JOIN users u ON u.id=$1 AND lower(u.department)=lower(a.department)
		WHERE`+openCase+`ORDER BY a.created_at`, r.Context().Value(ctxKey{}).(claims).UID)
}

// wardAction records follow-up. It flags cases only and never blocks a discharge.
func wardAction(w http.ResponseWriter, r *http.Request) {
	aid, idErr := strconv.Atoi(chi.URLParam(r, "id"))
	var in struct{ Action, Remarks string }
	if !decode(w, r, &in) {
		return
	}
	kind := map[string]string{"ASSISTANCE": "ASSISTANCE", "DISCHARGE": "DISCHARGE", "REMINDED": ""}
	alert, known := kind[in.Action]
	if idErr != nil || !known || len(in.Remarks) > 500 {
		fail(w, 422, "invalid action")
		return
	}
	ctx, uid := r.Context(), r.Context().Value(ctxKey{}).(claims).UID
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		oops(w, err)
		return
	}
	defer tx.Rollback()
	var ref string
	err = tx.QueryRowContext(ctx, `SELECT s.reference FROM admissions a JOIN sha_referrals s ON s.admission_id=a.id
		JOIN users u ON u.id=$1 AND lower(u.department)=lower(a.department)
		WHERE a.id=$2 AND`+openCase, uid, aid).Scan(&ref)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 404, "no open case for this patient in your department")
		return
	} else if err != nil {
		oops(w, err)
		return
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO ward_actions(admission_id,staff_id,action,remarks) VALUES($1,$2,$3,$4)`,
		aid, uid, in.Action, strings.TrimSpace(in.Remarks))
	if err == nil && alert != "" {
		var res sql.Result
		res, err = tx.ExecContext(ctx, `INSERT INTO desk_alerts(admission_id,kind,raised_by) VALUES($1,$2,$3)
			ON CONFLICT DO NOTHING`, aid, alert, uid)
		if err == nil && alert == "DISCHARGE" {
			if n, _ := res.RowsAffected(); n > 0 {
				err = notifyCoordinator(ctx, tx, aid)
			}
		}
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		oops(w, err)
		return
	}
	if alert != "" {
		publish(ref)
	}
	reply(w, 201, map[string]string{"action": in.Action})
}

func alerts(w http.ResponseWriter, r *http.Request) {
	list(w, r, `SELECT d.id,p.first_name||' '||p.last_name,a.admission_number,a.department,s.reference,s.status,d.kind,d.created_at
		FROM desk_alerts d JOIN admissions a ON a.id=d.admission_id JOIN patients p ON p.id=a.patient_id
		JOIN sha_referrals s ON s.admission_id=a.id WHERE d.resolved_at IS NULL AND`+openCase+`ORDER BY d.kind DESC,d.created_at`)
}

func resolveAlert(w http.ResponseWriter, r *http.Request) {
	id, idErr := strconv.Atoi(chi.URLParam(r, "id"))
	var in struct{ Resolution string }
	if !decode(w, r, &in) {
		return
	}
	if idErr != nil || strings.TrimSpace(in.Resolution) == "" {
		fail(w, 422, "a resolution or reason is required")
		return
	}
	res, err := db.ExecContext(r.Context(), `UPDATE desk_alerts SET resolved_at=now(),resolved_by=$1,resolution=$2
		WHERE id=$3 AND resolved_at IS NULL`, r.Context().Value(ctxKey{}).(claims).UID, in.Resolution, id)
	if err != nil {
		oops(w, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		fail(w, 404, "open alert not found")
		return
	}
	reply(w, 200, map[string]string{"status": "resolved"})
}
