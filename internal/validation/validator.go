package validation

import (
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

var (
	// E.164 phone number regex (international format)
	phoneRegex = regexp.MustCompile(`^whatsapp:\+[1-9]\d{1,14}$`)
)

// Validator provides validation functionality
type Validator struct {
	maxMessageLength int
	twilioAuthToken  string
}

// New creates a new validator
func New(maxMessageLength int, twilioAuthToken string) *Validator {
	return &Validator{
		maxMessageLength: maxMessageLength,
		twilioAuthToken:  twilioAuthToken,
	}
}

// ValidateMessage validates a WhatsApp message
func (v *Validator) ValidateMessage(from, body string) error {
	if from == "" {
		return fmt.Errorf("from field is required")
	}

	if !v.IsValidPhoneNumber(from) {
		return fmt.Errorf("invalid phone number format: must be in format 'whatsapp:+1234567890'")
	}

	if body == "" {
		return fmt.Errorf("message body is required")
	}

	if len(body) > v.maxMessageLength {
		return fmt.Errorf("message too long: maximum %d characters", v.maxMessageLength)
	}

	return nil
}

// IsValidPhoneNumber checks if a phone number is valid E.164 format
func (v *Validator) IsValidPhoneNumber(phone string) bool {
	return phoneRegex.MatchString(phone)
}

// SanitizeMessage sanitizes message content
func (v *Validator) SanitizeMessage(message string) string {
	// Trim whitespace
	message = strings.TrimSpace(message)

	// Remove null bytes
	message = strings.ReplaceAll(message, "\x00", "")

	// Limit consecutive newlines
	for strings.Contains(message, "\n\n\n") {
		message = strings.ReplaceAll(message, "\n\n\n", "\n\n")
	}

	return message
}

// ValidateTwilioSignature validates the X-Twilio-Signature header
// This ensures the request actually came from Twilio
func (v *Validator) ValidateTwilioSignature(signature, url string, formData map[string]string) bool {
	if signature == "" || url == "" {
		return false
	}

	// Build the signature validation string
	data := url

	// Sort keys for consistent ordering
	keys := make([]string, 0, len(formData))
	for k := range formData {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	// Append sorted form data
	for _, k := range keys {
		data += k + formData[k]
	}

	// Compute HMAC-SHA1
	mac := hmac.New(sha1.New, []byte(v.twilioAuthToken))
	mac.Write([]byte(data))
	expectedMAC := mac.Sum(nil)

	// Base64 encode
	expectedSignature := base64.StdEncoding.EncodeToString(expectedMAC)

	// Compare signatures
	return hmac.Equal([]byte(signature), []byte(expectedSignature))
}

// ValidateTwilioSignatureSHA256 validates using SHA256 (newer Twilio method)
func (v *Validator) ValidateTwilioSignatureSHA256(signature, urlStr string, formData map[string]string) bool {
	if signature == "" || urlStr == "" {
		return false
	}

	// Build the signature validation string
	data := urlStr

	// Sort keys for consistent ordering
	keys := make([]string, 0, len(formData))
	for k := range formData {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	// Append sorted form data
	for _, k := range keys {
		data += k + formData[k]
	}

	// Compute HMAC-SHA256
	mac := hmac.New(sha256.New, []byte(v.twilioAuthToken))
	mac.Write([]byte(data))
	expectedMAC := mac.Sum(nil)

	// Base64 encode
	expectedSignature := base64.StdEncoding.EncodeToString(expectedMAC)

	// Compare signatures
	return hmac.Equal([]byte(signature), []byte(expectedSignature))
}

// ParseFormData parses form data from a map (for Fiber compatibility)
func ParseFormData(data map[string]string) map[string]string {
	result := make(map[string]string)
	for k, v := range data {
		// URL decode values
		decoded, err := url.QueryUnescape(v)
		if err != nil {
			result[k] = v
		} else {
			result[k] = decoded
		}
	}
	return result
}
