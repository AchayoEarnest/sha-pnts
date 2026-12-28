package main

import (
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
)

// record writes an interaction only while the referral is still open.
const record = `INSERT INTO sha_interactions(referral_id,staff_id,kind,notes)
	SELECT id,$2,$3,$4 FROM sha_referrals WHERE id=$1 AND status NOT IN('COMPLETED','DECLINED')`

func assign(w http.ResponseWriter, r *http.Request) {
	id, idErr := strconv.Atoi(chi.URLParam(r, "id"))
	var in struct{ Mine bool }
	if !decode(w, r, &in) {
		return
	}
	if idErr != nil {
		fail(w, 422, "invalid id")
		return
	}
	ctx, uid := r.Context(), r.Context().Value(ctxKey{}).(claims).UID
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		oops(w, err)
		return
	}
	defer tx.Rollback()
	note, query := "Took the case", `UPDATE sha_referrals SET assigned_to=$2 WHERE id=$1 AND status NOT IN('COMPLETED','DECLINED')`
	if !in.Mine {
		note, query = "Released the case", `UPDATE sha_referrals SET assigned_to=NULL WHERE id=$1 AND assigned_to=$2
			AND status NOT IN('COMPLETED','DECLINED')`
	}
	res, err := tx.ExecContext(ctx, query, id, uid)
	if err != nil {
		oops(w, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		fail(w, 409, "this case cannot be changed, refresh the list")
		return
	}
	_, err = tx.ExecContext(ctx, record, id, uid, "ASSIGNMENT", note)
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		oops(w, err)
		return
	}
	reply(w, 200, map[string]bool{"mine": in.Mine})
}

func interact(w http.ResponseWriter, r *http.Request) {
	id, idErr := strconv.Atoi(chi.URLParam(r, "id"))
	var in struct{ Kind, Notes string }
	if !decode(w, r, &in) {
		return
	}
	notes := strings.TrimSpace(in.Notes)
	if idErr != nil || !slices.Contains([]string{"CALL", "VISIT", "ASSISTANCE", "NOTE"}, in.Kind) || notes == "" || len(notes) > 1000 {
		fail(w, 422, "a type and a note of up to 1000 characters are required")
		return
	}
	res, err := db.ExecContext(r.Context(), record, id, r.Context().Value(ctxKey{}).(claims).UID, in.Kind, notes)
	if err != nil {
		oops(w, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		fail(w, 409, "this case is closed or does not exist")
		return
	}
	reply(w, 201, map[string]string{"status": "recorded"})
}
