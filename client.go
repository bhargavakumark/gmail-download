package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

const gmailWriteAlias = "gmail-write"

type googleClientCredentials struct {
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
}

type googleTokenEntry struct {
	Alias        string    `json:"alias"`
	AccessToken  string    `json:"access_token"`
	TokenType    string    `json:"token_type"`
	RefreshToken string    `json:"refresh_token"`
	Expiry       time.Time `json:"expiry"`
}

type googleAccount struct {
	Account           string                  `json:"account"`
	ClientCredentials googleClientCredentials `json:"client_credentials"`
	Tokens            []googleTokenEntry      `json:"tokens"`
}

type googleConfig struct {
	Accounts []googleAccount `json:"accounts"`
}

func configPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	return filepath.Join(home, ".config", "google", "config.json"), nil
}

func refreshRejectCode(err error) (string, bool) {
	var re *oauth2.RetrieveError
	if !errors.As(err, &re) {
		return "", false
	}
	switch re.ErrorCode {
	case "invalid_grant", "invalid_client", "unauthorized_client", "deleted_client":
		return re.ErrorCode, true
	}
	return "", false
}

// getClient loads the gmail-write token for userID from
// ~/.config/google/config.json, forces one refresh, and returns an HTTP client.
// It never opens a browser and never writes the config file.
func getClient(userID string) (*http.Client, error) {
	if userID == "" {
		return nil, fmt.Errorf("GMAIL_USER is empty")
	}

	path, err := configPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read google config %s: %w", path, err)
	}

	var cfg googleConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse google config %s: %w", path, err)
	}

	var account *googleAccount
	var token *googleTokenEntry
	for i := range cfg.Accounts {
		a := &cfg.Accounts[i]
		for j := range a.Tokens {
			if a.Tokens[j].Alias != gmailWriteAlias {
				continue
			}
			if account != nil {
				return nil, fmt.Errorf("multiple %s tokens in %s; cannot pick account", gmailWriteAlias, path)
			}
			account = a
			token = &a.Tokens[j]
		}
	}
	if account == nil || token == nil {
		return nil, fmt.Errorf("no %s token in %s; run 'zerodha-trading auth setup --google-gmail-write --force'", gmailWriteAlias, path)
	}
	if account.Account != userID {
		return nil, fmt.Errorf("%s token belongs to account %q, but GMAIL_USER is %q", gmailWriteAlias, account.Account, userID)
	}
	if account.ClientCredentials.ClientID == "" || account.ClientCredentials.ClientSecret == "" {
		return nil, fmt.Errorf("account %q has no OAuth client credentials in %s", account.Account, path)
	}
	if token.RefreshToken == "" {
		return nil, fmt.Errorf("%s token for %q has no refresh token; run 'zerodha-trading auth setup --google-gmail-write --force'", gmailWriteAlias, userID)
	}

	oauthCfg := &oauth2.Config{
		ClientID:     account.ClientCredentials.ClientID,
		ClientSecret: account.ClientCredentials.ClientSecret,
		Endpoint:     google.Endpoint,
	}
	forced := &oauth2.Token{
		AccessToken:  token.AccessToken,
		TokenType:    token.TokenType,
		RefreshToken: token.RefreshToken,
		Expiry:       time.Unix(0, 0),
	}
	ctx := context.Background()
	src := oauthCfg.TokenSource(ctx, forced)
	if _, err := src.Token(); err != nil {
		if code, rejected := refreshRejectCode(err); rejected {
			return nil, fmt.Errorf("gmail auth failed: refresh token rejected by Google (%s); run 'zerodha-trading auth setup --google-gmail-write --force': %w", code, err)
		}
		return nil, fmt.Errorf("gmail token refresh failed: %w", err)
	}
	return oauth2.NewClient(ctx, src), nil
}
