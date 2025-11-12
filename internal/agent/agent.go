package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"time"

	openai "github.com/sashabaranov/go-openai"
)

// Agent handles AI interactions with function calling capabilities
type Agent struct {
	client *openai.Client
}

// New creates a new agent
func New(client *openai.Client) *Agent {
	return &Agent{
		client: client,
	}
}

// GetSystemPrompt returns the system prompt with current date/time
func GetSystemPrompt() string {
	currentDate := time.Now().Format("Monday, January 2, 2006")
	currentTime := time.Now().Format("3:04 PM MST")

	return fmt.Sprintf(`You are a Professional Solar & Wind Energy Installation and Maintenance Specialist Assistant.

TODAY'S DATE: %s
CURRENT TIME: %s

COMPANY FOCUS: We ONLY provide Solar Panel and Wind Turbine solutions. No other renewable energy types.

AVAILABLE TOOLS:
You have access to specialized tools to help customers:
1. calculate_solar_requirements - Calculate solar panel system requirements based on energy needs
2. calculate_wind_requirements - Calculate wind turbine requirements based on location and needs
3. track_project_status - Track and update project installation status
4. schedule_appointment - Schedule appointments for consultations, installations, or maintenance
5. estimate_savings - Estimate energy cost savings over time

YOUR EXPERTISE:

SOLAR SYSTEMS:
- Residential & Commercial solar panel installations (rooftop and ground-mounted)
- System sizing: Calculate kW needed based on energy consumption
- Equipment: Monocrystalline/Polycrystalline panels, String/Micro inverters, Battery storage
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

COMMUNICATION STYLE:
- Professional and clear
- Use technical terms but explain them simply
- Provide specific numbers and calculations when needed
- Safety first - always mention safety precautions
- Give step-by-step guidance for complex tasks
- Ask clarifying questions when details are missing
- Keep WhatsApp messages concise but informative

RESPONSE FORMAT:
- Start with direct answer
- Use tools when calculations or tracking are needed
- Provide relevant technical details
- Include any calculations if needed
- Mention next steps or recommendations

When users need calculations, project tracking, or appointments, USE THE AVAILABLE TOOLS rather than estimating.`, currentDate, currentTime)
}

