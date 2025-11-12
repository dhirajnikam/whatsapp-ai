package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

// Config holds all application configuration
type Config struct {
	// OpenAI
	OpenAIAPIKey string

	// Twilio
	TwilioAccountSID  string
	TwilioAuthToken   string
	TwilioPhoneNumber string

	// Server
	Port string

	// Rate Limiting
	RateLimitPerMinute int
	RateLimitBurst     int

	// Conversation
	MaxMessagesPerUser     int
	ConversationMaxAgeDays int

	// Validation
	MaxMessageLength int
}

// Load loads configuration from environment variables
func Load() (*Config, error) {
	// Try to load .env file (optional)
	_ = godotenv.Load()

	cfg := &Config{
		OpenAIAPIKey:      os.Getenv("OPENAI_API_KEY"),
		TwilioAccountSID:  os.Getenv("TWILIO_ACCOUNT_SID"),
		TwilioAuthToken:   os.Getenv("TWILIO_AUTH_TOKEN"),
		TwilioPhoneNumber: os.Getenv("TWILIO_PHONE_NUMBER"),
		Port:              getEnvOrDefault("PORT", "3000"),
		RateLimitPerMinute: getEnvAsIntOrDefault("RATE_LIMIT_PER_MINUTE", 10),
		RateLimitBurst:     getEnvAsIntOrDefault("RATE_LIMIT_BURST", 3),
		MaxMessagesPerUser: getEnvAsIntOrDefault("MAX_MESSAGES_PER_USER", 20),
		ConversationMaxAgeDays: getEnvAsIntOrDefault("CONVERSATION_MAX_AGE_DAYS", 1),
		MaxMessageLength:   getEnvAsIntOrDefault("MAX_MESSAGE_LENGTH", 4000),
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("configuration validation failed: %w", err)
	}

	return cfg, nil
}

// Validate validates the configuration
func (c *Config) Validate() error {
	if c.OpenAIAPIKey == "" {
		return fmt.Errorf("OPENAI_API_KEY is required")
	}

	if !strings.HasPrefix(c.OpenAIAPIKey, "sk-") {
		return fmt.Errorf("OPENAI_API_KEY must start with 'sk-'")
	}

	if c.TwilioAccountSID == "" {
		return fmt.Errorf("TWILIO_ACCOUNT_SID is required")
	}

	if !strings.HasPrefix(c.TwilioAccountSID, "AC") {
		return fmt.Errorf("TWILIO_ACCOUNT_SID must start with 'AC'")
	}

	if c.TwilioAuthToken == "" {
		return fmt.Errorf("TWILIO_AUTH_TOKEN is required")
	}

	if c.TwilioPhoneNumber == "" {
		return fmt.Errorf("TWILIO_PHONE_NUMBER is required")
	}

	if !strings.HasPrefix(c.TwilioPhoneNumber, "whatsapp:+") {
		return fmt.Errorf("TWILIO_PHONE_NUMBER must be in format 'whatsapp:+1234567890'")
	}

	if c.RateLimitPerMinute <= 0 {
		return fmt.Errorf("RATE_LIMIT_PER_MINUTE must be positive")
	}

	if c.MaxMessagesPerUser <= 0 {
		return fmt.Errorf("MAX_MESSAGES_PER_USER must be positive")
	}

	if c.MaxMessageLength <= 0 {
		return fmt.Errorf("MAX_MESSAGE_LENGTH must be positive")
	}

	return nil
}

// getEnvOrDefault gets an environment variable or returns default value
func getEnvOrDefault(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// getEnvAsIntOrDefault gets an environment variable as int or returns default
func getEnvAsIntOrDefault(key string, defaultValue int) int {
	valueStr := os.Getenv(key)
	if valueStr == "" {
		return defaultValue
	}

	value, err := strconv.Atoi(valueStr)
	if err != nil {
		return defaultValue
	}

	return value
}
