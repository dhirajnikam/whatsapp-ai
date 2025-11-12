package config

import (
	"os"
	"testing"
)

func TestLoad(t *testing.T) {
	tests := []struct {
		name    string
		envVars map[string]string
		wantErr bool
		errMsg  string
	}{
		{
			name: "valid configuration",
			envVars: map[string]string{
				"OPENAI_API_KEY":      "sk-test123456789",
				"TWILIO_ACCOUNT_SID":  "AC1234567890abcdef",
				"TWILIO_AUTH_TOKEN":   "test_auth_token",
				"TWILIO_PHONE_NUMBER": "whatsapp:+1234567890",
				"PORT":                "3000",
			},
			wantErr: false,
		},
		{
			name: "missing OpenAI API key",
			envVars: map[string]string{
				"TWILIO_ACCOUNT_SID":  "AC1234567890abcdef",
				"TWILIO_AUTH_TOKEN":   "test_auth_token",
				"TWILIO_PHONE_NUMBER": "whatsapp:+1234567890",
			},
			wantErr: true,
			errMsg:  "OPENAI_API_KEY is required",
		},
		{
			name: "invalid OpenAI API key format",
			envVars: map[string]string{
				"OPENAI_API_KEY":      "invalid_key",
				"TWILIO_ACCOUNT_SID":  "AC1234567890abcdef",
				"TWILIO_AUTH_TOKEN":   "test_auth_token",
				"TWILIO_PHONE_NUMBER": "whatsapp:+1234567890",
			},
			wantErr: true,
			errMsg:  "OPENAI_API_KEY must start with 'sk-'",
		},
		{
			name: "missing Twilio Account SID",
			envVars: map[string]string{
				"OPENAI_API_KEY":      "sk-test123456789",
				"TWILIO_AUTH_TOKEN":   "test_auth_token",
				"TWILIO_PHONE_NUMBER": "whatsapp:+1234567890",
			},
			wantErr: true,
			errMsg:  "TWILIO_ACCOUNT_SID is required",
		},
		{
			name: "invalid Twilio Account SID format",
			envVars: map[string]string{
				"OPENAI_API_KEY":      "sk-test123456789",
				"TWILIO_ACCOUNT_SID":  "invalid_sid",
				"TWILIO_AUTH_TOKEN":   "test_auth_token",
				"TWILIO_PHONE_NUMBER": "whatsapp:+1234567890",
			},
			wantErr: true,
			errMsg:  "TWILIO_ACCOUNT_SID must start with 'AC'",
		},
		{
			name: "invalid phone number format",
			envVars: map[string]string{
				"OPENAI_API_KEY":      "sk-test123456789",
				"TWILIO_ACCOUNT_SID":  "AC1234567890abcdef",
				"TWILIO_AUTH_TOKEN":   "test_auth_token",
				"TWILIO_PHONE_NUMBER": "+1234567890",
			},
			wantErr: true,
			errMsg:  "TWILIO_PHONE_NUMBER must be in format 'whatsapp:+1234567890'",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Clear environment
			os.Clearenv()

			// Set test environment variables
			for k, v := range tt.envVars {
				os.Setenv(k, v)
			}

			// Load config
			cfg, err := Load()

			// Check error
			if tt.wantErr {
				if err == nil {
					t.Errorf("Load() error = nil, wantErr %v", tt.wantErr)
					return
				}
				if tt.errMsg != "" && err.Error() != "configuration validation failed: "+tt.errMsg {
					t.Errorf("Load() error = %v, want %v", err.Error(), tt.errMsg)
				}
				return
			}

			if err != nil {
				t.Errorf("Load() unexpected error = %v", err)
				return
			}

			// Validate config values
			if cfg.OpenAIAPIKey != tt.envVars["OPENAI_API_KEY"] {
				t.Errorf("OpenAIAPIKey = %v, want %v", cfg.OpenAIAPIKey, tt.envVars["OPENAI_API_KEY"])
			}
		})
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		config  *Config
		wantErr bool
		errMsg  string
	}{
		{
			name: "valid config",
			config: &Config{
				OpenAIAPIKey:           "sk-test123",
				TwilioAccountSID:       "AC123456",
				TwilioAuthToken:        "token",
				TwilioPhoneNumber:      "whatsapp:+1234567890",
				RateLimitPerMinute:     10,
				MaxMessagesPerUser:     20,
				MaxMessageLength:       4000,
			},
			wantErr: false,
		},
		{
			name: "negative rate limit",
			config: &Config{
				OpenAIAPIKey:           "sk-test123",
				TwilioAccountSID:       "AC123456",
				TwilioAuthToken:        "token",
				TwilioPhoneNumber:      "whatsapp:+1234567890",
				RateLimitPerMinute:     -1,
				MaxMessagesPerUser:     20,
				MaxMessageLength:       4000,
			},
			wantErr: true,
			errMsg:  "RATE_LIMIT_PER_MINUTE must be positive",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Validate()

			if tt.wantErr {
				if err == nil {
					t.Errorf("Validate() error = nil, wantErr %v", tt.wantErr)
					return
				}
				if tt.errMsg != "" && err.Error() != tt.errMsg {
					t.Errorf("Validate() error = %v, want %v", err.Error(), tt.errMsg)
				}
				return
			}

			if err != nil {
				t.Errorf("Validate() unexpected error = %v", err)
			}
		})
	}
}

func TestGetEnvAsIntOrDefault(t *testing.T) {
	tests := []struct {
		name         string
		key          string
		value        string
		defaultValue int
		want         int
	}{
		{
			name:         "valid integer",
			key:          "TEST_INT",
			value:        "42",
			defaultValue: 10,
			want:         42,
		},
		{
			name:         "empty value",
			key:          "TEST_INT",
			value:        "",
			defaultValue: 10,
			want:         10,
		},
		{
			name:         "invalid integer",
			key:          "TEST_INT",
			value:        "invalid",
			defaultValue: 10,
			want:         10,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			os.Clearenv()
			if tt.value != "" {
				os.Setenv(tt.key, tt.value)
			}

			got := getEnvAsIntOrDefault(tt.key, tt.defaultValue)
			if got != tt.want {
				t.Errorf("getEnvAsIntOrDefault() = %v, want %v", got, tt.want)
			}
		})
	}
}
