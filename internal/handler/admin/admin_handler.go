package admin

import (
	"net/http"
	"strconv"

	"instant_delivery_go/internal/domain"
	"instant_delivery_go/internal/repository"
	"instant_delivery_go/pkg/response"

	"github.com/gin-gonic/gin"
)

type AdminHandler struct {
	configRepo    repository.ConfigRepo
	analyticsRepo repository.AnalyticsRepo
}

func NewAdminHandler(configRepo repository.ConfigRepo, analyticsRepo repository.AnalyticsRepo) *AdminHandler {
	return &AdminHandler{configRepo: configRepo, analyticsRepo: analyticsRepo}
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
	}

	result := make(map[string]string)
	for _, key := range keys {
		val, err := h.configRepo.GetConfig(key)
		if err != nil {
			response.Error(c, http.StatusInternalServerError, "Failed to fetch config: "+key, err.Error())
			return
		}
		result[key] = val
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

	if err := h.configRepo.SetConfig(key, req.Value); err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to update config", err.Error())
		return
	}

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
