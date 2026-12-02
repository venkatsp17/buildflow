package app

import (
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"tracker-backend/internal/handlers"
	"tracker-backend/internal/middleware"
	"tracker-backend/internal/models"
)

// NewRouter builds the Gin engine shared by both the local HTTP server
// (cmd/local) and the Lambda entrypoint (cmd/lambda).
func NewRouter(db *gorm.DB, jwtSecret string, corsAllowedOrigins []string) *gin.Engine {
	router := gin.Default()
	router.Use(newCORSMiddleware(corsAllowedOrigins))

	health := handlers.NewHealthHandler(db)
	authHandler := handlers.NewAuthHandler(db, jwtSecret)
	orderHandler := handlers.NewOrderHandler(db)
	customerHandler := handlers.NewCustomerHandler(db)
	productHandler := handlers.NewProductHandler(db)
	geocodeHandler := handlers.NewGeocodeHandler()
	priceListHandler := handlers.NewPriceListHandler(db)
	userHandler := handlers.NewUserHandler(db)
	notificationHandler := handlers.NewNotificationHandler(db)
	pushTokenHandler := handlers.NewPushTokenHandler(db)

	router.GET("/health", health.Health)
	router.GET("/billing-config", middleware.RequireAuth(db, jwtSecret), orderHandler.BillingConfig)

	authGroup := router.Group("/auth")
	authGroup.POST("/login", authHandler.Login)
	authGroup.GET("/me", middleware.RequireAuth(db, jwtSecret), authHandler.Me)
	authGroup.POST("/reset-password", middleware.RequireAuth(db, jwtSecret), authHandler.ResetPassword)

	orderGroup := router.Group("/orders", middleware.RequireAuth(db, jwtSecret))
	orderGroup.GET("", orderHandler.List)
	orderGroup.GET("/summary", orderHandler.Summary)
	orderGroup.GET("/dashboard", middleware.RequireRole(string(models.RoleManager)), orderHandler.ManagerDashboard)
	orderGroup.GET("/priority", orderHandler.Priority)
	orderGroup.GET("/:id", orderHandler.Detail)
	orderGroup.POST("", middleware.RequireRole(string(models.RoleSales), string(models.RoleManager)), orderHandler.Create)
	orderGroup.PATCH("/:id/status", middleware.RequireRole(string(models.RoleManager)), orderHandler.UpdateStatus)

	notificationGroup := router.Group("/notifications", middleware.RequireAuth(db, jwtSecret))
	notificationGroup.GET("", notificationHandler.List)
	notificationGroup.PATCH("/:id/read", notificationHandler.MarkRead)
	notificationGroup.DELETE("/:id", notificationHandler.Delete)
	notificationGroup.DELETE("", notificationHandler.ClearAll)

	pushTokenGroup := router.Group("/push-tokens", middleware.RequireAuth(db, jwtSecret))
	pushTokenGroup.POST("", pushTokenHandler.Register)
	pushTokenGroup.DELETE("", pushTokenHandler.Unregister)

	router.GET("/customers", middleware.RequireAuth(db, jwtSecret), customerHandler.List)
	router.GET("/geocode/search", middleware.RequireAuth(db, jwtSecret), geocodeHandler.Search)

	managerOnly := middleware.RequireRole(string(models.RoleManager))
	superUserOnly := middleware.RequireSuperUser()

	router.GET("/products", middleware.RequireAuth(db, jwtSecret), productHandler.List)
	// Narrower than managerOnly, same as accounts below: every manager can
	// create accounts, but only a super user manager can curate the product
	// catalog (create or disable/enable a product).
	router.POST("/products", middleware.RequireAuth(db, jwtSecret), managerOnly, superUserOnly, productHandler.Create)
	router.PATCH("/products/:id/active", middleware.RequireAuth(db, jwtSecret), managerOnly, superUserOnly, productHandler.SetActive)

	priceListGroup := router.Group("/price-lists", middleware.RequireAuth(db, jwtSecret), managerOnly)
	priceListGroup.GET("", priceListHandler.List)
	priceListGroup.GET("/:id", priceListHandler.Detail)
	priceListGroup.POST("", priceListHandler.Create)
	priceListGroup.PUT("/:id", priceListHandler.Update)

	router.GET("/users", middleware.RequireAuth(db, jwtSecret), managerOnly, userHandler.List)
	router.POST("/users", middleware.RequireAuth(db, jwtSecret), managerOnly, userHandler.CreateUser)
	router.PATCH("/users/:id/price-list", middleware.RequireAuth(db, jwtSecret), managerOnly, userHandler.AssignPriceList)
	// Narrower than managerOnly: every manager can create accounts, but only
	// a super user manager can disable/enable one.
	router.PATCH("/users/:id/active", middleware.RequireAuth(db, jwtSecret), managerOnly, superUserOnly, userHandler.SetUserActive)

	return router
}

// newCORSMiddleware allows the Expo app (web, served from its own origin in
// dev and prod) to call the API. "*" allows any origin — fine here since auth
// uses a Bearer token header, not cookies, so AllowCredentials stays false.
func newCORSMiddleware(allowedOrigins []string) gin.HandlerFunc {
	config := cors.Config{
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization"},
		AllowCredentials: false,
		MaxAge:           12 * time.Hour,
	}

	if len(allowedOrigins) == 1 && allowedOrigins[0] == "*" {
		config.AllowAllOrigins = true
	} else {
		config.AllowOrigins = allowedOrigins
	}

	return cors.New(config)
}
