package service

import (
	"context"
	"fmt"
	"os"

	"instant_delivery_go/internal/repository"

	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/messaging"
	"google.golang.org/api/option"
)

// NotificationService delivers FCM push notifications to user devices.
// All sends are asynchronous: callers enqueue a job and return immediately;
// the single worker goroutine drains the queue and handles invalid-token cleanup.
type NotificationService struct {
	msgClient *messaging.Client
	repo      repository.NotificationRepo
	queue     chan pushJob
}

type pushJob struct {
	UserID string
	Title  string
	Body   string
	Data   map[string]string
}

func NewNotificationService(repo repository.NotificationRepo) (*NotificationService, error) {
	credPath := os.Getenv("FIREBASE_SERVICE_ACCOUNT_PATH")
	if credPath == "" {
		credPath = "config/firebase_service_account.json"
	}
	app, err := firebase.NewApp(context.Background(), nil, option.WithCredentialsFile(credPath))
	if err != nil {
		return nil, fmt.Errorf("firebase init: %w", err)
	}
	client, err := app.Messaging(context.Background())
	if err != nil {
		return nil, fmt.Errorf("firebase messaging client: %w", err)
	}
	svc := &NotificationService{
		msgClient: client,
		repo:      repo,
		queue:     make(chan pushJob, 1000),
	}
	go svc.worker()
	return svc, nil
}

// Send enqueues a push notification for async delivery. Non-blocking — if the
// queue is full (1000 in-flight jobs), the push is dropped with a warning.
func (s *NotificationService) Send(userID, title, body string, data map[string]string) {
	if s == nil {
		return
	}
	select {
	case s.queue <- pushJob{UserID: userID, Title: title, Body: body, Data: data}:
	default:
		fmt.Printf("[WARN] NotificationService: queue full, dropped push for user %s\n", userID)
	}
}

// RegisterToken persists an FCM registration token for a user's device.
func (s *NotificationService) RegisterToken(userID, token, platform string) error {
	return s.repo.UpsertDeviceToken(userID, token, platform)
}

// RemoveToken deletes a specific device token (e.g. on logout).
func (s *NotificationService) RemoveToken(token string) error {
	return s.repo.DeleteToken(token)
}

func (s *NotificationService) worker() {
	ctx := context.Background()
	for job := range s.queue {
		tokens, err := s.repo.GetTokensByUserID(job.UserID)
		if err != nil || len(tokens) == 0 {
			continue
		}
		for _, token := range tokens {
			_, err := s.msgClient.Send(ctx, &messaging.Message{
				Token: token,
				Notification: &messaging.Notification{
					Title: job.Title,
					Body:  job.Body,
				},
				Data: job.Data,
			})
			if err != nil && messaging.IsRegistrationTokenNotRegistered(err) {
				_ = s.repo.DeleteToken(token)
			}
		}
	}
}
