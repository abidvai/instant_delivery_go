package user

import (
	"net/http"

	"instant_delivery_go/internal/domain"
	"instant_delivery_go/internal/service"
	"instant_delivery_go/pkg/response"

	"github.com/gin-gonic/gin"
)

type AddressHandler struct {
	addressService *service.AddressService
}

func NewAddressHandler(addressService *service.AddressService) *AddressHandler {
	return &AddressHandler{addressService: addressService}
}

// GET /api/user/addresses
func (h *AddressHandler) GetAddresses(c *gin.Context) {
	userID, _ := c.Get("user_id")
	addresses, err := h.addressService.GetAddresses(userID.(string))
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to fetch addresses", nil)
		return
	}
	response.Success(c, http.StatusOK, "Addresses fetched", addresses)
}

// POST /api/user/addresses
func (h *AddressHandler) CreateAddress(c *gin.Context) {
	userID, _ := c.Get("user_id")
	var req domain.AddressRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}
	a, err := h.addressService.CreateAddress(userID.(string), &req)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	response.Success(c, http.StatusCreated, "Address added", a)
}

// PUT /api/user/addresses/:id
func (h *AddressHandler) UpdateAddress(c *gin.Context) {
	userID, _ := c.Get("user_id")
	addressID := c.Param("id")
	var req domain.AddressRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}
	a, err := h.addressService.UpdateAddress(userID.(string), addressID, &req)
	if err != nil {
		response.Error(c, http.StatusBadRequest, err.Error(), nil)
		return
	}
	response.Success(c, http.StatusOK, "Address updated", a)
}

// DELETE /api/user/addresses/:id
func (h *AddressHandler) DeleteAddress(c *gin.Context) {
	userID, _ := c.Get("user_id")
	addressID := c.Param("id")
	if err := h.addressService.DeleteAddress(userID.(string), addressID); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error(), nil)
		return
	}
	response.Success(c, http.StatusOK, "Address deleted", nil)
}

// PUT /api/user/addresses/:id/default
func (h *AddressHandler) SetDefault(c *gin.Context) {
	userID, _ := c.Get("user_id")
	addressID := c.Param("id")
	if err := h.addressService.SetDefault(userID.(string), addressID); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error(), nil)
		return
	}
	response.Success(c, http.StatusOK, "Default address updated", nil)
}
