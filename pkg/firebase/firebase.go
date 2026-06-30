package firebase

import (
	"context"
	"os"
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
		credPath := os.Getenv("FIREBASE_SERVICE_ACCOUNT_PATH")
		if credPath == "" {
			credPath = "config/firebase_service_account.json"
		}
		app, initErr = firebase.NewApp(context.Background(), nil, option.WithCredentialsFile(credPath))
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
