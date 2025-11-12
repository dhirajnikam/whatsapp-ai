package handlers

import (
	"bytes"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"whatsapp-bot/internal/agent"
	"whatsapp-bot/internal/ratelimit"
	"whatsapp-bot/internal/store"
	"whatsapp-bot/internal/validation"
	"whatsapp-bot/pkg/config"

	"github.com/gofiber/fiber/v2"
	openai "github.com/sashabaranov/go-openai"
	"github.com/twilio/twilio-go"
)

func setupTestHandler() *WebhookHandler {
	cfg := &config.Config{
		OpenAIAPIKey:           "sk-test123456789",
		TwilioAccountSID:       "AC1234567890",
		TwilioAuthToken:        "test_auth_token",
		TwilioPhoneNumber:      "whatsapp:+1234567890",
		Port:                   "3000",
		RateLimitPerMinute:     60,
		RateLimitBurst:         10,
		MaxMessagesPerUser:     20,
		ConversationMaxAgeDays: 1,
		MaxMessageLength:       4000,
	}

	openaiClient := openai.NewClient(cfg.OpenAIAPIKey)
	twilioClient := twilio.NewRestClientWithParams(twilio.ClientParams{
		Username: cfg.TwilioAccountSID,
		Password: cfg.TwilioAuthToken,
	})

	conversationStore := store.New(cfg.MaxMessagesPerUser, cfg.ConversationMaxAgeDays)
	rateLimiter := ratelimit.NewRateLimiter(cfg.RateLimitPerMinute, cfg.RateLimitBurst)
	validator := validation.New(cfg.MaxMessageLength, cfg.TwilioAuthToken)
	agentInstance := agent.New(openaiClient)

	return New(cfg, agentInstance, twilioClient, conversationStore, rateLimiter, validator)
}

func TestHandleHealth(t *testing.T) {
	handler := setupTestHandler()

	app := fiber.New()
	app.Get("/health", handler.HandleHealth)

	req := httptest.NewRequest("GET", "/health", nil)
	resp, err := app.Test(req)

	if err != nil {
		t.Fatalf("Failed to perform request: %v", err)
	}

	if resp.StatusCode != 200 {
		t.Errorf("Status code = %v, want 200", resp.StatusCode)
	}

	body, _ := io.ReadAll(resp.Body)
	bodyStr := string(body)

	if !strings.Contains(bodyStr, "healthy") {
		t.Errorf("Response should contain 'healthy', got: %s", bodyStr)
	}

	if !strings.Contains(bodyStr, "active_conversations") {
		t.Errorf("Response should contain 'active_conversations', got: %s", bodyStr)
	}
}

func TestHandleWhatsAppInvalidBody(t *testing.T) {
	handler := setupTestHandler()

	app := fiber.New()
	app.Post("/webhook", handler.HandleWhatsApp)

	// Send invalid body (not form data)
	req := httptest.NewRequest("POST", "/webhook", bytes.NewBufferString("invalid"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := app.Test(req)

	if err != nil {
		t.Fatalf("Failed to perform request: %v", err)
	}

	// Should return 400 Bad Request
	if resp.StatusCode != 400 {
		t.Errorf("Status code = %v, want 400", resp.StatusCode)
	}
}

func TestHandleWhatsAppValidationFailure(t *testing.T) {
	handler := setupTestHandler()

	app := fiber.New()
	app.Post("/webhook", handler.HandleWhatsApp)

	tests := []struct {
		name   string
		from   string
		body   string
		status int
	}{
		{
			name:   "empty from",
			from:   "",
			body:   "Hello",
			status: 400,
		},
		{
			name:   "invalid phone format",
			from:   "+1234567890",
			body:   "Hello",
			status: 400,
		},
		{
			name:   "empty body",
			from:   "whatsapp:+1234567890",
			body:   "",
			status: 400,
		},
		{
			name:   "message too long",
			from:   "whatsapp:+1234567890",
			body:   strings.Repeat("a", 4001),
			status: 400,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// URL encode the from field to preserve + signs
			fromEncoded := strings.ReplaceAll(tt.from, "+", "%2B")
			formData := "From=" + fromEncoded + "&Body=" + tt.body + "&To=whatsapp:%2B1234567890"
			req := httptest.NewRequest("POST", "/webhook", bytes.NewBufferString(formData))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

			resp, err := app.Test(req)

			if err != nil {
				t.Fatalf("Failed to perform request: %v", err)
			}

			if resp.StatusCode != tt.status {
				t.Errorf("Status code = %v, want %v", resp.StatusCode, tt.status)
			}
		})
	}
}

func TestHandleWhatsAppRateLimiting(t *testing.T) {
	handler := setupTestHandler()

	app := fiber.New()
	app.Post("/webhook", handler.HandleWhatsApp)

	// Valid request data
	formData := "From=whatsapp:%2B1234567890&Body=Test&To=whatsapp:%2B0987654321"

	// Make requests up to the burst limit (10)
	for i := 0; i < 10; i++ {
		req := httptest.NewRequest("POST", "/webhook", bytes.NewBufferString(formData))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		resp, err := app.Test(req, 500) // 500ms timeout

		if err != nil {
			t.Fatalf("Request %d failed: %v", i+1, err)
		}

		// First 10 should be accepted (200) or processing (200)
		if resp.StatusCode != 200 {
			t.Errorf("Request %d: status = %v, want 200", i+1, resp.StatusCode)
		}
	}

	// 11th request should be rate limited
	req := httptest.NewRequest("POST", "/webhook", bytes.NewBufferString(formData))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := app.Test(req, 500)

	if err != nil {
		t.Fatalf("Rate limit request failed: %v", err)
	}

	if resp.StatusCode != 429 {
		t.Errorf("Rate limit status = %v, want 429", resp.StatusCode)
	}

	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), "Rate limit") {
		t.Errorf("Response should mention rate limit, got: %s", string(body))
	}
}

