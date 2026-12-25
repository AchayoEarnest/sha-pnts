package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestAccessControl(t *testing.T) {
	secret = []byte(strings.Repeat("t", 32))
	h := allow(func(http.ResponseWriter, *http.Request) { t.Fatal("handler must not run") }, "sha_officer")
	clerk := claims{UID: 1, Role: "clerk"}
	clerk.ExpiresAt = jwt.NewNumericDate(time.Now().Add(time.Minute))
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, clerk).SignedString(secret)
	if err != nil {
		t.Fatal(err)
	}
	for header, want := range map[string]int{"": 401, "Bearer nonsense": 401, "Bearer " + token: 403} {
		r := httptest.NewRequest("GET", "/", nil)
		r.Header.Set("Authorization", header)
		w := httptest.NewRecorder()
		h(w, r)
		if w.Code != want {
			t.Errorf("got %d, want %d", w.Code, want)
		}
	}
}

func TestLimiter(t *testing.T) {
	l := &limiter{max: 2, window: time.Minute, seen: map[string]attempt{}}
	if !l.take("a") || !l.take("a") || l.take("a") || !l.take("b") {
		t.Fatal("limit not applied per key")
	}
	l.reset("a")
	if !l.take("a") {
		t.Fatal("reset failed")
	}
}

func TestInput(t *testing.T) {
	for phone, want := range map[string]bool{"0712345678": true, "+254112345678": true, "12345": false, "0812345678": false} {
		if phoneRe.MatchString(phone) != want {
			t.Errorf("phone %q", phone)
		}
	}
	if safe("=1+1") != "'=1+1" || safe("ADM-1") != "ADM-1" || safe("") != "" {
		t.Error("CSV escaping")
	}
	for kind, text := range templates {
		if strings.Count(text, "%s") != 2 {
			t.Errorf("template %s needs name and reference", kind)
		}
	}
}
