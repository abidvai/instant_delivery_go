package service

import (
	"errors"
	"fmt"

	"instant_delivery_go/internal/domain"
	"instant_delivery_go/internal/repository"

	"github.com/google/uuid"
)

type UserService struct {
	userRepo  repository.UserRepo  // interface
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
	user, err := s.userRepo.GetUserProfile(userID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, errors.New("user not found")
	}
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

	user.Name = req.Name
	if req.ProfilePhoto != "" {
		user.ProfilePhoto = req.ProfilePhoto
	}

	if req.Addresses != nil {
		var addresses []domain.Address
		for _, a := range req.Addresses {
			addresses = append(addresses, domain.Address{
				UserID:      user.ID,
				Label:       a.Label,
				AddressLine: a.AddressLine,
				Area:        a.Area,
				City:        a.City,
				Latitude:    a.Latitude,
				Longitude:   a.Longitude,
				IsDefault:   a.IsDefault,
			})
		}
		if err := s.userRepo.ReplaceAddresses(user, addresses); err != nil {
			return nil, err
		}
	}

	if req.Documents != nil {
		var docs []domain.RiderDocument
		for _, d := range req.Documents {
			docs = append(docs, domain.RiderDocument{
				UserID:  user.ID,
				Type:    d.Type,
				FileURL: d.FileURL,
				Status:  "pending",
			})
		}
		if err := s.userRepo.ReplaceDocuments(user, docs); err != nil {
			return nil, err
		}
	}

	if err = s.userRepo.UpdateUser(user); err != nil {
		return nil, err
	}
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
