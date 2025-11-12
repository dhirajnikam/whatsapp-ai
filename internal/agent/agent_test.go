package agent

import (
	"strings"
	"testing"
	"time"
)

func TestGetSystemPrompt(t *testing.T) {
	prompt := GetSystemPrompt()

	if prompt == "" {
		t.Error("GetSystemPrompt() returned empty string")
	}

	// Check for key components
	requiredPhrases := []string{
		"Solar & Wind Energy",
		"TODAY'S DATE:",
		"CURRENT TIME:",
		"AVAILABLE TOOLS:",
		"calculate_solar_requirements",
		"calculate_wind_requirements",
		"track_project_status",
		"schedule_appointment",
		"estimate_savings",
	}

	for _, phrase := range requiredPhrases {
		if !strings.Contains(prompt, phrase) {
			t.Errorf("System prompt missing required phrase: %s", phrase)
		}
	}
}

func TestGetSystemPromptContainsDate(t *testing.T) {
	prompt := GetSystemPrompt()

	// Should contain current year
	currentYear := time.Now().Format("2006")
	if !strings.Contains(prompt, currentYear) {
		t.Errorf("System prompt should contain current year %s", currentYear)
	}
}

func TestCalculateSolarRequirements(t *testing.T) {
	agent := &Agent{}

	tests := []struct {
		name string
		args map[string]interface{}
		want []string // Phrases that should be in the result
	}{
		{
			name: "valid input",
			args: map[string]interface{}{
				"monthly_kwh":  900.0,
				"location":     "Los Angeles, CA",
				"system_type":  "grid-tied",
			},
			want: []string{
				"status",
				"success",
				"system_size_kw",
				"number_of_panels",
				"estimated_cost",
				"Los Angeles",
			},
		},
		{
			name: "off-grid system includes battery",
			args: map[string]interface{}{
				"monthly_kwh":  600.0,
				"location":     "Austin, TX",
				"system_type":  "off-grid",
			},
			want: []string{
				"battery_storage_kwh",
				"battery_cost_estimate",
			},
		},
		{
			name: "invalid input - no monthly_kwh",
			args: map[string]interface{}{
				"location": "New York",
			},
			want: []string{
				"error",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := agent.calculateSolarRequirements(tt.args)

			for _, phrase := range tt.want {
				if !strings.Contains(result, phrase) {
					t.Errorf("calculateSolarRequirements() result missing: %s\nResult: %s", phrase, result)
				}
			}
		})
	}
}

func TestCalculateWindRequirements(t *testing.T) {
	agent := &Agent{}

	tests := []struct {
		name string
		args map[string]interface{}
		want []string
	}{
		{
			name: "valid input - moderate wind",
			args: map[string]interface{}{
				"monthly_kwh":    800.0,
				"avg_wind_speed": 6.5,
				"location":       "Kansas",
			},
			want: []string{
				"status",
				"success",
				"turbine_size_kw",
				"tower_height_meters",
				"Kansas",
			},
		},
		{
			name: "low wind speed",
			args: map[string]interface{}{
				"monthly_kwh":    500.0,
				"avg_wind_speed": 3.0,
				"location":       "Florida",
			},
			want: []string{
				"error",
				"Wind speed too low",
			},
		},
		{
			name: "high wind speed",
			args: map[string]interface{}{
				"monthly_kwh":    1000.0,
				"avg_wind_speed": 9.0,
				"location":       "Wyoming",
			},
			want: []string{
				"20kW",
				"50",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := agent.calculateWindRequirements(tt.args)

			for _, phrase := range tt.want {
				if !strings.Contains(result, phrase) {
					t.Errorf("calculateWindRequirements() result missing: %s\nResult: %s", phrase, result)
				}
			}
		})
	}
}

func TestTrackProjectStatus(t *testing.T) {
	agent := &Agent{}

	tests := []struct {
		name string
		args map[string]interface{}
		want []string
	}{
		{
			name: "consultation status",
			args: map[string]interface{}{
				"project_id": "proj_123",
				"status":     "consultation",
				"notes":      "Initial meeting completed",
			},
			want: []string{
				"success",
				"proj_123",
				"consultation",
				"site survey",
			},
		},
		{
			name: "installation status",
			args: map[string]interface{}{
				"project_id": "proj_456",
				"status":     "installation",
			},
			want: []string{
				"success",
				"installation",
				"in progress",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := agent.trackProjectStatus(tt.args)

			for _, phrase := range tt.want {
				if !strings.Contains(result, phrase) {
					t.Errorf("trackProjectStatus() result missing: %s\nResult: %s", phrase, result)
				}
			}
		})
	}
}

