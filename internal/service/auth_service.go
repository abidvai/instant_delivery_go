package service

import (
	"errors"
	"fmt"

	"instant_delivery_go/internal/domain"
	"instant_delivery_go/internal/repository"
	"instant_delivery_go/pkg/jwt"
	"instant_delivery_go/pkg/otp"
	"instant_delivery_go/pkg/sms"

	"golang.org/x/crypto/bcrypt"
)

type AuthService struct {
	userRepo repository.UserRepo
}

func NewAuthService(userRepo repository.UserRepo) *AuthService {
	return &AuthService{userRepo: userRepo}
}

// Signup creates a new user account in UNVERIFIED state,
// generates a 4-digit OTP, and sends it to the user's phone via SMS.
// The account becomes active only after VerifyPhone succeeds.
func (s *AuthService) Signup(req *domain.SignupRequest) (map[string]string, error) {
	// 1. Check duplicate phone
	existing, err := s.userRepo.GetUserByPhone(req.Phone)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, errors.New("phone number already registered")
	}

	// 2. Hash password
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, errors.New("failed to hash password")
	}

	// 3. Create user — phone NOT verified yet, status = "pending"
	user := &domain.User{
		Name:            req.Name,
		Phone:           req.Phone,
		Email:           req.Email,
		Password:        string(hashedPassword),
		Role:            req.Role,
		ProfilePhoto:    req.ProfilePhoto,
		Status:          "pending",
		IsPhoneVerified: false,
	}
	if err = s.userRepo.CreateUser(user); err != nil {
		return nil, err
	}

	// 4. Generate OTP and send via SMS
	code, err := otp.Generate("signup:" + req.Phone)
	if err != nil {
		return nil, fmt.Errorf("failed to generate OTP: %w", err)
	}

	message := fmt.Sprintf(
		"[Instant Delivery] Your verification code is: %s\nValid for 10 minutes. Do not share this code.",
		code,
	)
	if err := sms.Send(req.Phone, message); err != nil {
		// OTP is stored — SMS failure is non-fatal in dev, logged
		fmt.Printf("[WARN] OTP generated for %s but SMS failed: %v\n", req.Phone, err)
	}

	return map[string]string{
		"message": "Account created. Please verify your phone number with the OTP sent via SMS.",
		"phone":   req.Phone,
	}, nil
}

// VerifyPhone validates the OTP sent during signup.
// On success, activates the account and returns JWT tokens (user is now logged in).
func (s *AuthService) VerifyPhone(req *domain.VerifyPhoneRequest) (*domain.TokenResponse, error) {
	// 1. Find user
	user, err := s.userRepo.GetUserByPhone(req.Phone)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, errors.New("no account found with this phone number")
	}
	if user.IsPhoneVerified {
		return nil, errors.New("phone number is already verified")
	}

	// 2. Verify OTP
	valid, err := otp.Verify("signup:"+req.Phone, req.OTP)
	if err != nil {
		return nil, err // expired
	}
	if !valid {
		return nil, errors.New("incorrect OTP")
	}

	// 3. Activate account
	user.IsPhoneVerified = true
	user.Status = "active"
	if err = s.userRepo.UpdateUser(user); err != nil {
		return nil, err
	}

	// 4. Return JWT — user is now logged in
	return s.generateTokenResponse(user)
}

// Login authenticates a user. Requires phone verification to be complete.
func (s *AuthService) Login(req *domain.LoginRequest) (*domain.TokenResponse, error) {
	user, err := s.userRepo.GetUserByPhone(req.Phone)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, errors.New("invalid phone number or password")
	}

	// Block unverified accounts
	if !user.IsPhoneVerified {
		return nil, errors.New("phone number not verified — please verify your account first")
	}

	if user.Status != "active" {
		return nil, errors.New("this account has been suspended — contact support")
	}

	if err = bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password)); err != nil {
		return nil, errors.New("invalid phone number or password")
	}

	return s.generateTokenResponse(user)
}

// RefreshToken issues a new access token from a valid refresh token.
func (s *AuthService) RefreshToken(req *domain.RefreshTokenRequest) (*domain.RefreshTokenResponse, error) {
	claims, err := jwt.VerifyToken(req.RefreshToken)
	if err != nil {
		return nil, errors.New("invalid or expired refresh token")
	}

	if tokenType, ok := claims["type"].(string); !ok || tokenType != "refresh" {
		return nil, errors.New("invalid token type")
	}

	userID, ok := claims["user_id"].(string)
	if !ok {
		return nil, errors.New("invalid token claims")
	}

	user, err := s.userRepo.GetUserByID(userID)
	if err != nil || user == nil {
		return nil, errors.New("user not found")
	}
	if user.Status != "active" {
		return nil, errors.New("this account has been suspended — contact support")
	}

	accessToken, validTill, err := jwt.GenerateToken(user.ID, string(user.Role))
	if err != nil {
		return nil, errors.New("failed to generate access token")
	}

	return &domain.RefreshTokenResponse{
		AccessToken: accessToken,
		ValidTill:   validTill,
	}, nil
}

// ─── Helper ───────────────────────────────────────────────────────────────────

func (s *AuthService) generateTokenResponse(user *domain.User) (*domain.TokenResponse, error) {
	accessToken, validTill, err := jwt.GenerateToken(user.ID, string(user.Role))
	if err != nil {
		return nil, errors.New("failed to generate access token")
	}
	refreshToken, _, err := jwt.GenerateRefreshToken(user.ID)
	if err != nil {
		return nil, errors.New("failed to generate refresh token")
	}
	return &domain.TokenResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ValidTill:    validTill,
		User:         user,
	}, nil
}
