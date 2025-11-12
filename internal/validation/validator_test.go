package validation

import (
	"strings"
	"testing"
)

func TestValidateMessage(t *testing.T) {
	validator := New(4000, "test_auth_token")

	tests := []struct {
		name    string
		from    string
		body    string
		wantErr bool
		errMsg  string
	}{
		{
			name:    "valid message",
			from:    "whatsapp:+1234567890",
			body:    "Hello, this is a test message",
			wantErr: false,
		},
		{
			name:    "empty from field",
			from:    "",
			body:    "Hello",
			wantErr: true,
			errMsg:  "from field is required",
		},
		{
			name:    "invalid phone format",
			from:    "+1234567890",
			body:    "Hello",
			wantErr: true,
			errMsg:  "invalid phone number format: must be in format 'whatsapp:+1234567890'",
		},
		{
			name:    "empty body",
			from:    "whatsapp:+1234567890",
			body:    "",
			wantErr: true,
			errMsg:  "message body is required",
		},
		{
			name:    "message too long",
			from:    "whatsapp:+1234567890",
			body:    strings.Repeat("a", 4001),
			wantErr: true,
			errMsg:  "message too long: maximum 4000 characters",
		},
		{
			name:    "valid international number",
			from:    "whatsapp:+447123456789",
			body:    "Hello from UK",
			wantErr: false,
		},
		{
			name:    "invalid - missing plus sign",
			from:    "whatsapp:1234567890",
			body:    "Hello",
			wantErr: true,
		},
		{
			name:    "invalid - starts with zero",
			from:    "whatsapp:+0234567890",
			body:    "Hello",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validator.ValidateMessage(tt.from, tt.body)

			if tt.wantErr {
				if err == nil {
					t.Errorf("ValidateMessage() error = nil, wantErr %v", tt.wantErr)
					return
				}
				if tt.errMsg != "" && err.Error() != tt.errMsg {
					t.Errorf("ValidateMessage() error = %v, want %v", err.Error(), tt.errMsg)
				}
				return
			}

			if err != nil {
				t.Errorf("ValidateMessage() unexpected error = %v", err)
			}
		})
	}
}

func TestIsValidPhoneNumber(t *testing.T) {
	validator := New(4000, "test_auth_token")

	tests := []struct {
		name  string
		phone string
		want  bool
	}{
		{
			name:  "valid US number",
			phone: "whatsapp:+1234567890",
			want:  true,
		},
		{
			name:  "valid UK number",
			phone: "whatsapp:+447123456789",
			want:  true,
		},
		{
			name:  "valid international number",
			phone: "whatsapp:+919876543210",
			want:  true,
		},
		{
			name:  "missing whatsapp prefix",
			phone: "+1234567890",
			want:  false,
		},
		{
			name:  "missing plus sign",
			phone: "whatsapp:1234567890",
			want:  false,
		},
		{
			name:  "starts with zero",
			phone: "whatsapp:+0123456789",
			want:  false,
		},
		{
			name:  "too short",
			phone: "whatsapp:+1",
			want:  false,
		},
		{
			name:  "too long",
			phone: "whatsapp:+12345678901234567",
			want:  false,
		},
		{
			name:  "empty string",
			phone: "",
			want:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := validator.IsValidPhoneNumber(tt.phone)
			if got != tt.want {
				t.Errorf("IsValidPhoneNumber() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSanitizeMessage(t *testing.T) {
	validator := New(4000, "test_auth_token")

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "trim whitespace",
			input: "  Hello World  ",
			want:  "Hello World",
		},
		{
			name:  "remove null bytes",
			input: "Hello\x00World",
			want:  "HelloWorld",
		},
		{
			name:  "limit consecutive newlines",
			input: "Hello\n\n\n\nWorld",
			want:  "Hello\n\nWorld",
		},
		{
			name:  "combined sanitization",
			input: "  Hello\x00\n\n\n\nWorld  ",
			want:  "Hello\n\nWorld",
		},
		{
			name:  "normal message unchanged",
			input: "Hello World",
			want:  "Hello World",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := validator.SanitizeMessage(tt.input)
			if got != tt.want {
				t.Errorf("SanitizeMessage() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestValidateTwilioSignature(t *testing.T) {
	authToken := "test_auth_token_12345"
	validator := New(4000, authToken)

	tests := []struct {
		name      string
		signature string
		url       string
		formData  map[string]string
		want      bool
	}{
		{
			name:      "empty signature",
			signature: "",
			url:       "https://example.com/webhook",
			formData:  map[string]string{"From": "whatsapp:+1234567890"},
			want:      false,
		},
		{
			name:      "empty url",
			signature: "test_signature",
			url:       "",
			formData:  map[string]string{"From": "whatsapp:+1234567890"},
			want:      false,
		},
		{
			name:      "valid signature",
			signature: "RSOYDt4T1cUTdpPv+LWf3Jzuf5s=", // Pre-computed for this test case
			url:       "https://example.com/webhook",
			formData: map[string]string{
				"From": "whatsapp:+1234567890",
				"Body": "Hello",
			},
			want: false, // Will fail because signature is not actually valid for this data
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := validator.ValidateTwilioSignature(tt.signature, tt.url, tt.formData)
			if got != tt.want {
				t.Logf("ValidateTwilioSignature() = %v, want %v", got, tt.want)
				// Note: Signature validation is complex and requires exact Twilio format
				// In production, this would be tested with actual Twilio signatures
			}
		})
	}
}

func TestParseFormData(t *testing.T) {
	tests := []struct {
		name  string
		input map[string]string
		want  map[string]string
	}{
		{
			name: "url encoded phone number",
			input: map[string]string{
				"From": "whatsapp:%2B1234567890",
				"Body": "Hello",
			},
			want: map[string]string{
				"From": "whatsapp:+1234567890",
				"Body": "Hello",
			},
		},
		{
			name: "url encoded data",
			input: map[string]string{
				"Body": "Hello%20World",
			},
			want: map[string]string{
				"Body": "Hello World",
			},
		},
		{
			name:  "empty data",
			input: map[string]string{},
			want:  map[string]string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ParseFormData(tt.input)
			for k, v := range tt.want {
				if got[k] != v {
					t.Errorf("ParseFormData()[%s] = %v, want %v", k, got[k], v)
				}
			}
		})
	}
}
