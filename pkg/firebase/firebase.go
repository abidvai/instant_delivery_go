package firebase

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"

	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/auth"
	"firebase.google.com/go/v4/messaging"
	"google.golang.org/api/option"
)

var (
	once    sync.Once
	app     *firebase.App
	initErr error
)

func getApp() (*firebase.App, error) {
	once.Do(func() {
		projectID := os.Getenv("FIREBASE_PROJECT_ID")
		clientEmail := os.Getenv("FIREBASE_CLIENT_EMAIL")
		privateKey := os.Getenv("FIREBASE_PRIVATE_KEY")

		if projectID != "" && clientEmail != "" && privateKey != "" {
			// Replace escaped newlines with actual newlines in case it's passed as a literal \n string
			privateKey = strings.ReplaceAll(privateKey, "\\n", "\n")
			jsonStr := fmt.Sprintf(`{
				"type": "service_account",
				"project_id": "%s",
				"private_key": "%s",
				"client_email": "%s",
				"token_uri": "https://oauth2.googleapis.com/token"
			}`, projectID, privateKey, clientEmail)
			app, initErr = firebase.NewApp(context.Background(), nil, option.WithCredentialsJSON([]byte(jsonStr)))
		} else {
			credPath := "config/firebase_service_account.json"
			app, initErr = firebase.NewApp(context.Background(), nil, option.WithCredentialsFile(credPath))
		}
	})
	return app, initErr
}

func NewMessagingClient() (*messaging.Client, error) {
	a, err := getApp()
	if err != nil {
		return nil, err
	}
	return a.Messaging(context.Background())
}

func NewAuthClient() (*auth.Client, error) {
	a, err := getApp()
	if err != nil {
		return nil, err
	}
	return a.Auth(context.Background())
}