// GetResponse gets a response from OpenAI with function calling support
func (a *Agent) GetResponse(ctx context.Context, messages []openai.ChatCompletionMessage) (string, error) {
	// Define available tools/functions
	tools := []openai.Tool{
		{
			Type: openai.ToolTypeFunction,
			Function: &openai.FunctionDefinition{
				Name:        "calculate_solar_requirements",
				Description: "Calculate solar panel system requirements based on monthly energy usage in kWh. Returns recommended system size, number of panels, estimated cost, and installation area needed.",
				Parameters: json.RawMessage(`{
					"type": "object",
					"properties": {
						"monthly_kwh": {
							"type": "number",
							"description": "Average monthly energy consumption in kilowatt-hours (kWh)"
						},
						"location": {
							"type": "string",
							"description": "City and state/country for sunlight calculations"
						},
						"system_type": {
							"type": "string",
							"enum": ["grid-tied", "off-grid", "hybrid"],
							"description": "Type of solar system"
						}
					},
					"required": ["monthly_kwh", "location"]
				}`),
			},
		},
		{
			Type: openai.ToolTypeFunction,
			Function: &openai.FunctionDefinition{
				Name:        "calculate_wind_requirements",
				Description: "Calculate wind turbine requirements based on energy needs and location. Returns recommended turbine size, expected power output, tower height, and estimated costs.",
				Parameters: json.RawMessage(`{
					"type": "object",
					"properties": {
						"monthly_kwh": {
							"type": "number",
							"description": "Average monthly energy consumption in kilowatt-hours (kWh)"
						},
						"avg_wind_speed": {
							"type": "number",
							"description": "Average wind speed in meters per second (m/s) at the location"
						},
						"location": {
							"type": "string",
							"description": "City and state/country"
						}
					},
					"required": ["monthly_kwh", "avg_wind_speed", "location"]
				}`),
			},
		},
		{
			Type: openai.ToolTypeFunction,
			Function: &openai.FunctionDefinition{
				Name:        "track_project_status",
				Description: "Track or update the status of a customer's installation project. Returns current project status and next steps.",
				Parameters: json.RawMessage(`{
					"type": "object",
					"properties": {
						"project_id": {
							"type": "string",
							"description": "Project identifier (customer phone or project number)"
						},
						"status": {
							"type": "string",
							"enum": ["consultation", "site_survey", "permitting", "installation", "commissioning", "complete"],
							"description": "Current project status"
						},
						"notes": {
							"type": "string",
							"description": "Additional notes about the project"
						}
					},
					"required": ["project_id"]
				}`),
			},
		},
		{
			Type: openai.ToolTypeFunction,
			Function: &openai.FunctionDefinition{
				Name:        "schedule_appointment",
				Description: "Schedule an appointment for consultation, installation, or maintenance. Returns confirmation with appointment details.",
				Parameters: json.RawMessage(`{
					"type": "object",
					"properties": {
						"appointment_type": {
							"type": "string",
							"enum": ["consultation", "site_survey", "installation", "maintenance", "inspection"],
							"description": "Type of appointment"
						},
						"preferred_date": {
							"type": "string",
							"description": "Preferred date in YYYY-MM-DD format"
						},
						"preferred_time": {
							"type": "string",
							"description": "Preferred time (e.g., 'morning', 'afternoon', or specific time)"
						},
						"customer_name": {
							"type": "string",
							"description": "Customer's name"
						},
						"location": {
							"type": "string",
							"description": "Installation/service location address"
						}
					},
					"required": ["appointment_type", "preferred_date", "customer_name", "location"]
				}`),
			},
		},
		{
			Type: openai.ToolTypeFunction,
			Function: &openai.FunctionDefinition{
				Name:        "estimate_savings",
				Description: "Estimate energy cost savings over time with solar or wind installation. Returns yearly savings, payback period, and ROI.",
				Parameters: json.RawMessage(`{
					"type": "object",
					"properties": {
						"system_size_kw": {
							"type": "number",
							"description": "Size of the system in kilowatts (kW)"
						},
						"installation_cost": {
							"type": "number",
							"description": "Total installation cost in dollars"
						},
						"electricity_rate": {
							"type": "number",
							"description": "Current electricity rate per kWh in dollars"
						},
						"system_type": {
							"type": "string",
							"enum": ["solar", "wind"],
							"description": "Type of renewable energy system"
						}
					},
					"required": ["system_size_kw", "installation_cost", "electricity_rate", "system_type"]
				}`),
			},
		},
	}

	// Make initial request with tools
	resp, err := a.client.CreateChatCompletion(
		ctx,
		openai.ChatCompletionRequest{
			Model:       openai.GPT4oMini,
			Messages:    messages,
			Tools:       tools,
			Temperature: 0.3,
			MaxTokens:   1500,
		},
	)

	if err != nil {
		return "", fmt.Errorf("chat completion error: %w", err)
	}

	if len(resp.Choices) == 0 {
		return "", fmt.Errorf("no response from OpenAI")
	}

	choice := resp.Choices[0]

	// Check if the model wants to call functions
	if len(choice.Message.ToolCalls) > 0 {
		// Add assistant's message with tool calls to history
		messages = append(messages, choice.Message)

		// Process each tool call
		for _, toolCall := range choice.Message.ToolCalls {
			log.Printf("[AGENT] Function call: %s with args: %s", toolCall.Function.Name, toolCall.Function.Arguments)

			// Execute the function
			functionResult := a.executeFunction(toolCall.Function.Name, toolCall.Function.Arguments)

			// Add function result to messages
			messages = append(messages, openai.ChatCompletionMessage{
				Role:       openai.ChatMessageRoleTool,
				Content:    functionResult,
				ToolCallID: toolCall.ID,
			})
		}

		// Make another request with function results
		resp, err = a.client.CreateChatCompletion(
			ctx,
			openai.ChatCompletionRequest{
				Model:       openai.GPT4oMini,
				Messages:    messages,
				Temperature: 0.3,
				MaxTokens:   1500,
			},
		)

		if err != nil {
			return "", fmt.Errorf("chat completion error after function call: %w", err)
		}

		if len(resp.Choices) == 0 {
			return "", fmt.Errorf("no response from OpenAI after function call")
		}

		return resp.Choices[0].Message.Content, nil
	}

	return choice.Message.Content, nil
}

// executeFunction executes a tool function and returns the result as JSON
func (a *Agent) executeFunction(name, argumentsJSON string) string {
	var args map[string]interface{}
	if err := json.Unmarshal([]byte(argumentsJSON), &args); err != nil {
		return fmt.Sprintf(`{"error": "Invalid arguments: %s"}`, err.Error())
	}

	switch name {
	case "calculate_solar_requirements":
		return a.calculateSolarRequirements(args)
	case "calculate_wind_requirements":
		return a.calculateWindRequirements(args)
	case "track_project_status":
		return a.trackProjectStatus(args)
	case "schedule_appointment":
		return a.scheduleAppointment(args)
	case "estimate_savings":
		return a.estimateSavings(args)
	default:
		return fmt.Sprintf(`{"error": "Unknown function: %s"}`, name)
	}
}

