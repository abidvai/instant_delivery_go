package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"instant_delivery_go/internal/domain"
	"instant_delivery_go/internal/repository"
	"instant_delivery_go/pkg/jwt"
	"instant_delivery_go/pkg/otp"
	sharedredis "instant_delivery_go/pkg/redis"
	"instant_delivery_go/pkg/sms"

	firebaseauth "firebase.google.com/go/v4/auth"
	"golang.org/x/crypto/bcrypt"
)

func revokedRefreshKey(tokenHash string) string {
	return "revoked_refresh:" + tokenHash
}

type AuthService struct {
	userRepo     repository.UserRepo
	firebaseAuth *firebaseauth.Client // nil = Google Sign-In disabled
}

func NewAuthService(userRepo repository.UserRepo, firebaseAuth *firebaseauth.Client) *AuthService {
	return &AuthService{userRepo: userRepo, firebaseAuth: firebaseAuth}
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
		// Allow re-signup only if the account is still unverified — acts as OTP resend.
		if existing.IsPhoneVerified {
			return nil, errors.New("phone number already registered")
		}
		// Unverified account: resend OTP without creating a new user.
		code, err := otp.Generate("signup:" + req.Phone)
		if err != nil {
			return nil, fmt.Errorf("failed to generate OTP: %w", err)
		}
		message := fmt.Sprintf(
			"[Instant Delivery] Your verification code is: %s\nValid for 10 minutes. Do not share this code.",
			code,
		)
		if err := sms.Send(req.Phone, message); err != nil {
			fmt.Printf("[WARN] OTP resent for %s but SMS failed: %v\n", req.Phone, err)
		}
		return map[string]string{
			"message": "OTP resent. Please verify your phone number.",
			"phone":   req.Phone,
		}, nil
	}

	// 1.5 Check duplicate email
	if req.Email != "" {
		existingEmail, err := s.userRepo.GetUserByEmail(req.Email)
		if err != nil {
			return nil, err
		}
		if existingEmail != nil {
			return nil, errors.New("email address already registered")
		}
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

	revoked, err := sharedredis.Client.Exists(context.Background(), revokedRefreshKey(jwt.TokenHash(req.RefreshToken))).Result()
	if err == nil && revoked > 0 {
		return nil, errors.New("this session has been logged out — please log in again")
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

// Logout revokes a refresh token so it can never be used again to mint a
// new access token — added to a Redis blocklist (keyed by hash, not the
// raw token) with a TTL matching the token's own remaining lifetime, after
// which the blocklist entry is no longer needed since the token would have
// expired naturally anyway. The currently-issued access token (if any)
// keeps working until its own ≤24h expiry — the same accepted tradeoff as
// account suspension (see UpdateUserStatus): checking a blocklist on every
// single authenticated request would trade away the performance benefit
// of stateless access tokens for a same-day-at-most exposure window.
func (s *AuthService) Logout(refreshToken string) error {
	claims, err := jwt.VerifyToken(refreshToken)
	if err != nil {
		return errors.New("invalid or expired refresh token")
	}
	if tokenType, ok := claims["type"].(string); !ok || tokenType != "refresh" {
		return errors.New("invalid token type")
	}

	expUnix, ok := claims["exp"].(float64)
	if !ok {
		return errors.New("invalid token claims")
	}
	remaining := time.Until(time.Unix(int64(expUnix), 0))
	if remaining <= 0 {
		return nil // already expired — nothing left to revoke
	}

	return sharedredis.Client.Set(context.Background(), revokedRefreshKey(jwt.TokenHash(refreshToken)), "1", remaining).Err()
}

// GoogleAuth verifies a Firebase ID token from Google Sign-In and returns JWT tokens.
//
// Lookup order:
//  1. Match by google_id  → existing Google user, login directly
//  2. Match by email      → existing OTP user, link google_id and login
//  3. No match            → new user; phone and role are required in the request
func (s *AuthService) GoogleAuth(req *domain.GoogleAuthRequest) (*domain.TokenResponse, error) {
	if s.firebaseAuth == nil {
		return nil, errors.New("Google Sign-In is not configured on this server")
	}

	token, err := s.firebaseAuth.VerifyIDToken(context.Background(), req.IDToken)
	if err != nil {
		return nil, errors.New("invalid or expired Google token")
	}

	googleID := token.UID
	email, _ := token.Claims["email"].(string)
	name, _ := token.Claims["name"].(string)

	// 1. Existing Google user
	user, err := s.userRepo.GetUserByGoogleID(googleID)
	if err != nil {
		return nil, err
	}
	if user != nil {
		if user.Status != "active" {
			return nil, errors.New("this account has been suspended — contact support")
		}
		return s.generateTokenResponse(user)
	}

	// 2. Existing OTP user with same email — link accounts
	if email != "" {
		user, err = s.userRepo.GetUserByEmail(email)
		if err != nil {
			return nil, err
		}
		if user != nil {
			if user.Status != "active" {
				return nil, errors.New("this account has been suspended — contact support")
			}
			user.GoogleID = &googleID
			if err := s.userRepo.UpdateUser(user); err != nil {
				return nil, err
			}
			return s.generateTokenResponse(user)
		}
	}

	// 3. New user — phone and role required
	if req.Phone == "" {
		return nil, errors.New("phone number is required for new users")
	}
	role := req.Role
	if role == "" {
		role = domain.RoleCustomer
	}
	if role == domain.RoleAdmin {
		return nil, errors.New("admin accounts cannot be created via Google Sign-In")
	}

	existing, err := s.userRepo.GetUserByPhone(req.Phone)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, errors.New("this phone number is already registered — please log in with your phone instead")
	}

	// Google already verified the user's identity — account is active immediately
	newUser := &domain.User{
		Name:            name,
		Phone:           req.Phone,
		Email:           email,
		Password:        "",
		GoogleID:        &googleID,
		Role:            role,
		IsPhoneVerified: true,
		IsEmailVerified: email != "",
		Status:          "active",
	}
	if err := s.userRepo.CreateUser(newUser); err != nil {
		return nil, err
	}
	return s.generateTokenResponse(newUser)
}

// ForgotPassword sends a password-reset OTP to the user's registered phone.
// Fails silently for unknown phones to avoid user enumeration.
func (s *AuthService) ForgotPassword(phone string) error {
	user, err := s.userRepo.GetUserByPhone(phone)
	if err != nil {
		return err
	}
	if user == nil || !user.IsPhoneVerified {
		// Don't reveal whether the phone exists
		return nil
	}

	code, err := otp.Generate("reset:" + phone)
	if err != nil {
		return fmt.Errorf("failed to generate OTP: %w", err)
	}

	message := fmt.Sprintf(
		"[Instant Delivery] Your password reset code is: %s\nValid for 10 minutes. Do not share this code.",
		code,
	)
	if err := sms.Send(phone, message); err != nil {
		fmt.Printf("[WARN] Password reset OTP generated for %s but SMS failed: %v\n", phone, err)
	}
	return nil
}

// VerifyResetOTP validates the password-reset OTP and marks the phone as
// reset-verified in Redis for 10 minutes. The client must then call ResetPassword
// within that window.
func (s *AuthService) VerifyResetOTP(req *domain.VerifyResetOTPRequest) error {
	user, err := s.userRepo.GetUserByPhone(req.Phone)
	if err != nil {
		return err
	}
	if user == nil {
		return errors.New("no account found with this phone number")
	}

	valid, err := otp.Verify("reset:"+req.Phone, req.OTP)
	if err != nil {
		return err
	}
	if !valid {
		return errors.New("incorrect or expired OTP")
	}

	key := "reset_verified:" + req.Phone
	return sharedredis.Client.Set(context.Background(), key, "1", 10*time.Minute).Err()
}

// ResetPassword sets a new password. Requires prior VerifyResetOTP call.
func (s *AuthService) ResetPassword(req *domain.ResetPasswordRequest) error {
	key := "reset_verified:" + req.Phone
	val, err := sharedredis.Client.Get(context.Background(), key).Result()
	if err != nil || val != "1" {
		return errors.New("OTP not verified — please verify your OTP first")
	}

	user, err := s.userRepo.GetUserByPhone(req.Phone)
	if err != nil {
		return err
	}
	if user == nil {
		return errors.New("no account found with this phone number")
	}

	hashed, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		return errors.New("failed to hash password")
	}

	user.Password = string(hashed)
	if err := s.userRepo.UpdateUser(user); err != nil {
		return err
	}

	sharedredis.Client.Del(context.Background(), key)
	return nil
}

// ChangePassword verifies the current password and sets a new one.
// Requires an authenticated user (userID from JWT).
func (s *AuthService) ChangePassword(userID string, req *domain.ChangePasswordRequest) error {
	user, err := s.userRepo.GetUserByID(userID)
	if err != nil {
		return err
	}
	if user == nil {
		return errors.New("user not found")
	}
	if user.Password == "" {
		return errors.New("password login is not enabled for this account — use Google Sign-In")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.CurrentPassword)); err != nil {
		return errors.New("current password is incorrect")
	}

	hashed, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		return errors.New("failed to hash password")
	}

	user.Password = string(hashed)
	return s.userRepo.UpdateUser(user)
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
