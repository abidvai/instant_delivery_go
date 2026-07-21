package service

import (
	"errors"
	"fmt"
	"math"
	"time"

	"instant_delivery_go/internal/domain"
	"instant_delivery_go/internal/repository"

	"github.com/google/uuid"
)

type PromoService struct {
	promoRepo repository.PromoRepo
}

func NewPromoService(promoRepo repository.PromoRepo) *PromoService {
	return &PromoService{promoRepo: promoRepo}
}

// ValidateAndCalculateDiscount checks if a promo code is valid for the given user and order price,
// and returns the discount amount. It does NOT record the usage.
func (s *PromoService) ValidateAndCalculateDiscount(code string, customerID uuid.UUID, orderPrice float64) (float64, *domain.PromoCode, error) {
	promo, err := s.promoRepo.GetPromoByCode(code)
	if err != nil {
		return 0, nil, fmt.Errorf("failed to check promo code: %w", err)
	}
	if promo == nil {
		return 0, nil, errors.New("invalid promo code")
	}

	if !promo.IsActive {
		return 0, nil, errors.New("this promo code is no longer active")
	}
	
	if promo.TargetUserID != nil && *promo.TargetUserID != customerID {
		return 0, nil, errors.New("this promo code is not applicable to you")
	}

	now := time.Now()
	if now.Before(promo.ValidFrom) {
		return 0, nil, errors.New("this promo code is not active yet")
	}
	if now.After(promo.ValidUntil) {
		return 0, nil, errors.New("this promo code has expired")
	}

	if promo.MaxUses > 0 && promo.TotalUses >= promo.MaxUses {
		return 0, nil, errors.New("this promo code has reached its maximum usage limit")
	}

	if orderPrice < promo.MinOrderValue {
		return 0, nil, fmt.Errorf("minimum order value of %.2f is required for this promo", promo.MinOrderValue)
	}

	usageCount, err := s.promoRepo.GetUserUsageCount(promo.ID, customerID)
	if err != nil {
		return 0, nil, fmt.Errorf("failed to check usage limit: %w", err)
	}
	if usageCount >= int64(promo.MaxUsesPerUser) {
		return 0, nil, errors.New("you have reached the maximum usage limit for this promo code")
	}

	var discount float64
	if promo.DiscountType == "PERCENTAGE" {
		discount = orderPrice * (promo.DiscountValue / 100)
		if promo.MaxDiscount > 0 && discount > promo.MaxDiscount {
			discount = promo.MaxDiscount
		}
	} else if promo.DiscountType == "FLAT" {
		discount = promo.DiscountValue
	} else {
		return 0, nil, errors.New("invalid discount type configured")
	}

	// Ensure discount does not exceed order price
	if discount > orderPrice {
		discount = orderPrice
	}

	// Round to 2 decimal places
	discount = math.Round(discount*100) / 100

	return discount, promo, nil
}

// GetActivePromos returns a list of currently active promo codes.
func (s *PromoService) GetActivePromos() ([]domain.PromoCode, error) {
	return s.promoRepo.GetActivePromos()
}

// CreatePromo creates a new promo code.
func (s *PromoService) CreatePromo(promo *domain.PromoCode) error {
	// Add some basic validation if needed
	if promo.Code == "" {
		return errors.New("promo code is required")
	}
	if promo.DiscountValue <= 0 {
		return errors.New("discount value must be positive")
	}
	// We might want to check if code already exists, but the DB unique constraint will handle it and return an error
	return s.promoRepo.CreatePromo(promo)
}
