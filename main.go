package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"
)

var (
	db       *sql.DB
	secret   []byte
	phoneRe  = regexp.MustCompile(`^(\+254|0)[17]\d{8}$`)
	statuses = []string{"AWAITING_VISIT", "VISITED", "PROCESSING", "DOCUMENTATION_REQUIRED",
		"VERIFICATION_PENDING", "COMPLETED", "ESCALATED", "DECLINED"}
	mu   sync.Mutex
	subs = map[chan string]bool{}
)

type claims struct {
	UID  int    `json:"uid"`
	Role string `json:"role"`
	jwt.RegisteredClaims
}
type ctxKey struct{}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, code int, msg string) { reply(w, code, map[string]string{"error": msg}) }
func oops(w http.ResponseWriter, err error) {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		fail(w, 409, "record already exists")
		return
	}
	// Log the code only: error details can contain patient data.
	if pg != nil {
		log.Println("database error", pg.Code)
	} else {
		log.Println("internal error")
	}
	fail(w, 500, "internal error")
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil {
		fail(w, 400, "invalid request body")
		return false
	}
	return true
}

func login(w http.ResponseWriter, r *http.Request) {
	var in struct{ Username, Password string }
	if !decode(w, r, &in) {
		return
	}
	key := strings.ToLower(in.Username)
	if !logins.take(key) {
		fail(w, 429, "too many attempts, try again in 15 minutes")
		return
	}
	var c claims
	err := db.QueryRowContext(r.Context(), `SELECT id,role FROM users WHERE username=$1 AND active
		AND password_hash=crypt($2,password_hash)`, in.Username, in.Password).Scan(&c.UID, &c.Role)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 401, "invalid credentials")
		return
	} else if err != nil {
		oops(w, err)
		return
	}
	logins.reset(key)
	c.ExpiresAt = jwt.NewNumericDate(time.Now().Add(30 * time.Minute))
	t, err := jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(secret)
	if err != nil {
		oops(w, err)
		return
	}
	reply(w, 200, map[string]string{"token": t, "role": c.Role})
}

func allow(h http.HandlerFunc, roles ...string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var c claims
		_, err := jwt.ParseWithClaims(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), &c,
			func(*jwt.Token) (any, error) { return secret, nil },
			jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())
		if err != nil {
			fail(w, 401, "unauthorized")
		} else if !slices.Contains(roles, c.Role) {
			fail(w, 403, "forbidden")
		} else if admit(w, r, c) {
			h(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, c)))
		}
	}
}

func publish(msg string) {
	mu.Lock()
	defer mu.Unlock()
	for ch := range subs {
		select {
		case ch <- msg:
		default:
		}
	}
}

