package main

import (
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
)

func listUsers(w http.ResponseWriter, r *http.Request) {
	var out []byte
	err := db.QueryRowContext(r.Context(), `SELECT COALESCE(json_agg(json_build_object('id',id,'username',username,
		'role',role,'department',department,'active',active) ORDER BY username),'[]') FROM users`).Scan(&out)
	if err != nil {
		oops(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(out)
}

func createUser(w http.ResponseWriter, r *http.Request) {
	var in struct{ Username, Password, Role, Department string }
	if !decode(w, r, &in) {
		return
	}
	roles := []string{"admin", "clerk", "sha_officer", "ward", "management"}
	// bcrypt only uses the first 72 bytes.
	if strings.TrimSpace(in.Username) == "" || len(in.Password) < 10 || len(in.Password) > 72 || !slices.Contains(roles, in.Role) {
		fail(w, 422, "username, role and a password of 10 to 72 characters are required")
		return
	}
	_, err := db.ExecContext(r.Context(), `INSERT INTO users(username,password_hash,role,department)
		VALUES($1,crypt($2,gen_salt('bf',12)),$3,$4)`, strings.TrimSpace(in.Username), in.Password, in.Role, in.Department)
	if err != nil {
		oops(w, err)
		return
	}
	reply(w, 201, map[string]string{"status": "created"})
}

func setActive(w http.ResponseWriter, r *http.Request) {
	id, idErr := strconv.Atoi(chi.URLParam(r, "id"))
	var in struct{ Active bool }
	if !decode(w, r, &in) {
		return
	}
	if idErr != nil || id == r.Context().Value(ctxKey{}).(claims).UID {
		fail(w, 422, "you cannot change your own account")
		return
	}
	if _, err := db.ExecContext(r.Context(), `UPDATE users SET active=$1 WHERE id=$2`, in.Active, id); err != nil {
		oops(w, err)
		return
	}
	reply(w, 200, map[string]bool{"active": in.Active})
}
