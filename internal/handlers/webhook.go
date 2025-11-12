package handlers

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"whatsapp-bot/internal/agent"
	"whatsapp-bot/internal/ratelimit"
	"whatsapp-bot/internal/store"
	"whatsapp-bot/internal/validation"
	"whatsapp-bot/pkg/config"

	"github.com/gofiber/fiber/v2"
	openai "github.com/sashabaranov/go-openai"
	"github.com/twilio/twilio-go"
	twilioApi "github.com/twilio/twilio-go/rest/api/v2010"
)

// WhatsAppMessage represents incoming WhatsApp message from Twilio
type WhatsAppMessage struct {
	From string `form:"From"`
	Body string `form:"Body"`
	To   string `form:"To"`
}

// WebhookHandler handles WhatsApp webhook requests
type WebhookHandler struct {
	config            *config.Config
	agent             *agent.Agent
	twilioClient      *twilio.RestClient
	conversationStore *store.ConversationStore
	rateLimiter       *ratelimit.RateLimiter
	validator         *validation.Validator
}

// New creates a new webhook handler
func New(
	cfg *config.Config,
	agentInstance *agent.Agent,
	twilioClient *twilio.RestClient,
	conversationStore *store.ConversationStore,
	rateLimiter *ratelimit.RateLimiter,
	validator *validation.Validator,
) *WebhookHandler {
	return &WebhookHandler{
		config:            cfg,
		agent:             agentInstance,
		twilioClient:      twilioClient,
		conversationStore: conversationStore,
		rateLimiter:       rateLimiter,
		validator:         validator,
	}
}

// HandleWhatsApp handles incoming WhatsApp messages
func (h *WebhookHandler) HandleWhatsApp(c *fiber.Ctx) error {
	timestamp := time.Now().Format("2006-01-02 15:04:05")

	// Parse message
	var msg WhatsAppMessage
	if err := c.BodyParser(&msg); err != nil {
		log.Printf("[%s] [ERROR] Failed to parse message: %v", timestamp, err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid message format",
		})
	}

	// Validate Twilio signature (security)
	twilioSignature := c.Get("X-Twilio-Signature")
	if twilioSignature != "" {
		// Build form data map for signature validation
		formData := map[string]string{
			"From": msg.From,
			"Body": msg.Body,
			"To":   msg.To,
		}

		// Get the full URL
		urlStr := fmt.Sprintf("%s://%s%s", c.Protocol(), c.Hostname(), c.OriginalURL())

		// Validate signature
		if !h.validator.ValidateTwilioSignature(twilioSignature, urlStr, formData) {
			log.Printf("[%s] [SECURITY] Invalid Twilio signature from %s", timestamp, msg.From)
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": "Invalid signature",
			})
		}
	} else {
		log.Printf("[%s] [WARNING] No Twilio signature provided - signature validation skipped", timestamp)
	}

	// Sanitize message body
	msg.Body = h.validator.SanitizeMessage(msg.Body)

	// Validate message
	if err := h.validator.ValidateMessage(msg.From, msg.Body); err != nil {
		log.Printf("[%s] [ERROR] Message validation failed from %s: %v", timestamp, msg.From, err)
		errorMsg := fmt.Sprintf("Invalid message: %s", err.Error())
		_ = h.sendWhatsAppMessage(msg.From, errorMsg)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": err.Error(),
		})
	}

	log.Printf("[%s] [RECEIVED] Message from %s: %s", timestamp, msg.From, msg.Body)

	// Check rate limit
	if !h.rateLimiter.Allow(msg.From) {
		remaining := h.rateLimiter.RemainingTokens(msg.From)
		log.Printf("[%s] [RATE_LIMIT] User %s exceeded rate limit (remaining: %.2f)", timestamp, msg.From, remaining)

		errorMsg := "You're sending messages too quickly. Please wait a moment and try again."
		_ = h.sendWhatsAppMessage(msg.From, errorMsg)

		return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
			"error": "Rate limit exceeded",
		})
	}

	// Process message asynchronously to avoid timeout
	go h.processMessage(msg, timestamp)

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"status": "processing",
	})
}

