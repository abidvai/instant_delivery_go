package order

import (
	"net/http"
	"strconv"

	"instant_delivery_go/internal/domain"
	"instant_delivery_go/internal/service"
	"instant_delivery_go/pkg/response"

	"github.com/gin-gonic/gin"
)

type OrderHandler struct {
	orderService *service.OrderService
}

func NewOrderHandler(orderService *service.OrderService) *OrderHandler {
	return &OrderHandler{orderService: orderService}
}

// CreateOrder — called by customer to post a new delivery request.
// POST /api/orders
func (h *OrderHandler) CreateOrder(c *gin.Context) {
	customerID, exists := c.Get("user_id")
	if !exists {
		response.Error(c, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}

	var req domain.CreateOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}

	order, err := h.orderService.CreateOrder(customerID.(string), &req)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusCreated, "Order created and broadcast to nearby riders", order)
}

// ClaimOrder — called by rider to accept an OPEN order from the marketplace.
// Uses an atomic PostgreSQL row lock — only one rider wins the race.
// POST /api/orders/:order_id/claim
func (h *OrderHandler) ClaimOrder(c *gin.Context) {
	riderUserID, exists := c.Get("user_id")
	if !exists {
		response.Error(c, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}

	role, _ := c.Get("role")
	if role.(string) != "rider" {
		response.Error(c, http.StatusForbidden, "Only riders can claim orders", nil)
		return
	}

	orderID := c.Param("order_id")
	if orderID == "" {
		response.Error(c, http.StatusBadRequest, "order_id is required", nil)
		return
	}

	if err := h.orderService.ClaimOrder(riderUserID.(string), orderID); err != nil {
		response.Error(c, http.StatusConflict, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Order claimed successfully! Head to the pickup location.", nil)
}

// RateRider — called by customer to rate the rider of a completed order.
// POST /api/orders/:order_id/rate
func (h *OrderHandler) RateRider(c *gin.Context) {
	customerUserID, exists := c.Get("user_id")
	if !exists {
		response.Error(c, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}

	role, _ := c.Get("role")
	if role.(string) != "customer" && role.(string) != "shop_owner" {
		response.Error(c, http.StatusForbidden, "Only customers or shop owners can rate riders", nil)
		return
	}

	orderID := c.Param("order_id")
	if orderID == "" {
		response.Error(c, http.StatusBadRequest, "order_id is required", nil)
		return
	}

	var req domain.RateRiderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}

	if err := h.orderService.RateRider(customerUserID.(string), orderID, &req); err != nil {
		status := http.StatusBadRequest
		errMsg := err.Error()
		switch errMsg {
		case "order not found":
			status = http.StatusNotFound
		case "only the customer who placed this order can rate the rider":
			status = http.StatusForbidden
		case "you have already rated the rider for this order":
			status = http.StatusConflict
		}
		response.Error(c, status, errMsg, nil)
		return
	}

	response.Success(c, http.StatusOK, "Rider rated successfully", nil)
}

// GetOrder returns the live status of a single order for the customer who placed it.
// GET /api/orders/:order_id
func (h *OrderHandler) GetOrder(c *gin.Context) {
	customerUserID, exists := c.Get("user_id")
	if !exists {
		response.Error(c, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}

	orderID := c.Param("order_id")
	if orderID == "" {
		response.Error(c, http.StatusBadRequest, "order_id is required", nil)
		return
	}

	order, err := h.orderService.GetOrderDetail(customerUserID.(string), orderID)
	if err != nil {
		status := http.StatusInternalServerError
		if err.Error() == "order not found" {
			status = http.StatusNotFound
		}
		response.Error(c, status, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Order fetched successfully", order)
}

// GetCustomerOrderHistory retrieves the order history of the authenticated customer.
// GET /api/orders/history
func (h *OrderHandler) GetCustomerOrderHistory(c *gin.Context) {
	customerUserID, exists := c.Get("user_id")
	if !exists {
		response.Error(c, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}

	statusFilter := c.Query("status")
	limitVal := c.DefaultQuery("limit", "10")
	offsetVal := c.DefaultQuery("offset", "0")

	limit, err := strconv.Atoi(limitVal)
	if err != nil || limit < 0 {
		limit = 10
	}
	offset, err := strconv.Atoi(offsetVal)
	if err != nil || offset < 0 {
		offset = 0
	}

	history, err := h.orderService.GetCustomerOrderHistory(customerUserID.(string), statusFilter, limit, offset)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Customer order history fetched successfully", history)
}

// GetRiderOrderHistory retrieves the order history of the authenticated rider.
// GET /api/rider/orders/history
func (h *OrderHandler) GetRiderOrderHistory(c *gin.Context) {
	riderUserID, exists := c.Get("user_id")
	if !exists {
		response.Error(c, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}

	role, _ := c.Get("role")
	if role.(string) != "rider" {
		response.Error(c, http.StatusForbidden, "Only riders can access rider order history", nil)
		return
	}

	statusFilter := c.Query("status")
	limitVal := c.DefaultQuery("limit", "10")
	offsetVal := c.DefaultQuery("offset", "0")

	limit, err := strconv.Atoi(limitVal)
	if err != nil || limit < 0 {
		limit = 10
	}
	offset, err := strconv.Atoi(offsetVal)
	if err != nil || offset < 0 {
		offset = 0
	}

	history, err := h.orderService.GetRiderOrderHistory(riderUserID.(string), statusFilter, limit, offset)
	if err != nil {
		status := http.StatusInternalServerError
		if err.Error() == "rider profile not found" {
			status = http.StatusNotFound
		}
		response.Error(c, status, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Rider order history fetched successfully", history)
}