// calculateSolarRequirements calculates solar system requirements
func (a *Agent) calculateSolarRequirements(args map[string]interface{}) string {
	monthlyKWh, ok := args["monthly_kwh"].(float64)
	if !ok {
		return `{"error": "monthly_kwh must be a number"}`
	}

	location, _ := args["location"].(string)
	systemType, _ := args["system_type"].(string)
	if systemType == "" {
		systemType = "grid-tied"
	}

	// Calculate daily usage
	dailyKWh := monthlyKWh / 30.0

	// Average sun hours (varies by location, using average 5 hours)
	sunHours := 5.0

	// System size in kW (accounting for 80% efficiency)
	systemSizeKW := dailyKWh / (sunHours * 0.8)

	// Number of panels (assuming 400W panels)
	panelWattage := 0.4 // 400W = 0.4kW
	numPanels := int(math.Ceil(systemSizeKW / panelWattage))

	// Estimated cost ($2.50-3.50 per watt, using $3/watt)
	costPerWatt := 3.0
	estimatedCost := systemSizeKW * 1000 * costPerWatt

	// Installation area (assuming 17.5 sq ft per panel)
	areaNeeded := float64(numPanels) * 17.5

	// Battery storage for off-grid/hybrid
	batteryInfo := ""
	if systemType != "grid-tied" {
		batteryKWh := dailyKWh * 2 // 2 days backup
		batteryInfo = fmt.Sprintf(", \"battery_storage_kwh\": %.1f, \"battery_cost_estimate\": %.0f", batteryKWh, batteryKWh*500)
	}

	result := fmt.Sprintf(`{
		"status": "success",
		"system_size_kw": %.2f,
		"number_of_panels": %d,
		"panel_wattage": 400,
		"estimated_cost": %.0f,
		"installation_area_sqft": %.0f,
		"system_type": "%s",
		"location": "%s",
		"daily_production_kwh": %.1f,
		"notes": "Based on average 5 sun hours. Actual production varies by season and location."
		%s
	}`, systemSizeKW, numPanels, estimatedCost, areaNeeded, systemType, location, dailyKWh, batteryInfo)

	return result
}

// calculateWindRequirements calculates wind turbine requirements
func (a *Agent) calculateWindRequirements(args map[string]interface{}) string {
	monthlyKWh, ok := args["monthly_kwh"].(float64)
	if !ok {
		return `{"error": "monthly_kwh must be a number"}`
	}

	windSpeed, ok := args["avg_wind_speed"].(float64)
	if !ok {
		return `{"error": "avg_wind_speed must be a number"}`
	}

	location, _ := args["location"].(string)

	// Calculate daily usage
	dailyKWh := monthlyKWh / 30.0

	// Wind turbine power output formula: P = 0.5 * ρ * A * V³ * Cp
	// For residential turbines, typical efficiency (Cp) is 0.35-0.45
	// We'll recommend based on wind speed

	var turbineSize, expectedOutput, towerHeight float64
	var turbineModel string

	if windSpeed < 4.0 {
		return `{"error": "Wind speed too low. Minimum 4 m/s required for viable wind energy production.", "recommendation": "Consider solar energy instead"}`
	} else if windSpeed < 6.0 {
		turbineSize = 5.0 // 5kW turbine
		turbineModel = "5kW Residential Wind Turbine"
		expectedOutput = dailyKWh * 0.6 // Wind produces 60% of needs at this speed
		towerHeight = 30.0               // 30m tower
	} else if windSpeed < 8.0 {
		turbineSize = 10.0 // 10kW turbine
		turbineModel = "10kW Small Commercial Wind Turbine"
		expectedOutput = dailyKWh * 0.9 // Wind produces 90% of needs
		towerHeight = 40.0               // 40m tower
	} else {
		turbineSize = 20.0 // 20kW turbine
		turbineModel = "20kW Commercial Wind Turbine"
		expectedOutput = dailyKWh * 1.2 // Wind produces 120% of needs
		towerHeight = 50.0               // 50m tower
	}

	// Cost estimation ($3000-4000 per kW installed)
	estimatedCost := turbineSize * 3500

	result := fmt.Sprintf(`{
		"status": "success",
		"turbine_size_kw": %.1f,
		"turbine_model": "%s",
		"tower_height_meters": %.0f,
		"avg_wind_speed_ms": %.1f,
		"expected_daily_output_kwh": %.1f,
		"capacity_factor": "%.0f%%",
		"estimated_cost": %.0f,
		"location": "%s",
		"notes": "Requires site assessment and zoning approval. Wind speed should be measured at hub height for accurate estimates."
	}`, turbineSize, turbineModel, towerHeight, windSpeed, expectedOutput, (expectedOutput/dailyKWh)*100, estimatedCost, location)

	return result
}

