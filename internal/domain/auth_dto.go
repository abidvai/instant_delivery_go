package domain

import "time"

type SignupRequest struct {
	Name         string `json:"name" binding:"required"`
	Phone        string `json:"phone" binding:"required"`
	Email        string `json:"email"`
	Password     string `json:"password" binding:"required,min=6"`
	Role         Role   `json:"role" binding:"required,oneof=customer rider shop_owner admin"`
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