func register(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PatientNumber   string `json:"patient_number"`
		AdmissionNumber string `json:"admission_number"`
		FirstName       string `json:"first_name"`
		LastName        string `json:"last_name"`
		Phone           string `json:"phone"`
		Department      string `json:"department"`
		Preference      string `json:"preference"`
		SMSConsent      bool   `json:"sms_consent"`
		extraFields
	}
	if !decode(w, r, &in) {
		return
	}
	for _, s := range []string{in.PatientNumber, in.AdmissionNumber, in.FirstName, in.LastName, in.Department} {
		if strings.TrimSpace(s) == "" {
			fail(w, 422, "patient, admission, name and department fields are required")
			return
		}
	}
	if !slices.Contains([]string{"SHA", "CASH", "ASSISTANCE"}, in.Preference) {
		fail(w, 422, "preference must be SHA, CASH or ASSISTANCE")
		return
	}
	if (in.Phone != "" && !phoneRe.MatchString(in.Phone)) || (in.SMSConsent && in.Phone == "") {
		fail(w, 422, "valid Kenyan mobile number required")
		return
	}
	if msg := in.problem(); msg != "" {
		fail(w, 422, msg)
		return
	}
	ctx, uid := r.Context(), r.Context().Value(ctxKey{}).(claims).UID
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		oops(w, err)
		return
	}
	defer tx.Rollback()
	var pid, aid, rid int
	var ref string
	// Existing patients are reused; their stored name is never overwritten.
	err = tx.QueryRowContext(ctx, `INSERT INTO patients(patient_number,first_name,last_name,phone)
		VALUES($1,$2,$3,$4) ON CONFLICT(patient_number) DO UPDATE
		SET phone=COALESCE(NULLIF(EXCLUDED.phone,''),patients.phone) RETURNING id`,
		in.PatientNumber, in.FirstName, in.LastName, in.Phone).Scan(&pid)
	if err == nil {
		err = tx.QueryRowContext(ctx, `INSERT INTO admissions(admission_number,patient_id,department,preference,
			sms_consent,consent_at,consent_source,created_by) VALUES($1,$2,$3,$4,$5,
			CASE WHEN $5 THEN now() END, CASE WHEN $5 THEN 'registration_desk' END,$6) RETURNING id`,
			in.AdmissionNumber, pid, in.Department, in.Preference, in.SMSConsent, uid).Scan(&aid)
	}
	if err == nil {
		err = in.extraFields.save(ctx, tx, pid, aid)
	}
	if err == nil && in.Preference != "CASH" {
		err = tx.QueryRowContext(ctx, `INSERT INTO sha_referrals(reference,admission_id) VALUES(
			'SHA-'||to_char(now() AT TIME ZONE 'Africa/Nairobi','YYYY')||'-'||lpad(nextval('sha_ref_seq')::text,6,'0'),$1)
			RETURNING id,reference`, aid).Scan(&rid, &ref)
		if err == nil {
			_, err = tx.ExecContext(ctx, `INSERT INTO sha_status_history(referral_id,new_status,changed_by,notes)
				VALUES($1,'NEW_REFERRAL',$2,'Created at registration')`, rid, uid)
		}
		if err == nil && in.SMSConsent {
			err = enqueue(ctx, tx, rid, "INITIAL")
		}
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		oops(w, err)
		return
	}
	if ref != "" {
		publish(ref)
	}
	reply(w, 201, map[string]any{"admission_id": aid, "referral_reference": ref})
}

func queue(w http.ResponseWriter, r *http.Request) {
	rows, err := db.QueryContext(r.Context(), `SELECT s.id,s.reference,s.status,a.preference,
		p.first_name||' '||p.last_name,p.patient_number,a.admission_number,p.phone,concat_ws(', ',a.department,NULLIF(a.ward,'')),s.created_at,COALESCE(u.username,'')
		FROM sha_referrals s JOIN admissions a ON a.id=s.admission_id JOIN patients p ON p.id=a.patient_id
		LEFT JOIN users u ON u.id=s.assigned_to WHERE s.status NOT IN('COMPLETED','DECLINED') ORDER BY s.created_at DESC`)
	if err != nil {
		oops(w, err)
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id int
		var ref, st, pref, name, pn, an, phone, dept, officer string
		var at time.Time
		if err := rows.Scan(&id, &ref, &st, &pref, &name, &pn, &an, &phone, &dept, &at, &officer); err != nil {
			oops(w, err)
			return
		}
		out = append(out, map[string]any{"id": id, "reference": ref, "status": st, "preference": pref, "name": name,
			"patient_number": pn, "admission_number": an, "phone": phone, "department": dept, "created_at": at, "assigned": officer})
	}
	if err := rows.Err(); err != nil {
		oops(w, err)
		return
	}
	reply(w, 200, out)
}

func setStatus(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	var in struct{ Status, Notes string }
	if !decode(w, r, &in) {
		return
	}
	if err != nil || !slices.Contains(statuses, in.Status) || strings.TrimSpace(in.Notes) == "" {
		fail(w, 422, "valid id, status and notes are required")
		return
	}
	ctx := r.Context()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		oops(w, err)
		return
	}
	defer tx.Rollback()
	var old string
	err = tx.QueryRowContext(ctx, `SELECT status FROM sha_referrals WHERE id=$1 FOR UPDATE`, id).Scan(&old)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 404, "referral not found")
		return
	} else if err != nil {
		oops(w, err)
		return
	}
	if old == in.Status || old == "COMPLETED" || old == "DECLINED" || (in.Status == "COMPLETED" && old != "VERIFICATION_PENDING") {
		fail(w, 409, "status change not allowed from "+old)
		return
	}
	_, err = tx.ExecContext(ctx, `UPDATE sha_referrals SET status=$1 WHERE id=$2`, in.Status, id)
	if err == nil {
		_, err = tx.ExecContext(ctx, `INSERT INTO sha_status_history(referral_id,previous_status,new_status,changed_by,notes)
			VALUES($1,$2,$3,$4,$5)`, id, old, in.Status, ctx.Value(ctxKey{}).(claims).UID, in.Notes)
	}
	sms := map[string]string{"PROCESSING": "PROCESSING", "DOCUMENTATION_REQUIRED": "DOCUMENTATION", "COMPLETED": "COMPLETED"}[in.Status]
	if err == nil && sms != "" {
		err = enqueue(ctx, tx, id, sms)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		oops(w, err)
		return
	}
	reply(w, 200, map[string]string{"status": in.Status})
}