func TestScheduleAppointment(t *testing.T) {
	agent := &Agent{}

	args := map[string]interface{}{
		"appointment_type": "consultation",
		"preferred_date":   "2024-06-15",
		"preferred_time":   "morning",
		"customer_name":    "John Doe",
		"location":         "123 Main St, City",
	}

	result := agent.scheduleAppointment(args)

	requiredFields := []string{
		"success",
		"appointment_id",
		"consultation",
		"2024-06-15",
		"John Doe",
		"123 Main St",
	}

	for _, field := range requiredFields {
		if !strings.Contains(result, field) {
			t.Errorf("scheduleAppointment() result missing: %s", field)
		}
	}
}

func TestEstimateSavings(t *testing.T) {
	agent := &Agent{}

	tests := []struct {
		name string
		args map[string]interface{}
		want []string
	}{
		{
			name: "solar system",
			args: map[string]interface{}{
				"system_size_kw":    10.0,
				"installation_cost": 30000.0,
				"electricity_rate":  0.15,
				"system_type":       "solar",
			},
			want: []string{
				"success",
				"annual_production_kwh",
				"annual_savings",
				"payback_period_years",
				"roi_percent",
				"solar",
			},
		},
		{
			name: "wind system",
			args: map[string]interface{}{
				"system_size_kw":    15.0,
				"installation_cost": 50000.0,
				"electricity_rate":  0.12,
				"system_type":       "wind",
			},
			want: []string{
				"success",
				"wind",
				"annual_savings",
			},
		},
		{
			name: "missing required field",
			args: map[string]interface{}{
				"system_size_kw": 10.0,
				"system_type":    "solar",
			},
			want: []string{
				"error",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := agent.estimateSavings(tt.args)

			for _, phrase := range tt.want {
				if !strings.Contains(result, phrase) {
					t.Errorf("estimateSavings() result missing: %s\nResult: %s", phrase, result)
				}
			}
		})
	}
}

func TestExecuteFunctionUnknown(t *testing.T) {
	agent := &Agent{}

	result := agent.executeFunction("unknown_function", "{}")

	if !strings.Contains(result, "error") || !strings.Contains(result, "Unknown function") {
		t.Errorf("executeFunction() should return error for unknown function, got: %s", result)
	}
}

func TestExecuteFunctionInvalidJSON(t *testing.T) {
	agent := &Agent{}

	result := agent.executeFunction("calculate_solar_requirements", "invalid json")

	if !strings.Contains(result, "error") {
		t.Errorf("executeFunction() should return error for invalid JSON, got: %s", result)
	}
}

func TestCalculateSolarRequirementsRealistic(t *testing.T) {
	agent := &Agent{}

	// Test with realistic values
	args := map[string]interface{}{
		"monthly_kwh":  1000.0, // 1000 kWh/month average household
		"location":     "Phoenix, AZ",
		"system_type":  "grid-tied",
	}

	result := agent.calculateSolarRequirements(args)

	// Should calculate reasonable system size (8-10 kW for 1000 kWh/month)
	if !strings.Contains(result, "system_size_kw") {
		t.Error("Should include system_size_kw")
	}

	// Should include cost estimate
	if !strings.Contains(result, "estimated_cost") {
		t.Error("Should include estimated_cost")
	}

	// Should mention daily production
	if !strings.Contains(result, "daily_production_kwh") {
		t.Error("Should include daily_production_kwh")
	}
}

func TestCalculateWindRequirementsEdgeCases(t *testing.T) {
	agent := &Agent{}

	// Test boundary conditions
	tests := []struct {
		name      string
		windSpeed float64
		wantError bool
	}{
		{"very low wind", 2.0, true},
		{"minimum viable", 4.0, false},
		{"good wind", 7.0, false},
		{"excellent wind", 10.0, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := map[string]interface{}{
				"monthly_kwh":    800.0,
				"avg_wind_speed": tt.windSpeed,
				"location":       "Test Location",
			}

			result := agent.calculateWindRequirements(args)

			hasError := strings.Contains(result, "error")
			if hasError != tt.wantError {
				t.Errorf("Wind speed %.1f: hasError=%v, wantError=%v", tt.windSpeed, hasError, tt.wantError)
			}
		})
	}
}
