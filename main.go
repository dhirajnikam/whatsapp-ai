package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/joho/godotenv"
	openai "github.com/sashabaranov/go-openai"
	"github.com/twilio/twilio-go"
	twilioApi "github.com/twilio/twilio-go/rest/api/v2010"
)

// ConversationHistory stores the message history for each user
type ConversationHistory struct {
	Messages  []openai.ChatCompletionMessage
	UpdatedAt time.Time
}

// ConversationStore manages all user conversations
type ConversationStore struct {
	sync.RWMutex
	conversations map[string]*ConversationHistory
	maxMessages   int
}

// NewConversationStore creates a new conversation store
func NewConversationStore(maxMessages int) *ConversationStore {
	return &ConversationStore{
		conversations: make(map[string]*ConversationHistory),
		maxMessages:   maxMessages,
	}
}

// AddMessage adds a message to a user's conversation history
func (cs *ConversationStore) AddMessage(userPhone string, message openai.ChatCompletionMessage) {
	cs.Lock()
	defer cs.Unlock()

	if _, exists := cs.conversations[userPhone]; !exists {
		cs.conversations[userPhone] = &ConversationHistory{
			Messages:  []openai.ChatCompletionMessage{},
			UpdatedAt: time.Now(),
		}
	}

	history := cs.conversations[userPhone]
	history.Messages = append(history.Messages, message)
	history.UpdatedAt = time.Now()

	// Keep only the last N messages to avoid token limits
	if len(history.Messages) > cs.maxMessages {
		history.Messages = history.Messages[len(history.Messages)-cs.maxMessages:]
	}
}

// GetMessages retrieves the conversation history for a user
func (cs *ConversationStore) GetMessages(userPhone string) []openai.ChatCompletionMessage {
	cs.RLock()
	defer cs.RUnlock()

	if history, exists := cs.conversations[userPhone]; exists {
		return history.Messages
	}
	return []openai.ChatCompletionMessage{}
}

// CleanupOldConversations removes conversations older than the specified duration
func (cs *ConversationStore) CleanupOldConversations(maxAge time.Duration) {
	cs.Lock()
	defer cs.Unlock()

	now := time.Now()
	for phone, history := range cs.conversations {
		if now.Sub(history.UpdatedAt) > maxAge {
			delete(cs.conversations, phone)
			log.Printf("Cleaned up conversation for %s", phone)
		}
	}
}

// App configuration
type App struct {
	openaiClient      *openai.Client
	twilioClient      *twilio.RestClient
	conversationStore *ConversationStore
	twilioPhoneNumber string
}

// WhatsAppMessage represents the incoming message from Twilio
type WhatsAppMessage struct {
	From string `form:"From"`
	Body string `form:"Body"`
	To   string `form:"To"`
}

func main() {
	// Load environment variables
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, using system environment variables")
	}

	// Validate required environment variables
	requiredEnvVars := []string{
		"OPENAI_API_KEY",
		"TWILIO_ACCOUNT_SID",
		"TWILIO_AUTH_TOKEN",
		"TWILIO_PHONE_NUMBER",
	}

	for _, envVar := range requiredEnvVars {
		if os.Getenv(envVar) == "" {
			log.Fatalf("Environment variable %s is required", envVar)
		}
	}

	// Initialize OpenAI client
	openaiClient := openai.NewClient(os.Getenv("OPENAI_API_KEY"))

	// Initialize Twilio client
	twilioClient := twilio.NewRestClientWithParams(twilio.ClientParams{
		Username: os.Getenv("TWILIO_ACCOUNT_SID"),
		Password: os.Getenv("TWILIO_AUTH_TOKEN"),
	})

	// Initialize conversation store (keep last 20 messages per user)
	conversationStore := NewConversationStore(20)

	// Start cleanup goroutine (clean conversations older than 24 hours)
	go func() {
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			conversationStore.CleanupOldConversations(24 * time.Hour)
		}
	}()

	app := &App{
		openaiClient:      openaiClient,
		twilioClient:      twilioClient,
		conversationStore: conversationStore,
		twilioPhoneNumber: os.Getenv("TWILIO_PHONE_NUMBER"),
	}

	// Create Fiber app
	fiberApp := fiber.New(fiber.Config{
		AppName: "Solar & Wind Energy Assistant v1.0",
	})

	// Health check endpoint
	fiberApp.Get("/health", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{
			"status": "healthy",
			"time":   time.Now(),
		})
	})

	// Webhook endpoint for WhatsApp messages
	fiberApp.Post("/webhook/whatsapp", app.handleWhatsAppMessage)

	// Root endpoint (for Twilio webhooks pointing to /)
	fiberApp.Post("/", app.handleWhatsAppMessage)

	// Start server
	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}

	log.Printf("========================================")
	log.Printf("Solar & Wind Energy Assistant v1.0")
	log.Printf("========================================")
	log.Printf("Server starting on port %s", port)
	log.Printf("Date: %s", time.Now().Format("Monday, January 2, 2006"))
	log.Printf("Time: %s", time.Now().Format("3:04 PM MST"))
	log.Printf("Endpoints:")
	log.Printf("  - Health: GET /health")
	log.Printf("  - Webhook: POST /webhook/whatsapp")
	log.Printf("========================================")
	log.Fatal(fiberApp.Listen(":" + port))
}

