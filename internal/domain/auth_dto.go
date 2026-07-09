package domain

import "time"

type SignupRequest struct {
	Name         string `json:"name" binding:"required"`
	Phone        string `json:"phone" binding:"required"`
	Email        string `json:"email"`
	Password     string `json:"password" binding:"required,min=6"`
	// admin is deliberately excluded — admin accounts are never created via
	// public signup (see tools/create_admin).
	Role         Role   `json:"role" binding:"required,oneof=customer rider shop_owner"`
	ProfilePhoto string `json:"profile_photo"`
}

type LoginRequest struct {
	Phone    string `json:"phone" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// VerifyPhoneRequest is submitted after signup to confirm the OTP sent via SMS.
type VerifyPhoneRequest struct {
	Phone string `json:"phone" binding:"required"`
	OTP   string `json:"otp" binding:"required,len=4"`
}

type TokenResponse struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	ValidTill    time.Time `json:"valid_till"`
	User         *User     `json:"user"`
}

type RefreshTokenRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

type RefreshTokenResponse struct {
	AccessToken string    `json:"access_token"`
	ValidTill   time.Time `json:"valid_till"`
}

type LogoutRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

// GoogleAuthRequest is sent by Flutter after Google Sign-In.
// For new users, Role and Phone are required.
// For returning users (matched by google_id or email), they are ignored.
type GoogleAuthRequest struct {
	IDToken string `json:"id_token" binding:"required"`
	Role    Role   `json:"role"`
	Phone   string `json:"phone"`
}

type ForgotPasswordRequest struct {
	Phone string `json:"phone" binding:"required"`
}

type VerifyResetOTPRequest struct {
	Phone string `json:"phone" binding:"required"`
	OTP   string `json:"otp" binding:"required,len=4"`
}

type ResetPasswordRequest struct {
	Phone       string `json:"phone" binding:"required"`
	NewPassword string `json:"new_password" binding:"required,min=6"`
}

type ChangePasswordRequest struct {
	CurrentPassword string `json:"current_password" binding:"required"`
	NewPassword     string `json:"new_password" binding:"required,min=6"`
}
