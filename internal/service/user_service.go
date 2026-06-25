package service

import (
	"errors"

	"instant_delivery_go/internal/domain"
	"instant_delivery_go/internal/repository"
)

type UserService struct {
	userRepo repository.UserRepo // interface
}

func NewUserService(userRepo repository.UserRepo) *UserService {
	return &UserService{userRepo: userRepo}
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

func (s *UserService) ReviewDocument(docID string, req *domain.DocumentReviewRequest) (*domain.RiderDocument, error) {
	doc, err := s.userRepo.GetRiderDocument(docID)
	if err != nil {
		return nil, err
	}
	if doc == nil {
		return nil, errors.New("document not found")
	}
	doc.Status = req.Status
	if err = s.userRepo.UpdateRiderDocument(doc); err != nil {
		return nil, err
	}
	return doc, nil
}

func (s *UserService) VerifyRider(riderID string, req *domain.VerifyRiderRequest) (*domain.User, error) {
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
	user.VerificationStatus = req.Status
	if err = s.userRepo.UpdateUser(user); err != nil {
		return nil, err
	}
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
func (s *UserService) UpdateUserStatus(userID string, req *domain.UpdateUserStatusRequest) (*domain.User, error) {
	user, err := s.userRepo.GetUserByID(userID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, errors.New("user not found")
	}
	user.Status = req.Status
	if err := s.userRepo.UpdateUser(user); err != nil {
		return nil, err
	}
	return user, nil
}