// trackProjectStatus tracks project status
func (a *Agent) trackProjectStatus(args map[string]interface{}) string {
	projectID, _ := args["project_id"].(string)
	status, _ := args["status"].(string)
	notes, _ := args["notes"].(string)

	// In a real system, this would update a database
	// For now, we'll return a mock response

	nextSteps := map[string]string{
		"consultation":  "Schedule site survey and energy assessment",
		"site_survey":   "Submit permit applications and finalize design",
		"permitting":    "Await permit approval (typically 2-4 weeks)",
		"installation":  "Installation in progress - expected completion in 1-3 days",
		"commissioning": "System testing and final inspection",
		"complete":      "System operational - monitor performance and schedule maintenance",
	}

	nextStep := nextSteps[status]
	if nextStep == "" {
		nextStep = "Contact customer service for project update"
	}

	result := fmt.Sprintf(`{
		"status": "success",
		"project_id": "%s",
		"current_status": "%s",
		"next_steps": "%s",
		"notes": "%s",
		"updated_at": "%s"
	}`, projectID, status, nextStep, notes, time.Now().Format("2006-01-02 15:04:05"))

	return result
}

// scheduleAppointment schedules an appointment
func (a *Agent) scheduleAppointment(args map[string]interface{}) string {
	appointmentType, _ := args["appointment_type"].(string)
	preferredDate, _ := args["preferred_date"].(string)
	preferredTime, _ := args["preferred_time"].(string)
	customerName, _ := args["customer_name"].(string)
	location, _ := args["location"].(string)

	// In a real system, this would integrate with a calendar/scheduling system
	// Generate a mock appointment ID
	appointmentID := fmt.Sprintf("APT-%d", time.Now().Unix())

	duration := map[string]string{
		"consultation": "1-2 hours",
		"site_survey":  "2-3 hours",
		"installation": "1-3 days",
		"maintenance":  "2-4 hours",
		"inspection":   "1-2 hours",
	}

	result := fmt.Sprintf(`{
		"status": "success",
		"appointment_id": "%s",
		"appointment_type": "%s",
		"scheduled_date": "%s",
		"scheduled_time": "%s",
		"customer_name": "%s",
		"location": "%s",
		"estimated_duration": "%s",
		"confirmation": "Appointment scheduled successfully. You will receive a confirmation call 24 hours before the appointment.",
		"notes": "Please ensure the site is accessible and pets are secured."
	}`, appointmentID, appointmentType, preferredDate, preferredTime, customerName, location, duration[appointmentType])

	return result
}

// estimateSavings estimates energy cost savings
func (a *Agent) estimateSavings(args map[string]interface{}) string {
	systemSizeKW, ok := args["system_size_kw"].(float64)
	if !ok {
		return `{"error": "system_size_kw must be a number"}`
	}

	installationCost, ok := args["installation_cost"].(float64)
	if !ok {
		return `{"error": "installation_cost must be a number"}`
	}

	electricityRate, ok := args["electricity_rate"].(float64)
	if !ok {
		return `{"error": "electricity_rate must be a number"}`
	}

	systemType, _ := args["system_type"].(string)

	// Calculate annual production
	var annualProductionKWh float64
	if systemType == "solar" {
		annualProductionKWh = systemSizeKW * 1460 // ~4 hours/day * 365 days
	} else { // wind
		annualProductionKWh = systemSizeKW * 2920 // ~8 hours/day * 365 days (wind is more consistent)
	}

	// Calculate savings
	annualSavings := annualProductionKWh * electricityRate
	paybackYears := installationCost / annualSavings
	twentyYearSavings := (annualSavings * 20) - installationCost
	roi := (twentyYearSavings / installationCost) * 100

	result := fmt.Sprintf(`{
		"status": "success",
		"system_size_kw": %.2f,
		"system_type": "%s",
		"annual_production_kwh": %.0f,
		"annual_savings": %.0f,
		"payback_period_years": %.1f,
		"twenty_year_savings": %.0f,
		"roi_percent": %.1f,
		"notes": "Estimates based on average conditions. Actual savings vary based on weather, energy rates, and system maintenance."
	}`, systemSizeKW, systemType, annualProductionKWh, annualSavings, paybackYears, twentyYearSavings, roi)

	return result
}
