package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"whatsapp-bot/internal/agent"
	"whatsapp-bot/internal/handlers"
	"whatsapp-bot/internal/ratelimit"
	"whatsapp-bot/internal/store"
	"whatsapp-bot/internal/validation"
	"whatsapp-bot/pkg/config"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/recover"
	openai "github.com/sashabaranov/go-openai"
	"github.com/twilio/twilio-go"
)

func main() {
	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Failed to load configuration: %v", err)
	}

	log.Println("========================================")
	log.Println("Solar & Wind Energy Assistant v2.0")
	log.Println("========================================")
	log.Printf("Configuration loaded successfully")
	log.Printf("Rate limit: %d requests/minute (burst: %d)", cfg.RateLimitPerMinute, cfg.RateLimitBurst)
	log.Printf("Max message length: %d characters", cfg.MaxMessageLength)
	log.Printf("Max messages per user: %d", cfg.MaxMessagesPerUser)
	log.Printf("Conversation max age: %d days", cfg.ConversationMaxAgeDays)

	// Initialize OpenAI client
	openaiClient := openai.NewClient(cfg.OpenAIAPIKey)
	log.Println("✓ OpenAI client initialized")

	// Initialize Twilio client
	twilioClient := twilio.NewRestClientWithParams(twilio.ClientParams{
		Username: cfg.TwilioAccountSID,
		Password: cfg.TwilioAuthToken,
	})
	log.Println("✓ Twilio client initialized")

	// Initialize conversation store
	conversationStore := store.New(cfg.MaxMessagesPerUser, cfg.ConversationMaxAgeDays)
	log.Println("✓ Conversation store initialized")

	// Initialize rate limiter
	rateLimiter := ratelimit.NewRateLimiter(cfg.RateLimitPerMinute, cfg.RateLimitBurst)
	log.Println("✓ Rate limiter initialized")

	// Initialize validator
	validator := validation.New(cfg.MaxMessageLength, cfg.TwilioAuthToken)
	log.Println("✓ Validator initialized")

	// Initialize agent
	agentInstance := agent.New(openaiClient)
	log.Println("✓ AI agent initialized with function calling")

	// Initialize webhook handler
	webhookHandler := handlers.New(
		cfg,
		agentInstance,
		twilioClient,
		conversationStore,
		rateLimiter,
		validator,
	)
	log.Println("✓ Webhook handler initialized")

	// Create Fiber app
	app := fiber.New(fiber.Config{
		AppName:               "Solar & Wind Energy Assistant v2.0",
		DisableStartupMessage: true,
		ReadTimeout:           10 * time.Second,
		WriteTimeout:          10 * time.Second,
		IdleTimeout:           120 * time.Second,
	})

	// Add recover middleware to handle panics
	app.Use(recover.New(recover.Config{
		EnableStackTrace: true,
	}))

	// Health check endpoint
	app.Get("/health", webhookHandler.HandleHealth)

	// WhatsApp webhook endpoints
	app.Post("/webhook/whatsapp", webhookHandler.HandleWhatsApp)
	app.Post("/", webhookHandler.HandleWhatsApp)

	// Start server in a goroutine
	go func() {
		log.Println("========================================")
		log.Printf("Server starting on port %s", cfg.Port)
		log.Printf("Date: %s", time.Now().Format("Monday, January 2, 2006"))
		log.Printf("Time: %s", time.Now().Format("3:04 PM MST"))
		log.Println("Endpoints:")
		log.Println("  - Health: GET /health")
		log.Println("  - Webhook: POST /webhook/whatsapp")
		log.Println("========================================")
		log.Println("✓ Server ready to accept requests")

		if err := app.Listen(":" + cfg.Port); err != nil {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit

	log.Println("\n========================================")
	log.Println("Shutting down server...")
	log.Println("========================================")

	if err := app.Shutdown(); err != nil {
		log.Printf("Error during shutdown: %v", err)
	}

	log.Println("✓ Server stopped gracefully")
}
