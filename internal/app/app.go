package app

import (
	"context"
	"log"
	"os"
	"time"

	adminhandler "instant_delivery_go/internal/handler/admin"
	orderhandler "instant_delivery_go/internal/handler/order"
	paymenthandler "instant_delivery_go/internal/handler/payment"
	placeshandler "instant_delivery_go/internal/handler/places"
	promohandler "instant_delivery_go/internal/handler/promo"
	riderhandler "instant_delivery_go/internal/handler/rider"
	uploadhandler "instant_delivery_go/internal/handler/upload"
	userhandler "instant_delivery_go/internal/handler/user"
	"instant_delivery_go/internal/repository"
	"instant_delivery_go/internal/service"
	ws "instant_delivery_go/internal/websocket"
	firebasepkg "instant_delivery_go/pkg/firebase"
	"instant_delivery_go/pkg/middleware"
	"instant_delivery_go/pkg/sslcommerz"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type App struct {
	db  *gorm.DB
	hub *ws.Hub

	// Repositories
	userRepo      repository.UserRepo
	riderRepo     repository.RiderRepo
	orderRepo     repository.OrderRepo
	configRepo    repository.ConfigRepo
	routeRepo     repository.RouteRepo
	analyticsRepo repository.AnalyticsRepo
	auditRepo     repository.AuditLogRepo
	notifRepo     repository.NotificationRepo
	addressRepo   repository.AddressRepo
	paymentRepo   repository.PaymentRepo
	earningRepo   repository.EarningRepo
	promoRepo     repository.PromoRepo

	// Services
	authService    *service.AuthService
	userService    *service.UserService
	riderService   *service.RiderService
	orderService   *service.OrderService
	notifService   *service.NotificationService
	addressService *service.AddressService
	paymentService *service.PaymentService
	promoService   *service.PromoService

	// Handlers
	authHandler    *userhandler.AuthHandler
	userHandler    *userhandler.UserHandler
	riderHandler   *riderhandler.RiderHandler
	orderHandler   *orderhandler.OrderHandler
	adminHandler   *adminhandler.AdminHandler
	notifHandler   *userhandler.NotificationHandler
	addressHandler *userhandler.AddressHandler
	paymentHandler *paymenthandler.PaymentHandler
	promoHandler   *promohandler.PromoHandler
}

func New(db *gorm.DB, hub *ws.Hub) *App {
	a := &App{db: db, hub: hub}

	// 1. Repositories
	a.userRepo = repository.NewUserRepository(db)
	a.riderRepo = repository.NewRiderRepository(db)
	a.orderRepo = repository.NewOrderRepository(db)
	a.configRepo = repository.NewConfigRepository(db)
	a.routeRepo = repository.NewRouteRepository(db)
	a.analyticsRepo = repository.NewAnalyticsRepository(db)
	a.auditRepo = repository.NewAuditLogRepository(db)
	a.notifRepo = repository.NewNotificationRepository(db)
	a.addressRepo = repository.NewAddressRepository(db)
	a.paymentRepo = repository.NewPaymentRepository(db)
	a.earningRepo = repository.NewEarningRepository(db)
	a.promoRepo = repository.NewPromoRepo(db)

	_ = a.configRepo.SeedDefaults()

	// 2. Services
	var initErr error

	firebaseAuthClient, initErr := firebasepkg.NewAuthClient()
	if initErr != nil {
		log.Printf("[WARN] Google Sign-In disabled: %v", initErr)
	}
	a.authService = service.NewAuthService(a.userRepo, firebaseAuthClient)
	a.userService = service.NewUserService(a.userRepo, a.auditRepo)
	a.riderService = service.NewRiderService(a.riderRepo, a.userRepo, a.orderRepo, a.configRepo, hub)

	a.notifService, initErr = service.NewNotificationService(a.notifRepo, a.userRepo)
	if initErr != nil {
		log.Printf("[WARN] FCM push notifications disabled: %v", initErr)
	}

	a.promoService = service.NewPromoService(a.promoRepo)
	a.orderService = service.NewOrderService(a.orderRepo, a.userRepo, a.configRepo, a.routeRepo, a.paymentRepo, a.earningRepo, a.promoRepo, a.promoService, hub, a.notifService)
	a.addressService = service.NewAddressService(a.addressRepo)

	sslClient := sslcommerz.NewClient(
		os.Getenv("SSLCOMMERZ_STORE_ID"),
		os.Getenv("SSLCOMMERZ_STORE_PASS"),
		os.Getenv("SSLCOMMERZ_SANDBOX") != "false",
	)
	appBaseURL := os.Getenv("APP_BASE_URL")
	a.paymentService = service.NewPaymentService(a.paymentRepo, a.earningRepo, a.orderRepo, a.userRepo, a.configRepo, sslClient, appBaseURL)
	a.paymentService.SetOrderService(a.orderService)

	// 3. Handlers
	a.authHandler = userhandler.NewAuthHandler(a.authService)
	a.userHandler = userhandler.NewUserHandler(a.userService)
	a.riderHandler = riderhandler.NewRiderHandler(a.riderService, a.orderService)
	a.orderHandler = orderhandler.NewOrderHandler(a.orderService)
	a.adminHandler = adminhandler.NewAdminHandler(a.configRepo, a.analyticsRepo, a.auditRepo, a.userRepo, a.notifService, a.promoService)
	a.notifHandler = userhandler.NewNotificationHandler(a.notifService)
	a.addressHandler = userhandler.NewAddressHandler(a.addressService)
	a.paymentHandler = paymenthandler.NewPaymentHandler(a.paymentService)
	a.promoHandler = promohandler.NewPromoHandler(a.promoService)

	return a
}

func (a *App) RegisterRoutes(router *gin.Engine) {
	// ── Auth (public) ──────────────────────────────────────────────────────────
	auth := router.Group("/api/user/auth")
	{
		auth.POST("/signup", middleware.RateLimitByIP("signup", 1000, time.Hour), a.authHandler.Signup)
		auth.POST("/verify-phone", middleware.RateLimitByIP("verify-phone", 1000, 5*time.Minute), a.authHandler.VerifyPhone)
		auth.POST("/login", middleware.RateLimitByIP("login", 1000, 5*time.Minute), a.authHandler.Login)
		auth.POST("/refresh", middleware.RateLimitByIP("refresh", 2000, 5*time.Minute), a.authHandler.RefreshToken)
		auth.POST("/logout", a.authHandler.Logout)
		auth.POST("/google", middleware.RateLimitByIP("google-auth", 1000, 5*time.Minute), a.authHandler.GoogleAuth)
		auth.POST("/forgot-password", middleware.RateLimitByIP("forgot-password", 1000, 15*time.Minute), a.authHandler.ForgotPassword)
		auth.POST("/verify-reset-otp", middleware.RateLimitByIP("verify-reset-otp", 1000, 15*time.Minute), a.authHandler.VerifyResetOTP)
		auth.POST("/reset-password", middleware.RateLimitByIP("reset-password", 1000, 15*time.Minute), a.authHandler.ResetPassword)
	}

	// ── Upload (protected) ────────────────────────────────────────────────────
	router.POST("/api/upload", uploadhandler.Upload)

	// ── Places / Maps (protected) ─────────────────────────────────────────────
	places := router.Group("/api/places")
	places.Use(middleware.AuthMiddleware())
	{
		places.GET("/search", placeshandler.Search)
		places.GET("/reverse", placeshandler.Reverse)
	}

	// ── User (protected) ───────────────────────────────────────────────────────
	user := router.Group("/api/user")
	user.Use(middleware.AuthMiddleware())
	{
		user.GET("/me", a.userHandler.GetProfile)
		user.PUT("/me", a.userHandler.UpdateProfile)
		user.PUT("/me/password", a.authHandler.ChangePassword)
		user.PUT("/me/notification-preferences", a.userHandler.UpdateNotificationPreferences)
		user.PUT("/me/payment-method", a.userHandler.UpdatePreferredPaymentMethod)
		// FCM device token management
		user.PUT("/device-token", a.notifHandler.RegisterDeviceToken)
		user.DELETE("/device-token", a.notifHandler.RemoveDeviceToken)
		// Notification history
		user.GET("/notifications", a.notifHandler.GetNotifications)
		user.GET("/notifications/unread-count", a.notifHandler.GetUnreadCount)
		user.PUT("/notifications/read-all", a.notifHandler.MarkAllAsRead)
		user.PUT("/notifications/:id/read", a.notifHandler.MarkAsRead)
		user.DELETE("/notifications", a.notifHandler.DeleteAllNotifications)
		user.DELETE("/notifications/:id", a.notifHandler.DeleteNotification)
		// Address CRUD
		user.GET("/addresses", a.addressHandler.GetAddresses)
		user.POST("/addresses", a.addressHandler.CreateAddress)
		user.PUT("/addresses/:id", a.addressHandler.UpdateAddress)
		user.DELETE("/addresses/:id", a.addressHandler.DeleteAddress)
		user.PUT("/addresses/:id/default", a.addressHandler.SetDefault)
	}

	// ── Admin (protected) ──────────────────────────────────────────────────────
	admin := router.Group("/api/admin")
	admin.Use(middleware.AuthMiddleware())
	{
		admin.GET("/riders/pending", a.userHandler.GetPendingRiders)
		admin.PUT("/riders/:id/documents/:doc_id", a.userHandler.ReviewDocument)
		admin.PUT("/riders/:id/verify", a.userHandler.VerifyRider)
		// User management
		admin.GET("/users", a.userHandler.ListUsers)
		admin.GET("/users/:id", a.userHandler.GetUserDetail)
		admin.PUT("/users/:id/status", a.userHandler.UpdateUserStatus)
		// System config
		admin.GET("/configs", a.adminHandler.GetConfigs)
		admin.PUT("/configs/:key", a.adminHandler.UpdateConfig)
		// Dispute/audit
		admin.GET("/orders/:order_id/location-history", a.orderHandler.GetOrderLocationHistory)
		// Analytics
		admin.GET("/analytics/overview", a.adminHandler.GetAnalyticsOverview)
		admin.GET("/analytics/orders-timeseries", a.adminHandler.GetOrdersTimeSeries)
		admin.GET("/analytics/top-riders", a.adminHandler.GetTopRiders)
		// Audit trail
		admin.GET("/audit-logs", a.adminHandler.GetAuditLogs)
		// Promo Codes
		admin.POST("/promos", a.adminHandler.CreatePromo)
		// Promotional broadcasts
		admin.POST("/broadcast-sms", a.adminHandler.BroadcastSMS)
		admin.POST("/broadcast-notification", a.adminHandler.BroadcastNotification)
	}

	// ── Rider (protected) ──────────────────────────────────────────────────────
	rider := router.Group("/api/rider")
	rider.Use(middleware.AuthMiddleware())
	{
		rider.POST("/apply-verification", a.riderHandler.ApplyVerification)
		rider.GET("/profile", a.riderHandler.GetProfile)
		rider.PUT("/profile", a.riderHandler.UpdateProfile)
		rider.PUT("/status", a.riderHandler.SetOnlineStatus)
		rider.PUT("/location", a.riderHandler.UpdateLocation)
		rider.GET("/orders/history", a.orderHandler.GetRiderOrderHistory)
		rider.GET("/orders/available", a.riderHandler.GetAvailableOrders)
		// Delivery OTP flow
		rider.POST("/orders/:order_id/pickup", a.riderHandler.ConfirmPickup)
		rider.POST("/orders/:order_id/generate-otp", a.riderHandler.GenerateDeliveryOTP)
		rider.POST("/orders/:order_id/verify-otp", middleware.RateLimitByIP("verify-delivery-otp", 1000, 5*time.Minute), a.riderHandler.VerifyDeliveryOTP)
		rider.POST("/orders/:order_id/drop", a.riderHandler.DropOrder)
		// Route stop management
		rider.GET("/route", a.riderHandler.GetActiveRoute)
		rider.PUT("/route/stops/:stop_id/arrive", a.riderHandler.ArriveAtStop)
		// Document management
		rider.GET("/documents", a.riderHandler.GetMyDocuments)
		rider.PUT("/documents/:doc_id", a.riderHandler.ReuploadDocument)
		// Earnings
		rider.GET("/earnings", a.orderHandler.GetRiderEarnings)
		rider.GET("/earnings/summary", a.orderHandler.GetRiderEarningsSummary)
	}

	// ── Orders (protected) ─────────────────────────────────────────────────────
	orders := router.Group("/api/orders")
	orders.Use(middleware.AuthMiddleware())
	{
		orders.GET("/estimate", a.orderHandler.EstimateFare)
		orders.POST("", a.orderHandler.CreateOrder)
		orders.POST("/:order_id/claim", a.orderHandler.ClaimOrder)
		orders.POST("/:order_id/reject", a.orderHandler.RejectOrderOffer)
		orders.POST("/:order_id/cancel", a.orderHandler.CancelOrder)
		orders.POST("/:order_id/rate", a.orderHandler.RateRider)
		orders.GET("/history", a.orderHandler.GetCustomerOrderHistory)
		orders.GET("/:order_id", a.orderHandler.GetOrder)
		orders.GET("/:order_id/rider-location", a.orderHandler.GetRiderLocation)
		orders.GET("/:order_id/events", a.orderHandler.GetOrderEvents)
	}

	// ── Promos (protected) ─────────────────────────────────────────────────────
	promos := router.Group("/api/promos")
	promos.Use(middleware.AuthMiddleware())
	{
		promos.GET("/active", a.promoHandler.GetActivePromos)
	}

	// ── Payments ──────────────────────────────────────────────────────────────
	// Initiate + status (auth required)
	orders.POST("/:order_id/pay", a.paymentHandler.InitiatePayment)
	orders.GET("/:order_id/payment", a.paymentHandler.GetPaymentStatus)

	// SSLCommerz callbacks (public — called by SSLCommerz servers)
	payments := router.Group("/api/payments")
	{
		payments.POST("/ipn", a.paymentHandler.IPN)
		payments.POST("/success", a.paymentHandler.Success)
		payments.POST("/fail", a.paymentHandler.Fail)
		payments.POST("/cancel", a.paymentHandler.Cancel)
	}

	// ── WebSocket ──────────────────────────────────────────────────────────────
	router.GET("/ws/connect", ws.ServeWS(a.hub))
	router.GET("/api/ws-ticket", middleware.AuthMiddleware(), ws.IssueTicketHandler)
}

func (a *App) StartWorkers(ctx context.Context) {
	a.orderService.StartTimeoutWorker(ctx)
}