func events(w http.ResponseWriter, r *http.Request) {
	f, ok := w.(http.Flusher)
	if !ok {
		fail(w, 500, "streaming unsupported")
		return
	}
	ch := make(chan string, 16)
	mu.Lock()
	subs[ch] = true
	mu.Unlock()
	defer func() { mu.Lock(); delete(subs, ch); mu.Unlock() }()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	fmt.Fprint(w, ": connected\n\n")
	f.Flush()
	// Close after 5 minutes so clients must re-authenticate on reconnect.
	end := time.After(5 * time.Minute)
	for {
		select {
		case ref := <-ch:
			fmt.Fprintf(w, "event: referral\ndata: %s\n\n", ref)
			f.Flush()
		case <-end:
			return
		case <-r.Context().Done():
			return
		}
	}
}

func main() {
	secret = []byte(os.Getenv("JWT_SECRET"))
	if len(secret) < 32 {
		log.Fatal("JWT_SECRET must be at least 32 characters")
	}
	var err error
	if db, err = sql.Open("pgx", os.Getenv("DATABASE_URL")); err != nil {
		log.Fatal("database configuration error")
	}
	r := chi.NewRouter()
	r.Post("/api/v1/auth/login", login)
	r.Post("/api/v1/admissions", allow(register, "clerk"))
	r.Get("/api/v1/sha/referrals", allow(queue, "sha_officer"))
	r.Put("/api/v1/sha/referrals/{id}/status", allow(setStatus, "sha_officer"))
	r.Get("/api/v1/sha/events", allow(events, "sha_officer"))
	r.Get("/api/v1/notifications", allow(deliveries, "sha_officer"))
	r.Post("/api/v1/patients/search", allow(search, "clerk", "sha_officer"))
	r.Put("/api/v1/admissions/{id}/payment-preference", allow(changePreference, "clerk", "sha_officer"))
	r.Get("/api/v1/sha/referrals/{id}/history", allow(history, "sha_officer"))
	r.Get("/api/v1/ward/patients", allow(wardPatients, "ward"))
	r.Post("/api/v1/admissions/{id}/ward-actions", allow(wardAction, "ward"))
	r.Get("/api/v1/discharge/alerts", allow(alerts, "sha_officer"))
	r.Put("/api/v1/discharge/alerts/{id}/resolve", allow(resolveAlert, "sha_officer"))
	r.Get("/api/v1/dashboard/management", allow(management, "management"))
	r.Get("/api/v1/reports/unresolved-cases", allow(unresolvedCSV, "management"))
	r.Get("/api/v1/users", allow(listUsers, "admin"))
	r.Post("/api/v1/users", allow(createUser, "admin"))
	r.Put("/api/v1/users/{id}/active", allow(setActive, "admin"))
	r.Post("/api/v1/sha/referrals/{id}/assign", allow(assign, "sha_officer"))
	r.Post("/api/v1/sha/referrals/{id}/interactions", allow(interact, "sha_officer"))
	r.Get("/api/v1/settings", allow(getSettings, "admin"))
	r.Put("/api/v1/settings", allow(putSettings, "admin"))
	startWorker()
	s := &http.Server{Addr: ":8080", Handler: r, ReadHeaderTimeout: 5 * time.Second}
	log.Println("API running on port 8080. Leave this window open.")
	log.Fatal(s.ListenAndServe())
}
