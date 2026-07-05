package service

import (
	"errors"
	"fmt"
	"time"

	"instant_delivery_go/internal/domain"
	"instant_delivery_go/internal/repository"
	"instant_delivery_go/pkg/sslcommerz"

	"github.com/google/uuid"
)

type PaymentService struct {
	paymentRepo repository.PaymentRepo
	orderRepo   repository.OrderRepo
	userRepo    repository.UserRepo
	ssl         *sslcommerz.Client
	baseURL     string
}

func NewPaymentService(
	paymentRepo repository.PaymentRepo,
	orderRepo repository.OrderRepo,
	userRepo repository.UserRepo,
	ssl *sslcommerz.Client,
	baseURL string,
) *PaymentService {
	return &PaymentService{
		paymentRepo: paymentRepo,
		orderRepo:   orderRepo,
		userRepo:    userRepo,
		ssl:         ssl,
		baseURL:     baseURL,
	}
}

// InitiatePayment creates a pending payment record and returns the SSLCommerz gateway URL.
func (s *PaymentService) InitiatePayment(customerID, orderID string) (string, error) {
	oid, err := uuid.Parse(orderID)
	if err != nil {
		return "", errors.New("invalid order ID")
	}

	order, err := s.orderRepo.GetOrderByID(orderID)
	if err != nil || order == nil {
		return "", errors.New("order not found")
	}
	if order.CustomerID.String() != customerID {
		return "", errors.New("access denied")
	}
	if order.PaymentMethod != "digital" {
		return "", errors.New("this order uses cash on delivery")
	}
	if order.Status == "CANCELLED" || order.Status == "EXPIRED" {
		return "", errors.New("order is no longer active")
	}

	// Check if already paid
	existing, _ := s.paymentRepo.GetByOrderID(oid)
	if existing != nil && existing.Status == domain.PaymentStatusPaid {
		return "", errors.New("order is already paid")
	}

	// Fetch customer info for SSLCommerz
	customer, err := s.userRepo.GetUserByID(customerID)
	if err != nil || customer == nil {
		return "", errors.New("customer not found")
	}

	tranID := fmt.Sprintf("IDG-%s", orderID)

	// Upsert pending payment record
	if existing == nil {
		existing = &domain.Payment{
			OrderID:       oid,
			Method:        "sslcommerz",
			Amount:        order.FinalPrice,
			Status:        domain.PaymentStatusPending,
			GatewayTranID: &tranID,
		}
		if err := s.paymentRepo.Create(existing); err != nil {
			return "", fmt.Errorf("failed to create payment record: %w", err)
		}
	}

	resp, err := s.ssl.InitPayment(sslcommerz.InitRequest{
		TranID:        tranID,
		Amount:        order.FinalPrice,
		SuccessURL:    s.baseURL + "/api/payments/success",
		FailURL:       s.baseURL + "/api/payments/fail",
		CancelURL:     s.baseURL + "/api/payments/cancel",
		IPNURL:        s.baseURL + "/api/payments/ipn",
		CustomerName:  customer.Name,
		CustomerEmail: customer.Email,
		CustomerPhone: customer.Phone,
		CustomerAddr:  "Dhaka",
		CustomerCity:  "Dhaka",
		ProductName:   fmt.Sprintf("Delivery #%s", orderID[:8]),
	})
	if err != nil {
		return "", err
	}

	return resp.GatewayPageURL, nil
}

// HandleIPN processes the SSLCommerz Instant Payment Notification.
// SSLCommerz POST-s form data to this endpoint after payment.
func (s *PaymentService) HandleIPN(tranID, valID, status string) error {
	if status != "VALID" && status != "VALIDATED" {
		return fmt.Errorf("payment status is %s", status)
	}

	payment, err := s.paymentRepo.GetByGatewayTranID(tranID)
	if err != nil || payment == nil {
		return errors.New("payment record not found")
	}
	if payment.Status == domain.PaymentStatusPaid {
		return nil // already processed (duplicate IPN)
	}

	// Validate with SSLCommerz API
	valResp, err := s.ssl.ValidatePayment(valID)
	if err != nil {
		return fmt.Errorf("validation failed: %w", err)
	}
	if valResp.Status != "VALID" && valResp.Status != "VALIDATED" {
		return fmt.Errorf("SSLCommerz validation returned: %s", valResp.Status)
	}

	now := time.Now()
	payment.Status = domain.PaymentStatusPaid
	payment.ValID = valID
	payment.GatewayCardType = valResp.CardType
	payment.PaidAt = &now

	if err := s.paymentRepo.Update(payment); err != nil {
		return fmt.Errorf("failed to update payment: %w", err)
	}

	return nil
}

// HandleFail marks a payment as failed.
func (s *PaymentService) HandleFail(tranID string) {
	payment, err := s.paymentRepo.GetByGatewayTranID(tranID)
	if err != nil || payment == nil || payment.Status == domain.PaymentStatusPaid {
		return
	}
	payment.Status = domain.PaymentStatusFailed
	if err := s.paymentRepo.Update(payment); err != nil {
		fmt.Printf("[ERROR] HandleFail: failed to mark payment %s as failed: %v\n", tranID, err)
	}
}

// HandleCancel marks a payment as cancelled.
func (s *PaymentService) HandleCancel(tranID string) {
	payment, err := s.paymentRepo.GetByGatewayTranID(tranID)
	if err != nil || payment == nil || payment.Status == domain.PaymentStatusPaid {
		return
	}
	payment.Status = domain.PaymentStatusCancelled
	if err := s.paymentRepo.Update(payment); err != nil {
		fmt.Printf("[ERROR] HandleCancel: failed to mark payment %s as cancelled: %v\n", tranID, err)
	}
}

// GetPaymentByOrder returns the payment record for an order.
func (s *PaymentService) GetPaymentByOrder(customerID, orderID string) (*domain.Payment, error) {
	oid, err := uuid.Parse(orderID)
	if err != nil {
		return nil, errors.New("invalid order ID")
	}
	order, err := s.orderRepo.GetOrderByID(orderID)
	if err != nil || order == nil {
		return nil, errors.New("order not found")
	}
	if order.CustomerID.String() != customerID {
		return nil, errors.New("access denied")
	}
	return s.paymentRepo.GetByOrderID(oid)
}
