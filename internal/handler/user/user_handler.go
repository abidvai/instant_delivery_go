package user

import (
	"net/http"
	"strconv"

	"instant_delivery_go/internal/domain"
	"instant_delivery_go/internal/service"
	"instant_delivery_go/pkg/response"

	"github.com/gin-gonic/gin"
)

type UserHandler struct {
	userService *service.UserService
}

func NewUserHandler(userService *service.UserService) *UserHandler {
	return &UserHandler{userService: userService}
}

func (h *UserHandler) GetProfile(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		response.Error(c, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}

	user, err := h.userService.GetProfile(userID.(string))
	if err != nil {
		response.Error(c, http.StatusNotFound, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Profile fetched successfully", user)
}

func (h *UserHandler) UpdateProfile(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		response.Error(c, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}

	var req domain.UpdateProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}

	user, err := h.userService.UpdateProfile(userID.(string), &req)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Profile updated successfully", user)
}

func (h *UserHandler) GetPendingRiders(c *gin.Context) {
	// Should check if user is admin, but we can do that in middleware or here
	role, exists := c.Get("role")
	if !exists || role.(string) != string(domain.RoleAdmin) {
		response.Error(c, http.StatusForbidden, "Only admin can perform this action", nil)
		return
	}

	riders, err := h.userService.GetPendingRiders()
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Pending riders fetched successfully", riders)
}

func (h *UserHandler) ReviewDocument(c *gin.Context) {
	adminID, exists := c.Get("user_id")
	role, roleExists := c.Get("role")
	if !exists || !roleExists || role.(string) != string(domain.RoleAdmin) {
		response.Error(c, http.StatusForbidden, "Only admin can perform this action", nil)
		return
	}

	docID := c.Param("doc_id")
	var req domain.DocumentReviewRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}

	doc, err := h.userService.ReviewDocument(adminID.(string), docID, &req)
	if err != nil {
		status := http.StatusInternalServerError
		if err.Error() == "document not found" {
			status = http.StatusNotFound
		}
		response.Error(c, status, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Document status updated", doc)
}

func (h *UserHandler) VerifyRider(c *gin.Context) {
	adminID, exists := c.Get("user_id")
	role, roleExists := c.Get("role")
	if !exists || !roleExists || role.(string) != string(domain.RoleAdmin) {
		response.Error(c, http.StatusForbidden, "Only admin can perform this action", nil)
		return
	}

	riderID := c.Param("id")
	var req domain.VerifyRiderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}

	user, err := h.userService.VerifyRider(adminID.(string), riderID, &req)
	if err != nil {
		status := http.StatusInternalServerError
		switch err.Error() {
		case "rider not found":
			status = http.StatusNotFound
		case "user is not a rider":
			status = http.StatusBadRequest
		}
		response.Error(c, status, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Rider verification status updated", gin.H{
		"id":                  user.ID,
		"name":                user.Name,
		"phone":               user.Phone,
		"email":               user.Email,
		"is_email_verified":    user.IsEmailVerified,
		"is_phone_verified":    user.IsPhoneVerified,
		"verification_status": user.VerificationStatus,
		"profile_photo":       user.ProfilePhoto,
		"status":              user.Status,
		"role":                user.Role,
		"created_at":          user.CreatedAt,
		"updated_at":          user.UpdatedAt,
	})
}

// ListUsers — admin: paginated, filtered, searchable list of all users.
// GET /api/admin/users?role=&status=&verification_status=&search=&limit=&offset=
func (h *UserHandler) ListUsers(c *gin.Context) {
	role, exists := c.Get("role")
	if !exists || role.(string) != string(domain.RoleAdmin) {
		response.Error(c, http.StatusForbidden, "Only admin can perform this action", nil)
		return
	}

	limit, _ := strconv.Atoi(c.Query("limit"))
	if limit <= 0 {
		limit = 20
	} else if limit > 100 {
		limit = 100
	}
	offset, _ := strconv.Atoi(c.Query("offset"))

	result, err := h.userService.ListUsers(c.Query("role"), c.Query("status"), c.Query("verification_status"), c.Query("search"), limit, offset)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Users fetched successfully", result)
}

// GetUserDetail — admin: full profile of a single user (any role).
// GET /api/admin/users/:id
func (h *UserHandler) GetUserDetail(c *gin.Context) {
	role, exists := c.Get("role")
	if !exists || role.(string) != string(domain.RoleAdmin) {
		response.Error(c, http.StatusForbidden, "Only admin can perform this action", nil)
		return
	}

	user, err := h.userService.GetUserDetail(c.Param("id"))
	if err != nil {
		status := http.StatusInternalServerError
		if err.Error() == "user not found" {
			status = http.StatusNotFound
		}
		response.Error(c, status, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "User fetched successfully", user)
}

// UpdateUserStatus — admin: suspend or reactivate a user (any role).
// PUT /api/admin/users/:id/status
func (h *UserHandler) UpdateUserStatus(c *gin.Context) {
	adminID, exists := c.Get("user_id")
	role, roleExists := c.Get("role")
	if !exists || !roleExists || role.(string) != string(domain.RoleAdmin) {
		response.Error(c, http.StatusForbidden, "Only admin can perform this action", nil)
		return
	}

	var req domain.UpdateUserStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}

	user, err := h.userService.UpdateUserStatus(adminID.(string), c.Param("id"), &req)
	if err != nil {
		status := http.StatusBadRequest
		if err.Error() == "user not found" {
			status = http.StatusNotFound
		}
		response.Error(c, status, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "User status updated successfully", user)
}

// UpdateNotificationPreferences saves the user's notification toggles.
// PUT /api/user/me/notifications
func (h *UserHandler) UpdateNotificationPreferences(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		response.Error(c, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}
	var req domain.UpdateNotificationPreferencesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}
	prefs, err := h.userService.UpdateNotificationPreferences(userID.(string), &req)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	response.Success(c, http.StatusOK, "Notification preferences updated", prefs)
}

// UpdatePreferredPaymentMethod saves the user's default payment method.
// PUT /api/user/me/payment-method
func (h *UserHandler) UpdatePreferredPaymentMethod(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		response.Error(c, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}
	var req domain.UpdatePaymentMethodRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Invalid request body", err.Error())
		return
	}
	if err := h.userService.UpdatePreferredPaymentMethod(userID.(string), &req); err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	response.Success(c, http.StatusOK, "Payment method updated", gin.H{
		"preferred_payment_method": req.PreferredPaymentMethod,
	})
}
