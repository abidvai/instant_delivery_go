package payment

import (
	"net/http"

	"instant_delivery_go/internal/service"
	"instant_delivery_go/pkg/response"

	"github.com/gin-gonic/gin"
)

type PaymentHandler struct {
	paymentService *service.PaymentService
}

func NewPaymentHandler(paymentService *service.PaymentService) *PaymentHandler {
	return &PaymentHandler{paymentService: paymentService}
}

// InitiatePayment starts a SSLCommerz payment session for a digital-payment order.
// POST /api/orders/:order_id/pay
func (h *PaymentHandler) InitiatePayment(c *gin.Context) {
	customerID, exists := c.Get("user_id")
	if !exists {
		response.Error(c, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}

	orderID := c.Param("order_id")
	if orderID == "" {
		response.Error(c, http.StatusBadRequest, "order_id is required", nil)
		return
	}

	scheme := "http"
	if c.Request.TLS != nil || c.Request.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	dynamicBaseURL := scheme + "://" + c.Request.Host
	gatewayURL, err := h.paymentService.InitiatePayment(customerID.(string), orderID, dynamicBaseURL)

	if err != nil {
		status := http.StatusBadRequest
		if err.Error() == "order not found" {
			status = http.StatusNotFound
		} else if err.Error() == "access denied" {
			status = http.StatusForbidden
		}
		response.Error(c, status, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Payment initiated", gin.H{
		"payment_url": gatewayURL,
	})
}

// IPN handles SSLCommerz Instant Payment Notifications (server-to-server POST).
// POST /api/payments/ipn
func (h *PaymentHandler) IPN(c *gin.Context) {
	tranID := c.PostForm("tran_id")
	valID := c.PostForm("val_id")
	status := c.PostForm("status")

	if tranID == "" || valID == "" {
		c.String(http.StatusBadRequest, "missing tran_id or val_id")
		return
	}

	if err := h.paymentService.HandleIPN(tranID, valID, status); err != nil {
		c.String(http.StatusOK, "IPN received but processing failed: "+err.Error())
		return
	}

	c.String(http.StatusOK, "IPN received")
}

// Success handles the redirect after successful payment (browser redirect from SSLCommerz).
// POST /api/payments/success
func (h *PaymentHandler) Success(c *gin.Context) {
	tranID := c.PostForm("tran_id")
	valID := c.PostForm("val_id")
	status := c.PostForm("status")

	if tranID != "" && valID != "" {
		_ = h.paymentService.HandleIPN(tranID, valID, status)
	}

	response.Success(c, http.StatusOK, "Payment successful. Your order is confirmed.", gin.H{
		"tran_id": tranID,
		"status":  "PAID",
	})
}

// Fail handles the redirect after a failed payment.
// POST /api/payments/fail
func (h *PaymentHandler) Fail(c *gin.Context) {
	tranID := c.PostForm("tran_id")
	if tranID != "" {
		h.paymentService.HandleFail(tranID)
	}
	response.Error(c, http.StatusPaymentRequired, "Payment failed. Please try again.", nil)
}

// Cancel handles the redirect when user cancels payment.
// POST /api/payments/cancel
func (h *PaymentHandler) Cancel(c *gin.Context) {
	tranID := c.PostForm("tran_id")
	if tranID != "" {
		h.paymentService.HandleCancel(tranID)
	}
	response.Error(c, http.StatusPaymentRequired, "Payment cancelled.", nil)
}

// GetPaymentStatus returns the payment status for an order.
// GET /api/orders/:order_id/payment
func (h *PaymentHandler) GetPaymentStatus(c *gin.Context) {
	customerID, exists := c.Get("user_id")
	if !exists {
		response.Error(c, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}

	orderID := c.Param("order_id")
	payment, err := h.paymentService.GetPaymentByOrder(customerID.(string), orderID)
	if err != nil {
		status := http.StatusBadRequest
		if err.Error() == "order not found" {
			status = http.StatusNotFound
		} else if err.Error() == "access denied" {
			status = http.StatusForbidden
		}
		response.Error(c, status, err.Error(), nil)
		return
	}
	if payment == nil {
		response.Success(c, http.StatusOK, "No payment initiated yet", gin.H{"status": "NONE"})
		return
	}

	response.Success(c, http.StatusOK, "Payment status fetched", payment)
}
