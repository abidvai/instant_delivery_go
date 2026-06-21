package repository

import (
	"instant_delivery_go/internal/domain"

	"github.com/google/uuid"
)

// UserRepo defines all DB operations related to users.
// Services depend on this interface — not the concrete struct.
// This makes unit testing possible (mock implementations).
type UserRepo interface {
	CreateUser(user *domain.User) error
	GetUserByPhone(phone string) (*domain.User, error)
	GetUserByID(id string) (*domain.User, error)
	GetUserProfile(id string) (*domain.User, error)
	UpdateUser(user *domain.User) error
	ReplaceAddresses(user *domain.User, addresses []domain.Address) error
	ReplaceDocuments(user *domain.User, docs []domain.RiderDocument) error
	CreateRiderDocument(doc *domain.RiderDocument) error
	GetPendingRiders() ([]domain.User, error)
	GetRiderDocument(docID string) (*domain.RiderDocument, error)
	UpdateRiderDocument(doc *domain.RiderDocument) error
}

// RiderRepo defines all DB operations specific to riders.
type RiderRepo interface {
	CreateRider(rider *domain.Rider) error
	GetRiderByUserID(userID string) (*domain.Rider, error)
	CreateVehicle(vehicle *domain.Vehicle) error
	UpdateRider(rider *domain.Rider) error
	UpdateVehicle(vehicle *domain.Vehicle) error
	HasActiveOrders(riderID uuid.UUID) (bool, error)
}

// OrderRepo defines all DB operations for orders, claims, and events.
type OrderRepo interface {
	CreateOrder(order *domain.Order) error
	GetOrderByID(orderID string) (*domain.Order, error)
	UpdateOrderStatus(orderID string, status string) error
	// ClaimOrderAtomic uses SELECT FOR UPDATE SKIP LOCKED — only one caller wins.
	ClaimOrderAtomic(orderID string, riderID uuid.UUID) error
	// GetOrderClaimByRiderAndOrder verifies the rider owns the active claim.
	GetOrderClaimByRiderAndOrder(riderUserID uuid.UUID, orderID uuid.UUID) (*domain.OrderClaim, error)
	// GetRiderByUserID fetches the rider profile for a given user UUID.
	GetRiderByUserID(userID uuid.UUID) (*domain.Rider, error)
	AppendOrderEvent(event *domain.OrderEvent) error
	UpdateRider(rider *domain.Rider) error
	GetOrderClaimByOrderID(orderID string) (*domain.OrderClaim, error)
	SaveOrder(order *domain.Order) error
	CalculateRiderAverageRating(riderID uuid.UUID) (float64, error)
	GetRiderByID(riderID uuid.UUID) (*domain.Rider, error)
	GetCustomerOrderHistory(customerID uuid.UUID, statuses []string, limit, offset int) ([]domain.Order, error)
	GetRiderOrderHistory(riderID uuid.UUID, statuses []string, limit, offset int) ([]domain.Order, error)
}
