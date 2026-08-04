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
		status := http.StatusInternalServerError
		errMsg := err.Error()

		switch errMsg {
		case "user not found":
			status = http.StatusNotFound
		case "only riders can apply for verification":
			status = http.StatusForbidden
		case "rider is already verified",
			"verification application is already pending review",
			"vehicle plate number is already registered":
			status = http.StatusConflict
		}

		response.Error(c, status, errMsg, nil)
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

// GetProfile fetches the rider's profile details.
// GET /api/rider/profile
func (h *RiderHandler) GetProfile(c *gin.Context) {
	riderUserID, exists := c.Get("user_id")
	if !exists {
		response.Error(c, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}

	profile, err := h.riderService.GetRiderProfile(riderUserID.(string))
	if err != nil {
		status := http.StatusInternalServerError
		if err.Error() == "rider profile not found" {
			status = http.StatusNotFound
		}
		response.Error(c, status, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Rider profile retrieved successfully", domain.MapToRiderProfileResponse(profile))
}

// UpdateProfile updates the rider's online status and/or vehicle details.
// PUT /api/rider/profile
func (h *RiderHandler) UpdateProfile(c *gin.Context) {
	riderUserID, exists := c.Get("user_id")
	if !exists {
		response.Error(c, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}

	var req domain.UpdateRiderProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}

	profile, err := h.riderService.UpdateRiderProfile(riderUserID.(string), &req)
	if err != nil {
		status := http.StatusInternalServerError
		errMsg := err.Error()
		if errMsg == "rider profile not found" {
			status = http.StatusNotFound
		} else if errMsg == "vehicle plate number is already registered" {
			status = http.StatusConflict
		} else if errMsg == "cannot go offline while you have active orders in progress" {
			status = http.StatusBadRequest
		}
		response.Error(c, status, errMsg, nil)
		return
	}

	response.Success(c, http.StatusOK, "Rider profile updated successfully", domain.MapToRiderProfileResponse(profile))
}

// UpdateLocation is the REST fallback to the WS UPDATE_LOCATION message, for
// clients that can't maintain a live WS connection (backgrounded app, flaky
// network).
// PUT /api/rider/location
func (h *RiderHandler) UpdateLocation(c *gin.Context) {
	riderUserID, exists := c.Get("user_id")
	if !exists {
		response.Error(c, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}

	var req domain.UpdateRiderLocationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}

	if err := h.riderService.UpdateLocation(riderUserID.(string), &req); err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Location updated successfully", nil)
}

// GetActiveRoute returns the rider's current active route with all stops in sequence.
// GET /api/rider/route
func (h *RiderHandler) GetActiveRoute(c *gin.Context) {
	riderUserID, exists := c.Get("user_id")
	if !exists {
		response.Error(c, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}

	role, _ := c.Get("role")
	if role.(string) != "rider" {
		response.Error(c, http.StatusForbidden, "Only riders can access route info", nil)
		return
	}

	route, err := h.orderService.GetRiderActiveRoute(riderUserID.(string))
	if err != nil {
		status := http.StatusInternalServerError
		if err.Error() == "no active route found" || err.Error() == "rider profile not found" {
			status = http.StatusNotFound
		}
		response.Error(c, status, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Active route fetched", route)
}

// ArriveAtStop marks a route stop as ARRIVED.
// PUT /api/rider/route/stops/:stop_id/arrive
func (h *RiderHandler) ArriveAtStop(c *gin.Context) {
	riderUserID, exists := c.Get("user_id")
	if !exists {
		response.Error(c, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}

	role, _ := c.Get("role")
	if role.(string) != "rider" {
		response.Error(c, http.StatusForbidden, "Only riders can update stop status", nil)
		return
	}

	stopID := c.Param("stop_id")
	if stopID == "" {
		response.Error(c, http.StatusBadRequest, "stop_id is required", nil)
		return
	}

	if err := h.orderService.ArriveAtStop(riderUserID.(string), stopID); err != nil {
		status := http.StatusBadRequest
		if err.Error() == "rider profile not found" {
			status = http.StatusNotFound
		}
		response.Error(c, status, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Stop marked as arrived", nil)
}

// DropOrder allows a rider to release a CLAIMED order back to the marketplace.
// POST /api/rider/orders/:order_id/drop
func (h *RiderHandler) DropOrder(c *gin.Context) {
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

	if err := h.orderService.DropOrder(riderUserID.(string), orderID); err != nil {
		status := http.StatusBadRequest
		errMsg := err.Error()
		switch errMsg {
		case "order not found", "rider profile not found":
			status = http.StatusNotFound
		case "you are not the assigned rider for this order":
			status = http.StatusForbidden
		}
		response.Error(c, status, errMsg, nil)
		return
	}

	response.Success(c, http.StatusOK, "Order dropped. It is now available for other riders.", nil)
}

// SetOnlineStatus lets a rider toggle their availability.
// PUT /api/rider/status
func (h *RiderHandler) SetOnlineStatus(c *gin.Context) {
	userID, _ := c.Get("user_id")
	var req struct {
		IsOnline bool `json:"is_online"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}
	if err := h.riderService.SetOnlineStatus(userID.(string), req.IsOnline); err != nil {
		status := http.StatusInternalServerError
		if err.Error() == "only verified riders can go online" {
			status = http.StatusForbidden
		}
		response.Error(c, status, err.Error(), nil)
		return
	}
	msg := "You are now offline"
	if req.IsOnline {
		msg = "You are now online and will receive orders"
	}
	response.Success(c, http.StatusOK, msg, nil)
}

// GetMyDocuments returns the rider's submitted documents with their review statuses.
// GET /api/rider/documents
func (h *RiderHandler) GetMyDocuments(c *gin.Context) {
	userID, _ := c.Get("user_id")
	docs, err := h.riderService.GetMyDocuments(userID.(string))
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to fetch documents", nil)
		return
	}
	response.Success(c, http.StatusOK, "Documents fetched", docs)
}

// ReuploadDocument lets a rider re-submit a rejected document.
// PUT /api/rider/documents/:doc_id
func (h *RiderHandler) ReuploadDocument(c *gin.Context) {
	userID, _ := c.Get("user_id")
	docID := c.Param("doc_id")
	var req domain.ReuploadDocumentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}
	if err := h.riderService.ReuploadDocument(userID.(string), docID, &req); err != nil {
		status := http.StatusBadRequest
		if err.Error() == "document not found" {
			status = http.StatusNotFound
		}
		response.Error(c, status, err.Error(), nil)
		return
	}
	response.Success(c, http.StatusOK, "Document re-uploaded and pending admin review", nil)
}

// GetAvailableOrders fetches all OPEN orders near the rider
// GET /api/rider/orders/available
func (h *RiderHandler) GetAvailableOrders(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		response.Error(c, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}

	orders, err := h.orderService.GetAvailableOrders(userID.(string))
	if err != nil {
		status := http.StatusInternalServerError
		if err.Error() == "invalid rider ID" || err.Error() == "rider profile not found" {
			status = http.StatusBadRequest
		}
		response.Error(c, status, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Available orders fetched successfully", orders)
}