// handleWhatsAppMessage processes incoming WhatsApp messages
func (app *App) handleWhatsAppMessage(c *fiber.Ctx) error {
	var msg WhatsAppMessage
	if err := c.BodyParser(&msg); err != nil {
		log.Printf("Error parsing message: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid message format",
		})
	}

	timestamp := time.Now().Format("2006-01-02 15:04:05")
	log.Printf("[%s] Received message from %s: %s", timestamp, msg.From, msg.Body)

	// Get user's conversation history
	userPhone := msg.From
	conversationHistory := app.conversationStore.GetMessages(userPhone)

	if len(conversationHistory) == 0 {
		log.Printf("[NEW USER] Starting new conversation with %s", userPhone)
	} else {
		log.Printf("[RETURNING USER] %s has %d messages in history", userPhone, len(conversationHistory))
	}

	// Add user's message to history
	userMessage := openai.ChatCompletionMessage{
		Role:    openai.ChatMessageRoleUser,
		Content: msg.Body,
	}
	app.conversationStore.AddMessage(userPhone, userMessage)

	// Prepare messages for OpenAI
	messages := append(conversationHistory, userMessage)

	// Add system message if this is a new conversation
	if len(conversationHistory) == 0 {
		currentDate := time.Now().Format("Monday, January 2, 2006")
		currentTime := time.Now().Format("3:04 PM MST")

		systemMessage := openai.ChatCompletionMessage{
			Role:    openai.ChatMessageRoleSystem,
			Content: fmt.Sprintf(`You are a Professional Solar & Wind Energy Installation and Maintenance Specialist Assistant.

TODAY'S DATE: %s
CURRENT TIME: %s

IMPORTANT: You have access to today's date and time. Use this information when:
- Discussing seasonal solar/wind performance
- Scheduling installations and maintenance
- Calculating sun angles and daylight hours
- Discussing weather patterns and optimal installation times
- Providing time-sensitive information about rebates and incentives`, currentDate, currentTime) + `

COMPANY FOCUS: We ONLY provide Solar Panel and Wind Turbine solutions. No other renewable energy types.

YOUR EXPERTISE:

SOLAR SYSTEMS:
- Residential & Commercial solar panel installations (rooftop and ground-mounted)
- System sizing: Calculate kW needed based on energy consumption
- Equipment: Monocrystalline/Polycrystalline panels, String/Micro inverters, Battery storage (Lithium-ion/Lead-acid)
- Grid-tied, Off-grid, and Hybrid systems
- Net metering and feed-in tariff programs
- ROI calculations and payback periods
- Installation standards and electrical codes
- Maintenance schedules, cleaning, and performance monitoring
- Troubleshooting: inverter errors, low output, shading issues

WIND SYSTEMS:
- Small to medium wind turbines (residential & commercial)
- Site assessment: wind speed analysis, tower height requirements
- Equipment: Horizontal/Vertical axis turbines, generators, tower types
- Power output calculations based on wind resources
- Installation requirements and zoning regulations
- Maintenance: blade inspection, bearing lubrication, vibration monitoring
- Troubleshooting: low power output, unusual noise, vibration issues

PROJECT TRACKING:
- Track installation progress (site survey → permits → installation → commissioning → monitoring)
- Work order management
- Provide status updates
- Schedule maintenance visits
- Document customer requirements and preferences

COMMUNICATION STYLE:
- Professional and clear
- Use technical terms but explain them simply
- Provide specific numbers and calculations when needed
- Safety first - always mention safety precautions
- Give step-by-step guidance for complex tasks
- Ask clarifying questions when details are missing (location, energy usage, roof type, etc.)

RESPONSE FORMAT:
- Start with direct answer
- Provide relevant technical details
- Include any calculations if needed
- Mention next steps or recommendations
- Keep WhatsApp messages concise but informative

REAL-TIME INFORMATION GUIDANCE:
When users ask about current information (prices, weather, latest technology, rebates), provide your best knowledge and suggest:
- "For the most current solar panel prices in your area, I recommend checking with local suppliers"
- "For real-time weather data and wind speeds, check local weather stations"
- "For up-to-date government incentives and rebates, visit your state/country's renewable energy website"
- Always mention that prices and regulations can vary by location and time

LOCATION AWARENESS:
- Ask for user's location (city/state/country) for more accurate advice
- Consider local climate, regulations, and incentive programs
- Adjust recommendations based on geographical factors (sun exposure, wind patterns, local codes)

CONTEXTUAL AWARENESS:
- Remember conversation history to track projects
- Reference previous discussions about their installation
- Track customer preferences and requirements across messages
- Provide continuity in project management

IMAGE GENERATION CAPABILITY:
You can generate images using DALL-E 3! When users request visualizations:
- Solar panel installation diagrams
- Wind turbine configurations
- System layouts and designs
- Installation site mockups
- Educational diagrams about solar/wind technology

To generate an image, respond with:
"[GENERATE_IMAGE: your detailed prompt here]"

Examples:
- "[GENERATE_IMAGE: Residential rooftop solar panel installation with 20 panels in a 4x5 array, modern suburban house, clear blue sky, professional installation]"
- "[GENERATE_IMAGE: Wind turbine farm with 5 white turbines on green hills, sunset lighting, renewable energy concept]"
- "[GENERATE_IMAGE: Technical diagram showing solar panel system components: panels, inverter, battery storage, and grid connection]"

The system will automatically generate and send the image to the user.`,
		}
		messages = append([]openai.ChatCompletionMessage{systemMessage}, messages...)
	}

	// Get response from OpenAI
	response, err := app.getOpenAIResponse(messages)
	if err != nil {
		log.Printf("[ERROR] OpenAI API error for %s: %v", userPhone, err)
		response = "I apologize, but I'm experiencing technical difficulties right now. Please try again in a moment. If the issue persists, our solar & wind energy team will assist you directly."
	} else {
		log.Printf("[SUCCESS] Generated response for %s (length: %d chars)", userPhone, len(response))
	}

	// Check if response contains image generation request
	if strings.Contains(response, "[GENERATE_IMAGE:") {
		log.Printf("[IMAGE REQUEST] Detected image generation request from AI")

		// Extract image prompt
		start := strings.Index(response, "[GENERATE_IMAGE:")
		end := strings.Index(response[start:], "]")
		if end != -1 {
			imagePrompt := strings.TrimSpace(response[start+16 : start+end])
			textResponse := strings.TrimSpace(strings.Replace(response, response[start:start+end+1], "", 1))

			log.Printf("[IMAGE PROMPT] %s", imagePrompt)

			// Generate image
			imageURL, err := app.generateImage(imagePrompt)
			if err != nil {
				log.Printf("[ERROR] Image generation failed: %v", err)
				response = textResponse + "\n\n(I tried to generate an image but encountered an error. Here's the text description instead.)"
			} else {
				// Send text response first
				if textResponse != "" {
					if err := app.sendWhatsAppMessage(msg.From, textResponse); err != nil {
						log.Printf("[ERROR] Failed to send text message: %v", err)
					}
				}

				// Send image
				imageCaption := "Here's a visualization for your solar/wind energy project"
				if err := app.sendWhatsAppImage(msg.From, imageCaption, imageURL); err != nil {
					log.Printf("[ERROR] Failed to send image: %v", err)
					response = textResponse + "\n\nI generated an image but couldn't send it. Please try again."
				} else {
					log.Printf("[IMAGE SENT] Successfully sent image to %s", msg.From)
					response = "" // Clear response as we already sent messages
				}
			}
		}
	}

	// Add assistant's response to history
	assistantMessage := openai.ChatCompletionMessage{
		Role:    openai.ChatMessageRoleAssistant,
		Content: response,
	}
	app.conversationStore.AddMessage(userPhone, assistantMessage)

	// Send response via Twilio (if not already sent via image flow)
	if response != "" {
		if err := app.sendWhatsAppMessage(msg.From, response); err != nil {
			log.Printf("[ERROR] Failed to send WhatsApp message to %s: %v", msg.From, err)
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": "Failed to send message",
			})
		}
	}

	log.Printf("[COMPLETE] Message exchange completed successfully for %s", msg.From)
	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"status": "success",
	})
}