// processMessage processes the WhatsApp message
func (h *WebhookHandler) processMessage(msg WhatsAppMessage, timestamp string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	userPhone := msg.From

	// Get conversation history
	conversationHistory := h.conversationStore.GetMessages(userPhone)

	if len(conversationHistory) == 0 {
		log.Printf("[%s] [NEW_USER] Starting new conversation with %s", timestamp, userPhone)
	} else {
		log.Printf("[%s] [RETURNING_USER] %s has %d messages in history", timestamp, userPhone, len(conversationHistory))
	}

	// Add user message to history
	userMessage := openai.ChatCompletionMessage{
		Role:    openai.ChatMessageRoleUser,
		Content: msg.Body,
	}
	h.conversationStore.AddMessage(userPhone, userMessage)

	// Prepare messages for AI
	messages := append(conversationHistory, userMessage)

	// Add system message if new conversation
	if len(conversationHistory) == 0 {
		systemMessage := openai.ChatCompletionMessage{
			Role:    openai.ChatMessageRoleSystem,
			Content: agent.GetSystemPrompt(),
		}
		messages = append([]openai.ChatCompletionMessage{systemMessage}, messages...)
	}

	// Get AI response with retry logic
	var response string
	var err error

	maxRetries := 3
	for attempt := 1; attempt <= maxRetries; attempt++ {
		response, err = h.agent.GetResponse(ctx, messages)
		if err == nil {
			break
		}

		log.Printf("[%s] [RETRY] Attempt %d/%d failed for %s: %v", timestamp, attempt, maxRetries, userPhone, err)

		if attempt < maxRetries {
			time.Sleep(time.Duration(attempt) * time.Second)
		}
	}

	if err != nil {
		log.Printf("[%s] [ERROR] All retry attempts failed for %s: %v", timestamp, userPhone, err)
		response = "I apologize, but I'm experiencing technical difficulties. Please try again in a moment. If the issue persists, contact our support team."
	} else {
		log.Printf("[%s] [SUCCESS] Generated response for %s (length: %d chars)", timestamp, userPhone, len(response))
	}

	// Check for image generation (legacy support)
	if strings.Contains(response, "[GENERATE_IMAGE:") {
		h.handleImageGeneration(msg.From, response, timestamp)
		return
	}

	// Add assistant response to history
	assistantMessage := openai.ChatCompletionMessage{
		Role:    openai.ChatMessageRoleAssistant,
		Content: response,
	}
	h.conversationStore.AddMessage(userPhone, assistantMessage)

	// Send response
	if err := h.sendWhatsAppMessage(msg.From, response); err != nil {
		log.Printf("[%s] [ERROR] Failed to send message to %s: %v", timestamp, msg.From, err)
		return
	}

	log.Printf("[%s] [COMPLETE] Message exchange completed for %s", timestamp, msg.From)
}

// handleImageGeneration handles image generation requests
func (h *WebhookHandler) handleImageGeneration(to, response, timestamp string) {
	start := strings.Index(response, "[GENERATE_IMAGE:")
	end := strings.Index(response[start:], "]")
	if end == -1 {
		return
	}

	imagePrompt := strings.TrimSpace(response[start+16 : start+end])
	textResponse := strings.TrimSpace(strings.Replace(response, response[start:start+end+1], "", 1))

	log.Printf("[%s] [IMAGE] Generating image for %s: %s", timestamp, to, imagePrompt)

	// Send text response first if exists
	if textResponse != "" {
		if err := h.sendWhatsAppMessage(to, textResponse); err != nil {
			log.Printf("[%s] [ERROR] Failed to send text: %v", timestamp, err)
		}
	}

	// Generate image
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	imageURL, err := h.generateImage(ctx, imagePrompt)
	if err != nil {
		log.Printf("[%s] [ERROR] Image generation failed: %v", timestamp, err)
		errorMsg := "I tried to generate an image but encountered an error. Please try again."
		_ = h.sendWhatsAppMessage(to, errorMsg)
		return
	}

	// Send image
	imageCaption := "Here's a visualization for your solar/wind energy project"
	if err := h.sendWhatsAppImage(to, imageCaption, imageURL); err != nil {
		log.Printf("[%s] [ERROR] Failed to send image: %v", timestamp, err)
	} else {
		log.Printf("[%s] [IMAGE_SENT] Successfully sent to %s", timestamp, to)
	}
}

// sendWhatsAppMessage sends a text message via Twilio
func (h *WebhookHandler) sendWhatsAppMessage(to, body string) error {
	params := &twilioApi.CreateMessageParams{}
	params.SetFrom(h.config.TwilioPhoneNumber)
	params.SetTo(to)
	params.SetBody(body)

	resp, err := h.twilioClient.Api.CreateMessage(params)
	if err != nil {
		return fmt.Errorf("failed to send message: %w", err)
	}

	if resp.Sid != nil {
		log.Printf("[TWILIO] Message sent. SID: %s", *resp.Sid)
	}

	return nil
}

// sendWhatsAppImage sends an image via Twilio
func (h *WebhookHandler) sendWhatsAppImage(to, body, imageURL string) error {
	params := &twilioApi.CreateMessageParams{}
	params.SetFrom(h.config.TwilioPhoneNumber)
	params.SetTo(to)
	params.SetBody(body)
	params.SetMediaUrl([]string{imageURL})

	resp, err := h.twilioClient.Api.CreateMessage(params)
	if err != nil {
		return fmt.Errorf("failed to send image: %w", err)
	}

	if resp.Sid != nil {
		log.Printf("[TWILIO] Image sent. SID: %s", *resp.Sid)
	}

	return nil
}

// generateImage generates an image using DALL-E
func (h *WebhookHandler) generateImage(ctx context.Context, prompt string) (string, error) {
	client := openai.NewClient(h.config.OpenAIAPIKey)

	req := openai.ImageRequest{
		Prompt:         prompt,
		N:              1,
		Size:           openai.CreateImageSize1024x1024,
		Model:          openai.CreateImageModelDallE3,
		Quality:        openai.CreateImageQualityStandard,
		ResponseFormat: openai.CreateImageResponseFormatURL,
	}

	resp, err := client.CreateImage(ctx, req)
	if err != nil {
		return "", fmt.Errorf("image generation error: %w", err)
	}

	if len(resp.Data) == 0 {
		return "", fmt.Errorf("no image generated")
	}

	return resp.Data[0].URL, nil
}

// HandleHealth handles health check requests
func (h *WebhookHandler) HandleHealth(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{
		"status":              "healthy",
		"time":                time.Now(),
		"active_conversations": h.conversationStore.GetConversationCount(),
	})
}
