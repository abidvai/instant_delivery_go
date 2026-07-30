package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"instant_delivery_go/internal/domain"
	"instant_delivery_go/internal/repository"
	"instant_delivery_go/pkg/cache"
	firebasepkg "instant_delivery_go/pkg/firebase"

	"firebase.google.com/go/v4/messaging"
	"github.com/google/uuid"
)

const notifCacheTTL = 2 * time.Minute

func notifCacheKey(userID string, limit, offset int) string {
	return fmt.Sprintf("notifs:%s:%d:%d", userID, limit, offset)
}

func unreadCountCacheKey(userID string) string {
	return "notifs:unread:" + userID
}

func invalidateNotifCache(userID string) {
	// Delete unread count key + all paginated list keys for this user
	// We use a pattern-style delete: since we can't know all limit/offset
	// combinations, we store a generation counter instead.
	// Simple approach: delete the common page sizes used by clients.
	keys := []string{
		unreadCountCacheKey(userID),
		notifCacheKey(userID, 20, 0),
		notifCacheKey(userID, 10, 0),
		notifCacheKey(userID, 5, 0),
	}
	cache.Delete(keys...)
}

// NotifType controls which preference gate a notification passes through.
// "order" → order_updates, "promotion" → promotions, "system" → always sends.
type NotifType string

const (
	NotifTypeOrder     NotifType = "order"
	NotifTypePromotion NotifType = "promotion"
	NotifTypeSystem    NotifType = "system"
)

// NotificationService delivers FCM push notifications to user devices and
// persists every notification to the DB for in-app history.
type NotificationService struct {
	msgClient *messaging.Client
	repo      repository.NotificationRepo
	userRepo  repository.UserRepo
	queue     chan pushJob
}

type pushJob struct {
	UserID string
	Type   NotifType
	Title  string
	Body   string
	Data   map[string]string
}

func NewNotificationService(repo repository.NotificationRepo, userRepo repository.UserRepo) (*NotificationService, error) {
	client, err := firebasepkg.NewMessagingClient()
	if err != nil {
		fmt.Printf("[WARN] FCM push notifications disabled, DB history still active: %v\n", err)
	}
	svc := &NotificationService{
		msgClient: client,
		repo:      repo,
		userRepo:  userRepo,
		queue:     make(chan pushJob, 1000),
	}
	go svc.worker()
	return svc, nil
}

// Send enqueues a push notification for async delivery. Non-blocking.
// notifType controls preference gating — use NotifTypeSystem for critical alerts.
func (s *NotificationService) Send(userID string, notifType NotifType, title, body string, data map[string]string) {
	if s == nil {
		return
	}
	select {
	case s.queue <- pushJob{UserID: userID, Type: notifType, Title: title, Body: body, Data: data}:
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
	type cached struct {
		Items []domain.Notification
		Total int64
	}
	if v, ok := cache.Get[cached](notifCacheKey(userID, limit, offset)); ok {
		return v.Items, v.Total, nil
	}
	items, total, err := s.repo.GetNotifications(userID, limit, offset)
	if err == nil {
		cache.Set(notifCacheKey(userID, limit, offset), cached{Items: items, Total: total}, notifCacheTTL)
	}
	return items, total, err
}

// MarkAsRead marks a single notification as read.
func (s *NotificationService) MarkAsRead(notifID, userID string) error {
	err := s.repo.MarkAsRead(notifID, userID)
	if err == nil {
		invalidateNotifCache(userID)
	}
	return err
}

// MarkAllAsRead marks every unread notification for a user as read.
func (s *NotificationService) MarkAllAsRead(userID string) error {
	err := s.repo.MarkAllAsRead(userID)
	if err == nil {
		invalidateNotifCache(userID)
	}
	return err
}

func (s *NotificationService) DeleteNotification(notifID, userID string) error {
	err := s.repo.DeleteNotification(notifID, userID)
	if err == nil {
		invalidateNotifCache(userID)
	}
	return err
}

func (s *NotificationService) DeleteAllNotifications(userID string) error {
	err := s.repo.DeleteAllNotifications(userID)
	if err == nil {
		invalidateNotifCache(userID)
	}
	return err
}

// GetUnreadCount returns the count of unread notifications for badge display.
func (s *NotificationService) GetUnreadCount(userID string) (int64, error) {
	if v, ok := cache.Get[int64](unreadCountCacheKey(userID)); ok {
		return *v, nil
	}
	count, err := s.repo.GetUnreadCount(userID)
	if err == nil {
		cache.Set(unreadCountCacheKey(userID), count, notifCacheTTL)
	}
	return count, err
}

func (s *NotificationService) worker() {
	ctx := context.Background()
	for job := range s.queue {
		// Check user notification preferences before sending
		if job.Type != NotifTypeSystem && s.userRepo != nil {
			if user, err := s.userRepo.GetUserByID(job.UserID); err == nil && user != nil {
				prefs := user.NotificationPreferences
				switch job.Type {
				case NotifTypeOrder:
					if !prefs.OrderUpdates {
						continue
					}
				case NotifTypePromotion:
					if !prefs.Promotions {
						continue
					}
				}
			}
		}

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
			invalidateNotifCache(job.UserID)
		}

		// Deliver via FCM to all registered device tokens
		if s.msgClient != nil {
			tokens, err := s.repo.GetTokensByUserID(job.UserID)
			if err == nil && len(tokens) > 0 {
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
	}
}