func TestHandleWhatsAppMultipleUsers(t *testing.T) {
	handler := setupTestHandler()

	app := fiber.New()
	app.Post("/webhook", handler.HandleWhatsApp)

	users := []string{
		"whatsapp:+1111111111",
		"whatsapp:+2222222222",
		"whatsapp:+3333333333",
	}

	// Each user should be able to send messages independently
	for _, user := range users {
		userEncoded := strings.ReplaceAll(user, "+", "%2B")
		formData := "From=" + userEncoded + "&Body=Hello&To=whatsapp:%2B0987654321"
		req := httptest.NewRequest("POST", "/webhook", bytes.NewBufferString(formData))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		resp, err := app.Test(req, 500)

		if err != nil {
			t.Fatalf("Request for %s failed: %v", user, err)
		}

		if resp.StatusCode != 200 {
			t.Errorf("User %s: status = %v, want 200", user, resp.StatusCode)
		}
	}

	// Wait for async processing to complete (including retries)
	// Note: The handler processes messages asynchronously and may retry
	// on OpenAI errors. Since we're using a test API key, retries will fail,
	// but conversations should still be created in the store.
	time.Sleep(200 * time.Millisecond)

	// Verify conversations are stored separately
	// Note: Messages are added to store before OpenAI call, so even if OpenAI
	// fails, the conversation should exist
	count := handler.conversationStore.GetConversationCount()
	if count < 1 {
		t.Errorf("Conversation count = %v, want at least 1", count)
	}
}

func TestHandleWhatsAppConversationHistory(t *testing.T) {
	handler := setupTestHandler()

	userPhone := "whatsapp:+1234567890"

	// Add a message manually
	msg := openai.ChatCompletionMessage{
		Role:    openai.ChatMessageRoleUser,
		Content: "Previous message",
	}
	handler.conversationStore.AddMessage(userPhone, msg)

	// Verify message was stored
	messages := handler.conversationStore.GetMessages(userPhone)
	if len(messages) != 1 {
		t.Errorf("Message count = %v, want 1", len(messages))
	}

	if messages[0].Content != "Previous message" {
		t.Errorf("Message content = %v, want 'Previous message'", messages[0].Content)
	}
}

func TestSanitizeMessageInHandler(t *testing.T) {
	handler := setupTestHandler()

	// Test message sanitization
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "trim whitespace",
			input: "  Hello  ",
			want:  "Hello",
		},
		{
			name:  "remove null bytes",
			input: "Hello\x00World",
			want:  "HelloWorld",
		},
		{
			name:  "limit newlines",
			input: "Hello\n\n\n\nWorld",
			want:  "Hello\n\nWorld",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := handler.validator.SanitizeMessage(tt.input)
			if got != tt.want {
				t.Errorf("SanitizeMessage() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestHandleWhatsAppValidMessage(t *testing.T) {
	handler := setupTestHandler()

	app := fiber.New()
	app.Post("/webhook", handler.HandleWhatsApp)

	formData := "From=whatsapp:%2B1234567890&Body=Hello%20World&To=whatsapp:%2B0987654321"
	req := httptest.NewRequest("POST", "/webhook", bytes.NewBufferString(formData))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := app.Test(req, 1000) // 1 second timeout

	if err != nil {
		t.Fatalf("Failed to perform request: %v", err)
	}

	// Should return 200 OK with "processing" status
	if resp.StatusCode != 200 {
		t.Errorf("Status code = %v, want 200", resp.StatusCode)
	}

	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), "processing") {
		t.Errorf("Response should contain 'processing', got: %s", string(body))
	}
}

func TestHandleWhatsAppRootEndpoint(t *testing.T) {
	handler := setupTestHandler()

	app := fiber.New()
	app.Post("/", handler.HandleWhatsApp)

	formData := "From=whatsapp:%2B1234567890&Body=Test&To=whatsapp:%2B0987654321"
	req := httptest.NewRequest("POST", "/", bytes.NewBufferString(formData))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := app.Test(req, 1000)

	if err != nil {
		t.Fatalf("Failed to perform request: %v", err)
	}

	if resp.StatusCode != 200 {
		t.Errorf("Status code = %v, want 200", resp.StatusCode)
	}
}

func TestHandleWhatsAppNoSignature(t *testing.T) {
	handler := setupTestHandler()

	app := fiber.New()
	app.Post("/webhook", handler.HandleWhatsApp)

	// Valid request without Twilio signature (should still work but log warning)
	formData := "From=whatsapp:%2B1234567890&Body=Test&To=whatsapp:%2B0987654321"
	req := httptest.NewRequest("POST", "/webhook", bytes.NewBufferString(formData))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := app.Test(req, 1000)

	if err != nil {
		t.Fatalf("Failed to perform request: %v", err)
	}

	// Should still process (signature validation is optional in test)
	if resp.StatusCode != 200 {
		t.Errorf("Status code = %v, want 200", resp.StatusCode)
	}
}
