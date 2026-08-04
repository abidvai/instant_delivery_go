package user

import (
	"net/http"

	"instant_delivery_go/internal/domain"
	"instant_delivery_go/internal/service"
	"instant_delivery_go/pkg/response"

	"github.com/gin-gonic/gin"
)

type AuthHandler struct {
	authService *service.AuthService
}

func NewAuthHandler(authService *service.AuthService) *AuthHandler {
	return &AuthHandler{authService: authService}
}

// Signup creates an unverified account and sends an OTP to the user's phone.
// POST /api/user/auth/signup
func (h *AuthHandler) Signup(c *gin.Context) {
	var req domain.SignupRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}

	result, err := h.authService.Signup(&req)
	if err != nil {
		status := http.StatusInternalServerError
		if err.Error() == "phone number already registered" || err.Error() == "email address already registered" {
			status = http.StatusConflict
		}
		response.Error(c, status, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusCreated, result["message"], gin.H{"phone": result["phone"]})
}

// VerifyPhone validates the OTP sent during signup.
// On success, activates the account and returns JWT tokens.
// POST /api/user/auth/verify-phone
func (h *AuthHandler) VerifyPhone(c *gin.Context) {
	var req domain.VerifyPhoneRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}

	tokenRes, err := h.authService.VerifyPhone(&req)
	if err != nil {
		response.Error(c, http.StatusBadRequest, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Phone verified successfully! You are now logged in.", tokenRes)
}

// Login authenticates a verified user and returns JWT tokens.
// POST /api/user/auth/login
func (h *AuthHandler) Login(c *gin.Context) {
	var req domain.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}

	tokenRes, err := h.authService.Login(&req)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Login successful", tokenRes)
}

// RefreshToken issues a new access token from a valid refresh token.
// POST /api/user/auth/refresh
func (h *AuthHandler) RefreshToken(c *gin.Context) {
	var req domain.RefreshTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}

	tokenRes, err := h.authService.RefreshToken(&req)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Token refreshed successfully", tokenRes)
}

// GoogleAuth verifies a Firebase ID token and returns our JWT tokens.
// POST /api/user/auth/google
func (h *AuthHandler) GoogleAuth(c *gin.Context) {
	var req domain.GoogleAuthRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}

	tokenRes, err := h.authService.GoogleAuth(&req)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Google Sign-In successful", tokenRes)
}

// ForgotPassword sends a password-reset OTP to the given phone number.
// POST /api/user/auth/forgot-password
func (h *AuthHandler) ForgotPassword(c *gin.Context) {
	var req domain.ForgotPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}

	// Always 200 — don't reveal whether the phone is registered
	_ = h.authService.ForgotPassword(req.Phone)
	response.Success(c, http.StatusOK, "If this phone is registered, an OTP has been sent.", nil)
}

// VerifyResetOTP validates the forgot-password OTP.
// On success, marks the phone as verified in Redis for 5 minutes.
// POST /api/user/auth/verify-reset-otp
func (h *AuthHandler) VerifyResetOTP(c *gin.Context) {
	var req domain.VerifyResetOTPRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}

	if err := h.authService.VerifyResetOTP(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "OTP verified. You may now reset your password within 10 minutes.", nil)
}

// ResetPassword sets a new password. Requires prior VerifyResetOTP call.
// POST /api/user/auth/reset-password
func (h *AuthHandler) ResetPassword(c *gin.Context) {
	var req domain.ResetPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}

	if err := h.authService.ResetPassword(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Password reset successfully. Please log in.", nil)
}

// ChangePassword updates the password for the authenticated user.
// PUT /api/user/me/password
func (h *AuthHandler) ChangePassword(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		response.Error(c, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}

	var req domain.ChangePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}

	if err := h.authService.ChangePassword(userID.(string), &req); err != nil {
		status := http.StatusBadRequest
		if err.Error() == "user not found" {
			status = http.StatusNotFound
		}
		response.Error(c, status, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Password changed successfully", nil)
}

// Logout revokes a refresh token so it can't be used again to mint new
// access tokens. POST /api/user/auth/logout
func (h *AuthHandler) Logout(c *gin.Context) {
	var req domain.LogoutRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}

	if err := h.authService.Logout(req.RefreshToken); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Logged out successfully", nil)
}
