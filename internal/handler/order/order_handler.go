package order

import (
	"fmt"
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

// EstimateFare returns price breakdown for a pickup→drop route without creating an order.
// GET /api/orders/estimate?pickup_lat=&pickup_lng=&drop_lat=&drop_lng=
func (h *OrderHandler) EstimateFare(c *gin.Context) {
	parse := func(key string) (float64, bool) {
		v, err := strconv.ParseFloat(c.Query(key), 64)
		return v, err == nil
	}
	pickupLat, ok1 := parse("pickup_lat")
	pickupLng, ok2 := parse("pickup_lng")
	dropLat, ok3 := parse("drop_lat")
	dropLng, ok4 := parse("drop_lng")
	if !ok1 || !ok2 || !ok3 || !ok4 {
		response.Error(c, http.StatusBadRequest, "pickup_lat, pickup_lng, drop_lat, drop_lng are required", nil)
		return
	}
	
	customerUserID, exists := c.Get("user_id")
	var customerID string
	if exists {
		customerID = customerUserID.(string)
	}
	promoCode := c.Query("promo_code")

	est, err := h.orderService.EstimateFare(pickupLat, pickupLng, dropLat, dropLng, promoCode, customerID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to estimate fare", nil)
		return
	}
	response.Success(c, http.StatusOK, "Fare estimated", est)
}

// CreateOrder — called by customer to post a new delivery request.
// POST /api/orders
func (h *OrderHandler) CreateOrder(c *gin.Context) {
	customerID, exists := c.Get("user_id")
	if !exists {
		response.Error(c, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}
	role, _ := c.Get("role")
	if r := role.(string); r != "customer" && r != "shop_owner" {
		response.Error(c, http.StatusForbidden, "Only customers can create orders", nil)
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

	// Return order detail so rider immediately knows pickup coordinates.
	detail, err := h.orderService.GetOrderDetail(riderUserID.(string), orderID)
	if err != nil {
		response.Success(c, http.StatusOK, "Order claimed successfully! Head to the pickup location.", nil)
		return
	}
	response.Success(c, http.StatusOK, "Order claimed successfully! Head to the pickup location.", detail)
}

// RejectOrderOffer — called by a rider to decline an order that was directly
// offered to them (batching match), so it reaches the open marketplace
// immediately instead of waiting out the offer timeout.
// POST /api/orders/:order_id/reject
func (h *OrderHandler) RejectOrderOffer(c *gin.Context) {
	riderUserID, exists := c.Get("user_id")
	if !exists {
		response.Error(c, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}

	role, _ := c.Get("role")
	if role.(string) != "rider" {
		response.Error(c, http.StatusForbidden, "Only riders can reject order offers", nil)
		return
	}

	orderID := c.Param("order_id")
	if orderID == "" {
		response.Error(c, http.StatusBadRequest, "order_id is required", nil)
		return
	}

	if err := h.orderService.RejectOrderOffer(riderUserID.(string), orderID); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Order offer rejected", nil)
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

// GetRiderLocation — lightweight, frequently-pollable fallback to the WS
// RIDER_LOCATION_UPDATE feed for when it's unavailable (reconnecting, flaky
// network). Only valid while the order is CLAIMED/PICKED_UP.
// GET /api/orders/:order_id/rider-location
func (h *OrderHandler) GetRiderLocation(c *gin.Context) {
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

	location, err := h.orderService.GetRiderLocation(customerUserID.(string), orderID)
	if err != nil {
		response.Error(c, http.StatusNotFound, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Rider location fetched successfully", location)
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
	if err != nil || limit <= 0 {
		limit = 10
	} else if limit > 100 {
		limit = 100
	}
	offset, err := strconv.Atoi(offsetVal)
	if err != nil || offset < 0 {
		offset = 0
	}

	history, total, err := h.orderService.GetCustomerOrderHistory(customerUserID.(string), statusFilter, limit, offset)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Customer order history fetched successfully", gin.H{
		"orders": history,
		"total":  total,
		"limit":  limit,
		"offset": offset,
	})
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
	if err != nil || limit <= 0 {
		limit = 10
	} else if limit > 100 {
		limit = 100
	}
	offset, err := strconv.Atoi(offsetVal)
	if err != nil || offset < 0 {
		offset = 0
	}

	history, total, err := h.orderService.GetRiderOrderHistory(riderUserID.(string), statusFilter, limit, offset)
	if err != nil {
		status := http.StatusInternalServerError
		if err.Error() == "rider profile not found" {
			status = http.StatusNotFound
		}
		response.Error(c, status, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Rider order history fetched successfully", gin.H{
		"orders": history,
		"total":  total,
		"limit":  limit,
		"offset": offset,
	})
}

// GetRiderEarnings returns a paginated list of earning records for the authenticated rider.
// GET /api/rider/earnings
func (h *OrderHandler) GetRiderEarnings(c *gin.Context) {
	riderUserID, exists := c.Get("user_id")
	if !exists {
		response.Error(c, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}
	role, _ := c.Get("role")
	if role.(string) != "rider" {
		response.Error(c, http.StatusForbidden, "Only riders can view earnings", nil)
		return
	}

	limitVal := c.DefaultQuery("limit", "20")
	offsetVal := c.DefaultQuery("offset", "0")
	limit, err := strconv.Atoi(limitVal)
	if err != nil || limit <= 0 {
		limit = 20
	} else if limit > 100 {
		limit = 100
	}
	offset, err := strconv.Atoi(offsetVal)
	if err != nil || offset < 0 {
		offset = 0
	}

	earnings, total, err := h.orderService.GetRiderEarnings(riderUserID.(string), limit, offset)
	if err != nil {
		if err.Error() == "rider profile not found" {
			response.Success(c, http.StatusOK, "Earnings fetched", gin.H{
				"earnings": []interface{}{},
				"total":    0,
				"limit":    limit,
				"offset":   offset,
			})
			return
		}
		response.Error(c, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	response.Success(c, http.StatusOK, "Earnings fetched", gin.H{
		"earnings": earnings,
		"total":    total,
		"limit":    limit,
		"offset":   offset,
	})
}

// GetRiderEarningsSummary returns lifetime earning totals for the authenticated rider.
// GET /api/rider/earnings/summary
func (h *OrderHandler) GetRiderEarningsSummary(c *gin.Context) {
	riderUserID, exists := c.Get("user_id")
	if !exists {
		response.Error(c, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}
	role, _ := c.Get("role")
	if role.(string) != "rider" {
		response.Error(c, http.StatusForbidden, "Only riders can view earnings", nil)
		return
	}

	summary, err := h.orderService.GetRiderEarningsSummary(riderUserID.(string))
	if err != nil {
		if err.Error() == "rider profile not found" {
			response.Success(c, http.StatusOK, "Earnings summary fetched", map[string]interface{}{
				"total_gross_bdt":    0.0,
				"total_platform_fee": 0.0,
				"total_net_bdt":      0.0,
				"wallet_balance":     0.0,
				"total_deliveries":   0,
			})
			return
		}
		response.Error(c, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	response.Success(c, http.StatusOK, "Earnings summary fetched", summary)
}

// CancelOrder allows a customer to cancel their own OPEN order.
// POST /api/orders/:order_id/cancel
func (h *OrderHandler) CancelOrder(c *gin.Context) {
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

	cancelFee, err := h.orderService.CancelOrder(customerUserID.(string), orderID)
	if err != nil {
		status := http.StatusBadRequest
		errMsg := err.Error()
		switch errMsg {
		case "order not found":
			status = http.StatusNotFound
		case "you can only cancel your own orders":
			status = http.StatusForbidden
		}
		response.Error(c, status, errMsg, nil)
		return
	}

	data := map[string]interface{}{"cancel_fee": cancelFee}
	msg := "Order cancelled successfully"
	if cancelFee > 0 {
		msg = fmt.Sprintf("Order cancelled. A cancellation fee of %.0f BDT has been applied.", cancelFee)
	}
	response.Success(c, http.StatusOK, msg, data)
}

// GetOrderEvents returns the lifecycle event timeline for an order.
// GET /api/orders/:order_id/events
func (h *OrderHandler) GetOrderEvents(c *gin.Context) {
	requesterID, exists := c.Get("user_id")
	if !exists {
		response.Error(c, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}

	orderID := c.Param("order_id")
	if orderID == "" {
		response.Error(c, http.StatusBadRequest, "order_id is required", nil)
		return
	}

	events, err := h.orderService.GetOrderEvents(requesterID.(string), orderID)
	if err != nil {
		status := http.StatusInternalServerError
		errMsg := err.Error()
		if errMsg == "order not found" {
			status = http.StatusNotFound
		} else if errMsg == "you do not have permission to view events for this order" {
			status = http.StatusForbidden
		}
		response.Error(c, status, errMsg, nil)
		return
	}

	response.Success(c, http.StatusOK, "Order events fetched successfully", events)
}

// GetOrderLocationHistory returns the rider's GPS trail captured during an
// order's delivery — admin-only dispute/audit tool.
// GET /api/admin/orders/:order_id/location-history
func (h *OrderHandler) GetOrderLocationHistory(c *gin.Context) {
	role, _ := c.Get("role")
	if role.(string) != "admin" {
		response.Error(c, http.StatusForbidden, "Only admins can view location history", nil)
		return
	}

	orderID := c.Param("order_id")
	if orderID == "" {
		response.Error(c, http.StatusBadRequest, "order_id is required", nil)
		return
	}

	history, err := h.orderService.GetOrderLocationHistory(orderID)
	if err != nil {
		status := http.StatusInternalServerError
		if err.Error() == "order not found" {
			status = http.StatusNotFound
		}
		response.Error(c, status, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Order location history fetched successfully", history)
}

