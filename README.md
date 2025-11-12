# Solar & Wind Energy WhatsApp Assistant

A specialized WhatsApp chatbot built with Go that provides expert assistance for solar and wind energy projects. Uses Twilio for messaging and OpenAI for intelligent responses. The bot remembers conversation history for each user to provide contextual responses and track project progress.

## Features

- **Expert Solar & Wind Energy Assistance**: Specialized knowledge in solar panels, wind turbines, and renewable energy systems
- **Project Progress Tracking**: Help track installations, maintenance, and work orders
- **Technical Support**: Assistance with troubleshooting, system sizing, and performance monitoring
- **Intelligent Responses**: Uses OpenAI's GPT models for accurate and contextual answers
- **Conversation History**: Maintains context for each user (last 20 messages)
- **Automatic Cleanup**: Removes old conversations after 24 hours
- **Thread-Safe Storage**: Handles multiple concurrent users safely
- **Health Check Endpoint**: Monitor bot status
- **Twilio Integration**: Works with both sandbox and production WhatsApp numbers

## Prerequisites

- Go 1.19 or higher
- Twilio account (free tier works)
- OpenAI API account
- ngrok or similar tool for local development (to expose webhook)

## Setup Instructions

### 1. Clone and Install Dependencies

```bash
cd whatsapp-twilio-openai
go mod download
```

### 2. Get Your API Keys

#### OpenAI API Key
1. Go to [OpenAI Platform](https://platform.openai.com/api-keys)
2. Sign in or create an account
3. Navigate to API Keys section
4. Create a new API key and save it

#### Twilio Credentials
1. Go to [Twilio Console](https://console.twilio.com/)
2. Sign up for a free account if you don't have one
3. From the dashboard, copy your:
   - Account SID
   - Auth Token

#### Twilio WhatsApp Sandbox Setup
1. In Twilio Console, go to **Messaging** → **Try it out** → **Send a WhatsApp message**
2. Follow the instructions to join the sandbox (send a WhatsApp message with a code)
3. Note your sandbox WhatsApp number (format: `whatsapp:+14155238886`)

### 3. Configure Environment Variables

```bash
# Copy the example file
cp .env.example .env

# Edit .env with your actual credentials
```

Your `.env` file should look like:
```env
OPENAI_API_KEY=sk-your-actual-key-here
TWILIO_ACCOUNT_SID=ACxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx
TWILIO_AUTH_TOKEN=your_actual_auth_token
TWILIO_PHONE_NUMBER=whatsapp:+14155238886
PORT=3000
```

### 4. Run the Application

```bash
go run main.go
```

You should see:
```
Starting server on port 3000
```

### 5. Expose Your Webhook (For Local Development)

Using ngrok:
```bash
# In a separate terminal
ngrok http 3000
```

Copy the HTTPS forwarding URL (e.g., `https://abc123.ngrok.io`)

### 6. Configure Twilio Webhook

1. Go to Twilio Console → **Messaging** → **Settings** → **WhatsApp Sandbox Settings**
2. Under "When a message comes in", paste your webhook URL:
   ```
   https://abc123.ngrok.io/webhook/whatsapp
   ```
3. Set the HTTP method to **POST**
4. Save the configuration

### 7. Test Your Bot

1. Send a WhatsApp message to your Twilio sandbox number
2. Try questions like:
   - "What size solar panel system do I need for a 2000 sq ft home?"
   - "How do I maintain my wind turbine?"
   - "What's the ROI for solar installation?"
   - "Track my solar panel installation progress"
3. The bot will respond with expert solar/wind energy advice
4. Send multiple messages to test conversation history and project tracking

## API Endpoints

### POST /webhook/whatsapp
Receives incoming WhatsApp messages from Twilio

**Parameters:**
- `From`: Sender's WhatsApp number
- `Body`: Message content
- `To`: Recipient's number (your Twilio number)

### GET /health
Health check endpoint

**Response:**
```json
{
  "status": "healthy",
  "time": "2025-11-12T10:00:00Z"
}
```

## How It Works

1. **Message Reception**: User sends a WhatsApp message about solar/wind energy → Twilio receives it → Twilio sends webhook to your server
2. **History Retrieval**: Server retrieves conversation history for the user's phone number
3. **Expert Processing**: Message + history + solar/wind energy expertise sent to OpenAI for intelligent response
4. **Response Delivery**: Expert solar/wind energy advice sent back via Twilio WhatsApp API
5. **History Update**: Both user message and AI response saved to conversation history for continuous project tracking

## Conversation Management

- **Storage**: In-memory storage (resets on server restart)
- **Limit**: Last 20 messages per user to avoid token limits
- **Cleanup**: Conversations older than 24 hours are automatically cleaned
- **Thread-safe**: Uses mutex locks for concurrent access

## Configuration Options

### Customize OpenAI Model
Edit `main.go:240`:
```go
Model: openai.GPT4oMini, // Change to GPT4 or other models
```

### Adjust Message History Limit
Edit `main.go:132`:
```go
conversationStore := NewConversationStore(20) // Change 20 to your desired limit
```

### Modify System Prompt
Edit `main.go:208-223`:
```go
Content: `You are an expert Solar and Wind Energy Assistant...`, // Customize the bot's expertise and personality
```

### Change Cleanup Duration
Edit `main.go:137`:
```go
conversationStore.CleanupOldConversations(24 * time.Hour) // Change duration
```

## Production Deployment

### For Production Use:

1. **Use Persistent Storage**: Replace in-memory storage with Redis or a database
2. **Get Production WhatsApp Number**:
   - Apply for a Twilio WhatsApp Business account
   - Complete WhatsApp Business verification
   - Get your dedicated WhatsApp number
3. **Use Production Server**: Deploy to a cloud platform (AWS, GCP, Heroku, etc.)
4. **Environment Variables**: Set environment variables in your hosting platform
5. **HTTPS**: Ensure your webhook URL uses HTTPS (required by Twilio)
6. **Monitoring**: Add logging and monitoring tools

### Example Production Deployment (Docker):

```dockerfile
FROM golang:1.21-alpine AS builder
WORKDIR /app
COPY . .
RUN go mod download
RUN go build -o whatsapp-bot

FROM alpine:latest
WORKDIR /root/
COPY --from=builder /app/whatsapp-bot .
COPY .env .
EXPOSE 3000
CMD ["./whatsapp-bot"]
```

## Troubleshooting

### Bot doesn't respond
- Check if the server is running: `curl http://localhost:3000/health`
- Verify ngrok is forwarding properly
- Check Twilio webhook configuration
- Review server logs for errors

### OpenAI errors
- Verify your API key is valid
- Check your OpenAI account has credits
- Review rate limits on your OpenAI plan

### Twilio errors
- Ensure you've joined the WhatsApp sandbox
- Verify webhook URL is correct and accessible
- Check Account SID and Auth Token are correct

## Cost Considerations

- **Twilio**: $0.005 per message (check current pricing)
- **OpenAI**: Varies by model (GPT-4o-mini is cost-effective)
- **Hosting**: Free tiers available on most platforms

## Security Notes

- Never commit your `.env` file
- Keep API keys secure
- Use environment variables in production
- Consider rate limiting for production
- Validate webhook requests from Twilio (add signature verification)

## License

MIT

## Contributing

Feel free to submit issues and enhancement requests!
