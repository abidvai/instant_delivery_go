package admin

import (
	"net/http"

	"instant_delivery_go/internal/domain"
	"instant_delivery_go/internal/repository"
	"instant_delivery_go/pkg/response"

	"github.com/gin-gonic/gin"
)

type AdminHandler struct {
	configRepo repository.ConfigRepo
}

func NewAdminHandler(configRepo repository.ConfigRepo) *AdminHandler {
	return &AdminHandler{configRepo: configRepo}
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