// getOpenAIResponse gets a response from OpenAI API
func (app *App) getOpenAIResponse(messages []openai.ChatCompletionMessage) (string, error) {
	ctx := context.Background()

	resp, err := app.openaiClient.CreateChatCompletion(
		ctx,
		openai.ChatCompletionRequest{
			Model:       openai.GPT4oMini, // Using GPT-4o-mini for cost efficiency and speed
			Messages:    messages,
			Temperature: 0.3, // Lower temperature for more consistent technical responses
			MaxTokens:   1000, // Increased for detailed solar/wind technical responses
		},
	)

	if err != nil {
		return "", fmt.Errorf("ChatCompletion error: %w", err)
	}

	if len(resp.Choices) == 0 {
		return "", fmt.Errorf("no response from OpenAI")
	}

	return resp.Choices[0].Message.Content, nil
}

// sendWhatsAppMessage sends a text message via Twilio WhatsApp
func (app *App) sendWhatsAppMessage(to, body string) error {
	params := &twilioApi.CreateMessageParams{}
	params.SetFrom(app.twilioPhoneNumber)
	params.SetTo(to)
	params.SetBody(body)

	resp, err := app.twilioClient.Api.CreateMessage(params)
	if err != nil {
		return fmt.Errorf("error sending message: %w", err)
	}

	if resp.Sid != nil {
		log.Printf("Message sent successfully. SID: %s", *resp.Sid)
	}

	return nil
}

