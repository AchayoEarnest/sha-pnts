package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// africasTalking uses the form-encoded /version1/messaging endpoint.
type africasTalking struct {
	endpoint, username, key, sender string
}

func newAfricasTalking(username, key, sender string) africasTalking {
	host := "https://api.africastalking.com"
	if username == "sandbox" {
		host = "https://api.sandbox.africastalking.com"
	}
	return africasTalking{host + "/version1/messaging", username, key, sender}
}

// international turns 07... or 01... into +254...
func international(phone string) string {
	if strings.HasPrefix(phone, "0") {
		return "+254" + phone[1:]
	}
	return phone
}

func (a africasTalking) Send(ctx context.Context, to, message string) (string, error) {
	form := url.Values{"username": {a.username}, "to": {international(to)}, "message": {message}}
	if a.sender != "" {
		form.Set("from", a.sender)
	}
	req, err := http.NewRequestWithContext(ctx, "POST", a.endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("apiKey", a.key)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return "", fmt.Errorf("provider returned HTTP %d", res.StatusCode)
	}
	var out struct {
		SMSMessageData struct {
			Recipients []struct {
				StatusCode int    `json:"statusCode"`
				MessageID  string `json:"messageId"`
			}
		}
	}
	if json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&out) != nil {
		return "", errors.New("unreadable provider response")
	}
	list := out.SMSMessageData.Recipients
	if len(list) == 0 {
		return "", errors.New("provider accepted no recipient")
	}
	if c := list[0].StatusCode; c < 100 || c > 102 {
		return "", fmt.Errorf("provider status code %d", c)
	}
	return list[0].MessageID, nil
}

// chooseProvider defaults to the mock so nothing is sent by accident.
func chooseProvider(env func(string) string) (Provider, error) {
	switch env("SMS_PROVIDER") {
	case "", "mock":
		return mockProvider{}, nil
	case "africastalking":
		if env("AT_USERNAME") == "" || env("AT_API_KEY") == "" {
			return nil, errors.New("AT_USERNAME and AT_API_KEY are required")
		}
		return newAfricasTalking(env("AT_USERNAME"), env("AT_API_KEY"), env("AT_SENDER_ID")), nil
	}
	return nil, errors.New("unknown SMS_PROVIDER")
}
