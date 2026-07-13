package user

import (
	"net/http"
	"strconv"

	"instant_delivery_go/internal/service"
	"instant_delivery_go/pkg/response"

	"github.com/gin-gonic/gin"
)

type NotificationHandler struct {
	notifService *service.NotificationService
}

func NewNotificationHandler(notifService *service.NotificationService) *NotificationHandler {
	return &NotificationHandler{notifService: notifService}
}

type registerTokenRequest struct {
	Token    string `json:"token" binding:"required"`
	Platform string `json:"platform" binding:"required,oneof=android ios web"`
}

// RegisterDeviceToken stores an FCM token so the server can push to this device.
// PUT /api/user/device-token
func (h *NotificationHandler) RegisterDeviceToken(c *gin.Context) {
	userID, _ := c.Get("user_id")
	var req registerTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}
	if err := h.notifService.RegisterToken(userID.(string), req.Token, req.Platform); err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to register device token", nil)
		return
	}
	response.Success(c, http.StatusOK, "Device token registered", nil)
}

// RemoveDeviceToken deletes an FCM token (call on logout or token refresh).
// DELETE /api/user/device-token
func (h *NotificationHandler) RemoveDeviceToken(c *gin.Context) {
	var req struct {
		Token string `json:"token" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}
	if err := h.notifService.RemoveToken(req.Token); err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to remove device token", nil)
		return
	}
	response.Success(c, http.StatusOK, "Device token removed", nil)
}

// GetNotifications returns the user's notification history (paginated).
// GET /api/user/notifications
func (h *NotificationHandler) GetNotifications(c *gin.Context) {
	userID, _ := c.Get("user_id")
	limit := 20
	offset := 0
	if l := c.Query("limit"); l != "" {
		if v, err := strconv.Atoi(l); err == nil && v > 0 {
			limit = v
		}
	}
	if o := c.Query("offset"); o != "" {
		if v, err := strconv.Atoi(o); err == nil && v >= 0 {
			offset = v
		}
	}
	notifs, total, err := h.notifService.GetNotifications(userID.(string), limit, offset)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to fetch notifications", nil)
		return
	}
	response.Success(c, http.StatusOK, "Notifications fetched successfully", gin.H{
		"notifications": notifs,
		"total":         total,
		"limit":         limit,
		"offset":        offset,
	})
}

// MarkAsRead marks a single notification as read.
// PUT /api/user/notifications/:id/read
func (h *NotificationHandler) MarkAsRead(c *gin.Context) {
	userID, _ := c.Get("user_id")
	notifID := c.Param("id")
	if err := h.notifService.MarkAsRead(notifID, userID.(string)); err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to mark as read", nil)
		return
	}
	response.Success(c, http.StatusOK, "Notification marked as read", nil)
}

// MarkAllAsRead marks all notifications as read.
// PUT /api/user/notifications/read-all
func (h *NotificationHandler) MarkAllAsRead(c *gin.Context) {
	userID, _ := c.Get("user_id")
	if err := h.notifService.MarkAllAsRead(userID.(string)); err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to mark all as read", nil)
		return
	}
	response.Success(c, http.StatusOK, "All notifications marked as read", nil)
}

// GetUnreadCount returns the unread notification count for badge display.
// GET /api/user/notifications/unread-count
func (h *NotificationHandler) GetUnreadCount(c *gin.Context) {
	userID, _ := c.Get("user_id")
	count, err := h.notifService.GetUnreadCount(userID.(string))
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to get unread count", nil)
		return
	}
	response.Success(c, http.StatusOK, "Unread count fetched", gin.H{"unread_count": count})
}

// DeleteNotification deletes a single notification.
// DELETE /api/user/notifications/:id
func (h *NotificationHandler) DeleteNotification(c *gin.Context) {
	userID, _ := c.Get("user_id")
	if err := h.notifService.DeleteNotification(c.Param("id"), userID.(string)); err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to delete notification", nil)
		return
	}
	response.Success(c, http.StatusOK, "Notification deleted", nil)
}

// DeleteAllNotifications deletes all notifications for the user.
// DELETE /api/user/notifications
func (h *NotificationHandler) DeleteAllNotifications(c *gin.Context) {
	userID, _ := c.Get("user_id")
	if err := h.notifService.DeleteAllNotifications(userID.(string)); err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to delete notifications", nil)
		return
	}
	response.Success(c, http.StatusOK, "All notifications deleted", nil)
}
