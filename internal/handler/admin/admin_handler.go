package admin

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"instant_delivery_go/internal/domain"
	"instant_delivery_go/internal/repository"
	"instant_delivery_go/internal/service"
	"instant_delivery_go/pkg/response"
	"instant_delivery_go/pkg/sms"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type AdminHandler struct {
	configRepo    repository.ConfigRepo
	analyticsRepo repository.AnalyticsRepo
	auditRepo     repository.AuditLogRepo
	userRepo      repository.UserRepo
	notifService  *service.NotificationService
	promoService  *service.PromoService
}

func NewAdminHandler(configRepo repository.ConfigRepo, analyticsRepo repository.AnalyticsRepo, auditRepo repository.AuditLogRepo, userRepo repository.UserRepo, notifService *service.NotificationService, promoService *service.PromoService) *AdminHandler {
	return &AdminHandler{configRepo: configRepo, analyticsRepo: analyticsRepo, auditRepo: auditRepo, userRepo: userRepo, notifService: notifService, promoService: promoService}
}

// logAction records an admin action for the audit trail. Failures are
// logged server-side but never block the actual admin action — see
// AuditLogRepository.Create.
func (h *AdminHandler) logAction(c *gin.Context, action, targetType, targetID, before, after string) {
	adminIDStr, exists := c.Get("user_id")
	if !exists {
		return
	}
	adminID, err := uuid.Parse(adminIDStr.(string))
	if err != nil {
		return
	}
	_ = h.auditRepo.Create(&domain.AdminAuditLog{
		AdminID:     adminID,
		Action:      action,
		TargetType:  targetType,
		TargetID:    targetID,
		BeforeValue: before,
		AfterValue:  after,
	})
}

// GetConfigs returns all system config key-value pairs.
// GET /api/admin/configs
func (h *AdminHandler) GetConfigs(c *gin.Context) {
	role, _ := c.Get("role")
	if role.(string) != "admin" {
		response.Error(c, http.StatusForbidden, "Only admins can view system configs", nil)
		return
	}

	keys := []string{
		domain.ConfigMaxConcurrentOrders,
		domain.ConfigRouteProximityMeters,
		domain.ConfigCancelWindowMinutes,
		domain.ConfigCancelFeeBDT,
		domain.ConfigMaxCancelsPerWeek,
		domain.ConfigBaseFareBDT,
		domain.ConfigPerKmRateBDT,
	}

	result, err := h.configRepo.GetAllConfigs(keys)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to fetch configs", err.Error())
		return
	}

	response.Success(c, http.StatusOK, "System configs fetched", result)
}

