package service

import (
	"errors"
	"fmt"
	"time"

	"instant_delivery_go/internal/domain"
	"instant_delivery_go/internal/repository"
	"instant_delivery_go/pkg/cache"

	"github.com/google/uuid"
)

const userProfileCacheTTL = 10 * time.Minute

func userProfileCacheKey(userID string) string {
	return "user:profile:" + userID
}

type UserService struct {
	userRepo  repository.UserRepo     // interface
	auditRepo repository.AuditLogRepo // interface
}

func NewUserService(userRepo repository.UserRepo, auditRepo repository.AuditLogRepo) *UserService {
	return &UserService{userRepo: userRepo, auditRepo: auditRepo}
}

// logAdminAction records an admin action for the audit trail. Failures are
// logged but never returned to the caller — a logging hiccup shouldn't
// block an admin from actually doing their job.
func (s *UserService) logAdminAction(adminID, action, targetType, targetID, before, after string) {
	id, err := uuid.Parse(adminID)
	if err != nil {
		return
	}
	log := &domain.AdminAuditLog{
		AdminID:     id,
		Action:      action,
		TargetType:  targetType,
		TargetID:    targetID,
		BeforeValue: before,
		AfterValue:  after,
	}
	if err := s.auditRepo.Create(log); err != nil {
		fmt.Printf("[WARN] logAdminAction: failed to write audit log (action=%s target=%s): %v\n", action, targetID, err)
	}
}

func (s *UserService) GetProfile(userID string) (*domain.User, error) {
	if v, ok := cache.Get[domain.User](userProfileCacheKey(userID)); ok {
		return v, nil
	}
	user, err := s.userRepo.GetUserProfile(userID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, errors.New("user not found")
	}
	cache.Set(userProfileCacheKey(userID), user, userProfileCacheTTL)
	return user, nil
}

func (s *UserService) UpdateProfile(userID string, req *domain.UpdateProfileRequest) (*domain.User, error) {
	user, err := s.userRepo.GetUserByID(userID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, errors.New("user not found")
	}

	if req.Name != "" {
		user.Name = req.Name
	}
	if req.ProfilePhoto != "" {
		user.ProfilePhoto = req.ProfilePhoto
	}

	if err = s.userRepo.UpdateUser(user); err != nil {
		return nil, err
	}
	cache.Delete(userProfileCacheKey(userID))
	return user, nil
}

func (s *UserService) GetPendingRiders() ([]domain.User, error) {
	return s.userRepo.GetPendingRiders()
}

func (s *UserService) ReviewDocument(adminID string, docID string, req *domain.DocumentReviewRequest) (*domain.RiderDocument, error) {
	doc, err := s.userRepo.GetRiderDocument(docID)
	if err != nil {
		return nil, err
	}
	if doc == nil {
		return nil, errors.New("document not found")
	}
	before := doc.Status
	doc.Status = req.Status
	if err = s.userRepo.UpdateRiderDocument(doc); err != nil {
		return nil, err
	}
	s.logAdminAction(adminID, domain.AuditActionReviewDocument, "rider_document", docID, before, req.Status)
	return doc, nil
}

func (s *UserService) VerifyRider(adminID string, riderID string, req *domain.VerifyRiderRequest) (*domain.User, error) {
	user, err := s.userRepo.GetUserByID(riderID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, errors.New("rider not found")
	}
	if string(user.Role) != string(domain.RoleRider) {
		return nil, errors.New("user is not a rider")
	}
	before := user.VerificationStatus
	user.VerificationStatus = req.Status
	if err = s.userRepo.UpdateUser(user); err != nil {
		return nil, err
	}
	s.logAdminAction(adminID, domain.AuditActionVerifyRider, "user", riderID, before, req.Status)
	return user, nil
}

// ListUsers is the admin user-management list — paginated, filtered by
// role/status/verification_status, and searchable by phone/name/email.
func (s *UserService) ListUsers(role, status, verificationStatus, search string, limit, offset int) (*domain.UserListResponse, error) {
	users, total, err := s.userRepo.GetUsersFiltered(role, status, verificationStatus, search, limit, offset)
	if err != nil {
		return nil, err
	}
	return &domain.UserListResponse{Users: users, Total: total, Limit: limit, Offset: offset}, nil
}

// GetUserDetail is the admin single-user view — full profile including
// addresses and rider documents.
func (s *UserService) GetUserDetail(userID string) (*domain.User, error) {
	user, err := s.userRepo.GetUserProfile(userID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, errors.New("user not found")
	}
	return user, nil
}

// UpdateUserStatus suspends or reactivates any user account (customer,
// UpdateNotificationPreferences saves the user's notification toggle settings.
func (s *UserService) UpdateNotificationPreferences(userID string, req *domain.UpdateNotificationPreferencesRequest) (*domain.NotificationPreferences, error) {
	user, err := s.userRepo.GetUserByID(userID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, errors.New("user not found")
	}
	user.NotificationPreferences = domain.NotificationPreferences{
		OrderUpdates: req.OrderUpdates,
		Promotions:   req.Promotions,
		SMSAlerts:    req.SMSAlerts,
	}
	if err := s.userRepo.UpdateUser(user); err != nil {
		return nil, err
	}
	return &user.NotificationPreferences, nil
}

// UpdatePreferredPaymentMethod saves the user's default payment choice.
func (s *UserService) UpdatePreferredPaymentMethod(userID string, req *domain.UpdatePaymentMethodRequest) error {
	user, err := s.userRepo.GetUserByID(userID)
	if err != nil {
		return err
	}
	if user == nil {
		return errors.New("user not found")
	}
	user.PreferredPaymentMethod = req.PreferredPaymentMethod
	return s.userRepo.UpdateUser(user)
}

// rider, or admin). Suspension is enforced at Login and RefreshToken
// (internal/service/auth_service.go) — an already-issued access token
// remains valid until it naturally expires (≤24h), rather than adding a DB
// lookup to every authenticated request just to catch this immediately.
func (s *UserService) UpdateUserStatus(adminID string, userID string, req *domain.UpdateUserStatusRequest) (*domain.User, error) {
	user, err := s.userRepo.GetUserByID(userID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, errors.New("user not found")
	}
	before := user.Status
	user.Status = req.Status
	if err := s.userRepo.UpdateUser(user); err != nil {
		return nil, err
	}
	s.logAdminAction(adminID, domain.AuditActionUpdateUserStatus, "user", userID, before, req.Status)
	return user, nil
}
