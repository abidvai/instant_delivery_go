package service

import (
	"context"
	"encoding/json"
	"fmt"

	"instant_delivery_go/internal/domain"
	"instant_delivery_go/internal/repository"
	firebasepkg "instant_delivery_go/pkg/firebase"

	"firebase.google.com/go/v4/messaging"
	"github.com/google/uuid"
)

// NotificationService delivers FCM push notifications to user devices and
// persists every notification to the DB for in-app history.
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
	client, err := firebasepkg.NewMessagingClient()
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

// Send enqueues a push notification for async delivery. Non-blocking.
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

// GetNotifications returns paginated notification history for a user.
func (s *NotificationService) GetNotifications(userID string, limit, offset int) ([]domain.Notification, int64, error) {
	if limit <= 0 {
		limit = 20
	}
	return s.repo.GetNotifications(userID, limit, offset)
}

// MarkAsRead marks a single notification as read.
func (s *NotificationService) MarkAsRead(notifID, userID string) error {
	return s.repo.MarkAsRead(notifID, userID)
}

// MarkAllAsRead marks every unread notification for a user as read.
func (s *NotificationService) MarkAllAsRead(userID string) error {
	return s.repo.MarkAllAsRead(userID)
}

// GetUnreadCount returns the count of unread notifications for badge display.
func (s *NotificationService) GetUnreadCount(userID string) (int64, error) {
	return s.repo.GetUnreadCount(userID)
}

func (s *NotificationService) worker() {
	ctx := context.Background()
	for job := range s.queue {
		// Save to notification history DB (non-fatal on error)
		uid, err := uuid.Parse(job.UserID)
		if err == nil {
			dataJSON, _ := json.Marshal(job.Data)
			_ = s.repo.SaveNotification(&domain.Notification{
				UserID: uid,
				Title:  job.Title,
				Body:   job.Body,
				Data:   string(dataJSON),
			})
		}

		// Deliver via FCM to all registered device tokens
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
