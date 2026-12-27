package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAfricasTalking(t *testing.T) {
	code := "101"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("apiKey") != "k" || r.FormValue("to") != "+254712345678" {
			t.Error("wrong request")
		}
		w.WriteHeader(201)
		w.Write([]byte(`{"SMSMessageData":{"Recipients":[{"statusCode":` + code + `,"messageId":"id1"}]}}`))
	}))
	defer srv.Close()
	p := africasTalking{endpoint: srv.URL, username: "u", key: "k"}
	if id, err := p.Send(context.Background(), "0712345678", "hi"); err != nil || id != "id1" {
		t.Fatal(id, err)
	}
	code = "403"
	if _, err := p.Send(context.Background(), "0712345678", "hi"); err == nil {
		t.Fatal("rejected message reported as sent")
	}
}