// UpdateConfig updates a single system config value.
// PUT /api/admin/configs/:key
func (h *AdminHandler) UpdateConfig(c *gin.Context) {
	role, _ := c.Get("role")
	if role.(string) != "admin" {
		response.Error(c, http.StatusForbidden, "Only admins can update system configs", nil)
		return
	}

	key := c.Param("key")
	if key == "" {
		response.Error(c, http.StatusBadRequest, "config key is required", nil)
		return
	}

	// Only allow known keys to be updated
	allowedKeys := map[string]bool{
		domain.ConfigMaxConcurrentOrders:  true,
		domain.ConfigRouteProximityMeters: true,
		domain.ConfigCancelWindowMinutes:  true,
		domain.ConfigCancelFeeBDT:         true,
		domain.ConfigMaxCancelsPerWeek:    true,
		domain.ConfigBaseFareBDT:          true,
		domain.ConfigPerKmRateBDT:         true,
	}
	if !allowedKeys[key] {
		response.Error(c, http.StatusBadRequest, "Unknown config key: "+key, nil)
		return
	}

	var req struct {
		Value string `json:"value" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}

	before, err := h.configRepo.GetConfig(key)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to read current config", err.Error())
		return
	}

	if err := h.configRepo.SetConfig(key, req.Value); err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to update config", err.Error())
		return
	}
	h.logAction(c, domain.AuditActionUpdateConfig, "config", key, before, req.Value)

	response.Success(c, http.StatusOK, "Config updated successfully", map[string]string{
		"key":   key,
		"value": req.Value,
	})
}

// GetAnalyticsOverview returns a current-state snapshot: user/rider counts,
// order counts by status, and revenue totals.
// GET /api/admin/analytics/overview
func (h *AdminHandler) GetAnalyticsOverview(c *gin.Context) {
	role, _ := c.Get("role")
	if role.(string) != "admin" {
		response.Error(c, http.StatusForbidden, "Only admins can view analytics", nil)
		return
	}

	stats, err := h.analyticsRepo.GetOverview()
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to fetch analytics overview", err.Error())
		return
	}

	response.Success(c, http.StatusOK, "Analytics overview fetched", stats)
}

// GetOrdersTimeSeries returns one row per day (orders created/delivered/
// cancelled/expired + revenue) for the last ?days= days (default 7, max 90).
// GET /api/admin/analytics/orders-timeseries?days=7
func (h *AdminHandler) GetOrdersTimeSeries(c *gin.Context) {
	role, _ := c.Get("role")
	if role.(string) != "admin" {
		response.Error(c, http.StatusForbidden, "Only admins can view analytics", nil)
		return
	}

	days, _ := strconv.Atoi(c.Query("days"))
	if days <= 0 {
		days = 7
	}
	if days > 90 {
		days = 90
	}

	rows, err := h.analyticsRepo.GetOrdersTimeSeries(days)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to fetch orders time series", err.Error())
		return
	}

	response.Success(c, http.StatusOK, "Orders time series fetched", rows)
}

// GetTopRiders returns the highest-volume riders by total completed deliveries.
// GET /api/admin/analytics/top-riders?limit=10
func (h *AdminHandler) GetTopRiders(c *gin.Context) {
	role, _ := c.Get("role")
	if role.(string) != "admin" {
		response.Error(c, http.StatusForbidden, "Only admins can view analytics", nil)
		return
	}

	limit, _ := strconv.Atoi(c.Query("limit"))
	if limit <= 0 {
		limit = 10
	}
	if limit > 100 {
		limit = 100
	}

	rows, err := h.analyticsRepo.GetTopRiders(limit)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to fetch top riders", err.Error())
		return
	}

	response.Success(c, http.StatusOK, "Top riders fetched", rows)
}

// GetAuditLogs returns the admin action audit trail — paginated, filtered
// by admin/action/target_type/target_id.
// GET /api/admin/audit-logs?admin_id=&action=&target_type=&target_id=&limit=&offset=
func (h *AdminHandler) GetAuditLogs(c *gin.Context) {
	role, _ := c.Get("role")
	if role.(string) != "admin" {
		response.Error(c, http.StatusForbidden, "Only admins can view audit logs", nil)
		return
	}

	limit, _ := strconv.Atoi(c.Query("limit"))
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	offset, _ := strconv.Atoi(c.Query("offset"))
	if offset < 0 {
		offset = 0
	}

	logs, total, err := h.auditRepo.GetLogs(
		c.Query("admin_id"),
		c.Query("action"),
		c.Query("target_type"),
		c.Query("target_id"),
		limit, offset,
	)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to fetch audit logs", err.Error())
		return
	}

	response.Success(c, http.StatusOK, "Audit logs fetched", gin.H{
		"logs":   logs,
		"total":  total,
		"limit":  limit,
		"offset": offset,
	})
}

// BroadcastSMS sends a promotional SMS to all users who have sms_alerts enabled.
// Runs in the background — returns immediately with a started confirmation.
// POST /api/admin/broadcast-sms
func (h *AdminHandler) BroadcastSMS(c *gin.Context) {
	role, exists := c.Get("role")
	if !exists || role.(string) != string(domain.RoleAdmin) {
		response.Error(c, http.StatusForbidden, "Only admin can perform this action", nil)
		return
	}

	var req struct {
		Message string `json:"message" binding:"required,min=5,max=160"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}

	go func(message string) {
		const batchSize = 100
		offset := 0
		sent := 0
		failed := 0
		for {
			phones, err := h.userRepo.GetSMSOptInPhones(batchSize, offset)
			if err != nil {
				fmt.Printf("[BroadcastSMS] DB error at offset %d: %v\n", offset, err)
				break
			}
			if len(phones) == 0 {
				break
			}
			for _, phone := range phones {
				if err := sms.Send(phone, message); err != nil {
					fmt.Printf("[BroadcastSMS] failed to send to %s: %v\n", phone, err)
					failed++
				} else {
					sent++
				}
			}
			offset += batchSize
			time.Sleep(500 * time.Millisecond)
		}
		fmt.Printf("[BroadcastSMS] done — sent: %d, failed: %d\n", sent, failed)
	}(req.Message)

	response.Success(c, http.StatusAccepted, "Broadcast started. SMS will be sent in the background.", nil)
}