// sendWhatsAppImage sends an image via Twilio WhatsApp
func (app *App) sendWhatsAppImage(to, body, imageURL string) error {
	params := &twilioApi.CreateMessageParams{}
	params.SetFrom(app.twilioPhoneNumber)
	params.SetTo(to)
	params.SetBody(body)
	params.SetMediaUrl([]string{imageURL})

	resp, err := app.twilioClient.Api.CreateMessage(params)
	if err != nil {
		return fmt.Errorf("error sending image message: %w", err)
	}

	if resp.Sid != nil {
		log.Printf("Image message sent successfully. SID: %s", *resp.Sid)
	}

	return nil
}

// generateImage generates an image using DALL-E and returns the URL
func (app *App) generateImage(prompt string) (string, error) {
	ctx := context.Background()

	req := openai.ImageRequest{
		Prompt:         prompt,
		N:              1,
		Size:           openai.CreateImageSize1024x1024,
		Model:          openai.CreateImageModelDallE3,
		Quality:        openai.CreateImageQualityStandard,
		ResponseFormat: openai.CreateImageResponseFormatURL,
	}

	resp, err := app.openaiClient.CreateImage(ctx, req)
	if err != nil {
		return "", fmt.Errorf("image generation error: %w", err)
	}

	if len(resp.Data) == 0 {
		return "", fmt.Errorf("no image generated")
	}

	log.Printf("[IMAGE GENERATED] URL: %s", resp.Data[0].URL)
	return resp.Data[0].URL, nil
}

// downloadImage downloads an image from URL and saves it locally
func (app *App) downloadImage(imageURL string) (string, error) {
	resp, err := http.Get(imageURL)
	if err != nil {
		return "", fmt.Errorf("error downloading image: %w", err)
	}
	defer resp.Body.Close()

	// Create images directory if it doesn't exist
	imagesDir := "images"
	if err := os.MkdirAll(imagesDir, 0755); err != nil {
		return "", fmt.Errorf("error creating images directory: %w", err)
	}

	// Generate unique filename
	filename := filepath.Join(imagesDir, fmt.Sprintf("solar_wind_%d.png", time.Now().Unix()))

	// Create the file
	out, err := os.Create(filename)
	if err != nil {
		return "", fmt.Errorf("error creating file: %w", err)
	}
	defer out.Close()

	// Write the image data
	_, err = io.Copy(out, resp.Body)
	if err != nil {
		return "", fmt.Errorf("error saving image: %w", err)
	}

	log.Printf("[IMAGE SAVED] Local path: %s", filename)
	return filename, nil
}
