package order

import (
	"net/http"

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
