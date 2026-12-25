package main

import (
	"database/sql"
	"net/http"
	"sync"
	"time"
)

// limiter allows max sign-in attempts per key in each window (kept in memory).
type limiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	seen   map[string]attempt
}
type attempt struct {
	n     int
	until time.Time
}

var logins = &limiter{max: 5, window: 15 * time.Minute, seen: map[string]attempt{}}

func (l *limiter) take(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	for k, a := range l.seen {
		if now.After(a.until) {
			delete(l.seen, k)
		}
	}
	a, ok := l.seen[key]
	if !ok {
		a.until = now.Add(l.window)
	}
	a.n++
	l.seen[key] = a
	return a.n <= l.max
}

func (l *limiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.seen, key)
}

// admit rejects disabled users at once and records who requested what.
func admit(w http.ResponseWriter, r *http.Request, c claims) bool {
	var active bool
	err := db.QueryRowContext(r.Context(), `SELECT active FROM users WHERE id=$1`, c.UID).Scan(&active)
	if err != nil && err != sql.ErrNoRows {
		oops(w, err)
		return false
	}
	if !active {
		fail(w, 401, "unauthorized")
		return false
	}
	// The screens poll these two every 15 seconds, so they are not logged.
	if r.Method == "GET" && (r.URL.Path == "/api/v1/ward/patients" || r.URL.Path == "/api/v1/discharge/alerts") {
		return true
	}
	// Paths hold only record IDs, never patient details.
	if _, err := db.ExecContext(r.Context(), `INSERT INTO audit_logs(user_id,method,path) VALUES($1,$2,$3)`,
		c.UID, r.Method, r.URL.Path); err != nil {
		oops(w, err)
		return false
	}
	return true
}
