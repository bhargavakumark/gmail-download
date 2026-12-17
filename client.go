package main

import (
	"context"
	"fmt"
	"net/http"

	"github.com/bhargavakumark/auth-config/googleauth"
)

// getClient returns an HTTP client for the gmail-write token of userID from
// ~/.config/google/config.json. It never opens a browser.
func getClient(userID string) (*http.Client, error) {
	if userID == "" {
		return nil, fmt.Errorf("GMAIL_USER is empty")
	}
	client, err := googleauth.Client(context.Background(), userID, googleauth.TokenAliasGoogleGmailWrite)
	if err != nil {
		return nil, err
	}
	return client, nil
}
