package rider

import (
	"net/http"

	"instant_delivery_go/internal/domain"
	"instant_delivery_go/internal/service"
	"instant_delivery_go/pkg/response"

	"github.com/gin-gonic/gin"
)

type RiderHandler struct {
	riderService *service.RiderService
	orderService *service.OrderService
}

func NewRiderHandler(riderService *service.RiderService, orderService *service.OrderService) *RiderHandler {
	return &RiderHandler{
		riderService: riderService,
		orderService: orderService,
	}
}

func (h *RiderHandler) ApplyVerification(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		response.Error(c, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}

	var req domain.RiderVerificationApplyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}

	err := h.riderService.ApplyVerification(userID.(string), &req)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Verification application submitted successfully", nil)
}

// ConfirmPickup is called by the rider when they collect the parcel.
// It changes order status to PICKED_UP and sends a delivery OTP to the customer via SMS.
// POST /api/rider/orders/:order_id/pickup
func (h *RiderHandler) ConfirmPickup(c *gin.Context) {
	riderUserID, exists := c.Get("user_id")
	if !exists {
		response.Error(c, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}

	orderID := c.Param("order_id")
	if orderID == "" {
		response.Error(c, http.StatusBadRequest, "order_id is required", nil)
		return
	}

	if err := h.orderService.ConfirmPickup(riderUserID.(string), orderID); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Pickup confirmed. Order is now IN_TRANSIT.", nil)
}

// GenerateDeliveryOTP is called by the rider when they arrive at the drop location.
// Generates a 4-digit OTP and sends it to the customer via SMS.
// POST /api/rider/orders/:order_id/generate-otp
func (h *RiderHandler) GenerateDeliveryOTP(c *gin.Context) {
	riderUserID, exists := c.Get("user_id")
	if !exists {
		response.Error(c, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}

	orderID := c.Param("order_id")
	if orderID == "" {
		response.Error(c, http.StatusBadRequest, "order_id is required", nil)
		return
	}

	if err := h.orderService.GenerateDeliveryOTP(riderUserID.(string), orderID); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "OTP sent to customer's phone. Ask them for the code.", nil)
}

// VerifyDeliveryOTP is called by the rider with the OTP received from the customer.
// On success, marks the order as DELIVERED.
// POST /api/rider/orders/:order_id/verify-otp
func (h *RiderHandler) VerifyDeliveryOTP(c *gin.Context) {
	riderUserID, exists := c.Get("user_id")
	if !exists {
		response.Error(c, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}

	orderID := c.Param("order_id")
	if orderID == "" {
		response.Error(c, http.StatusBadRequest, "order_id is required", nil)
		return
	}

	var req domain.VerifyDeliveryOTPRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}

	if err := h.orderService.VerifyDeliveryOTP(riderUserID.(string), orderID, req.OTP); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Delivery confirmed successfully!", nil)
}
