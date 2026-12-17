package main

import (
	"context"
	"encoding/json"
	"log"
	"os"

	"google.golang.org/api/gmail/v1"
	"google.golang.org/api/option"
)

type Config struct {
	LabelActions []LabelAction `json:"label_actions"`
}

func loadConfig(filename string) (*Config, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, err
	}

	var config Config
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, err
	}

	return &config, nil
}

func main() {
	userID := os.Getenv("GMAIL_USER")
	if userID == "" {
		log.Fatalf("Env variable GMAIL_USER not set")
	}

	actionFile := os.Getenv("GMAIL_ACTION_CONFIG")
	if actionFile == "" {
		log.Fatalf("Env variable GMAIL_ACTION_CONFIG not set")
	}

	ctx := context.Background()

	actionConfig, err := loadConfig(actionFile)
	if err != nil {
		log.Fatalf("Unable to load config file: %v", err)
	}
	client, err := getClient(userID)
	if err != nil {
		log.Fatalf("Unable to authenticate Gmail: %v", err)
	}

	// Creating the gmail service.
	svc, err := gmail.NewService(ctx, option.WithHTTPClient(client))
	if err != nil {
		log.Fatalf("Unable to create gmail service: %v", err)
	}

	for _, labelAction := range actionConfig.LabelActions {
		if err := processEmails(svc, userID, labelAction); err != nil {
			log.Fatalf("Failed to process label %s: %v", labelAction.Label, err)
		}
	}
}