// BroadcastNotification sends a push notification to all active users.
// POST /api/admin/broadcast-notification
func (h *AdminHandler) BroadcastNotification(c *gin.Context) {
	role, exists := c.Get("role")
	if !exists || role.(string) != string(domain.RoleAdmin) {
		response.Error(c, http.StatusForbidden, "Only admin can perform this action", nil)
		return
	}

	var req struct {
		Title string `json:"title" binding:"required"`
		Body  string `json:"body" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}

	if h.notifService == nil {
		response.Error(c, http.StatusServiceUnavailable, "Push notifications not configured", nil)
		return
	}

	go func(title, body string) {
		const batchSize = 100
		offset := 0
		sent := 0
		for {
			ids, err := h.userRepo.GetActiveUserIDs(batchSize, offset)
			if err != nil || len(ids) == 0 {
				break
			}
			for _, id := range ids {
				h.notifService.Send(id, service.NotifTypePromotion, title, body, nil)
				sent++
			}
			offset += batchSize
			time.Sleep(200 * time.Millisecond)
		}
		fmt.Printf("[BroadcastNotif] done — sent to %d users\n", sent)
	}(req.Title, req.Body)

	response.Success(c, http.StatusAccepted, "Notification broadcast started.", nil)
}

// CreatePromo creates a new promotional code for the platform or a specific user.
// POST /api/admin/promos
func (h *AdminHandler) CreatePromo(c *gin.Context) {
	role, exists := c.Get("role")
	if !exists || role.(string) != string(domain.RoleAdmin) {
		response.Error(c, http.StatusForbidden, "Only admin can perform this action", nil)
		return
	}

	var req struct {
		Code           string     `json:"code" binding:"required"`
		DiscountType   string     `json:"discount_type" binding:"required,oneof=FLAT PERCENTAGE"`
		DiscountValue  float64    `json:"discount_value" binding:"required"`
		MaxDiscount    float64    `json:"max_discount"`
		MinOrderValue  float64    `json:"min_order_value"`
		MaxUses        int        `json:"max_uses"`
		MaxUsesPerUser int        `json:"max_uses_per_user"`
		ValidFrom      time.Time  `json:"valid_from" binding:"required"`
		ValidUntil     time.Time  `json:"valid_until" binding:"required"`
		TargetUserID   *uuid.UUID `json:"target_user_id"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}

	if req.MaxUsesPerUser <= 0 {
		req.MaxUsesPerUser = 1
	}

	adminIDStr, _ := c.Get("user_id")
	adminID, _ := uuid.Parse(adminIDStr.(string))

	promo := &domain.PromoCode{
		Code:           req.Code,
		DiscountType:   req.DiscountType,
		DiscountValue:  req.DiscountValue,
		MaxDiscount:    req.MaxDiscount,
		MinOrderValue:  req.MinOrderValue,
		MaxUses:        req.MaxUses,
		MaxUsesPerUser: req.MaxUsesPerUser,
		ValidFrom:      req.ValidFrom,
		ValidUntil:     req.ValidUntil,
		CreatedBy:      adminID,
		TargetUserID:   req.TargetUserID,
		IsActive:       true,
	}

	if err := h.promoService.CreatePromo(promo); err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to create promo code", err.Error())
		return
	}

	h.logAction(c, "CREATE_PROMO", "promo_code", promo.ID.String(), "", promo.Code)

	response.Success(c, http.StatusCreated, "Promo code created successfully", promo)
}
