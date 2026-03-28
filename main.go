package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
)

type Message struct {
	Role    string      `json:"role"`
	Content interface{} `json:"content"`
}

type ContentBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text,omitempty"`
	ID        string          `json:"id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Input     json.RawMessage `json:"input,omitempty"`
	ToolUseID string          `json:"tool_use_id,omitempty"`
	Content   string          `json:"content,omitempty"`
}

type Tool struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	InputSchema InputSchema `json:"input_schema"`
}

type InputSchema struct {
	Type       string              `json:"type"`
	Properties map[string]Property `json:"properties"`
	Required   []string            `json:"required"`
}

type Property struct {
	Type        string   `json:"type"`
	Description string   `json:"description"`
	Enum        []string `json:"enum,omitempty"`
}

type AnthropicRequest struct {
	Model     string    `json:"model"`
	MaxTokens int       `json:"max_tokens"`
	System    string    `json:"system"`
	Tools     []Tool    `json:"tools"`
	Messages  []Message `json:"messages"`
}

type AnthropicResponse struct {
	Content    []ContentBlock `json:"content"`
	StopReason string         `json:"stop_reason"`
}

var venueSlots = map[string][]string{
	"The Rooftop Bar":    {"2024-02-15 18:00", "2024-02-15 20:00", "2024-02-16 19:00"},
	"Cafe Amsterdam":     {"2024-02-15 19:00", "2024-02-16 18:00", "2024-02-17 20:00"},
	"Harbor View Bistro": {"2024-02-16 19:00", "2024-02-17 18:00", "2024-02-17 20:00"},
}

// Tool 1: Find a mutual time slot between two users
func findMutualSlot(user1Slots, user2Slots []string) string {
	slotSet := make(map[string]bool)
	for _, s := range user1Slots {
		slotSet[s] = true
	}
	for _, s := range user2Slots {
		if slotSet[s] {
			return s // return first mutual slot found
		}
	}
	return ""
}

// Tool 2: Check if a venue has availability at a given time
func checkVenueAvailability(venueName, timeSlot string) bool {
	slots, ok := venueSlots[venueName]
	if !ok {
		return false
	}
	for _, s := range slots {
		if s == timeSlot {
			return true
		}
	}
	return false
}

// Tool 3: Make the reservation with retry logic
func makeReservation(venueName, timeSlot, user1, user2 string) (bool, string) {
	maxRetries := 3
	for attempt := 1; attempt <= maxRetries; attempt++ {
		fmt.Printf("  [Reservation attempt %d/%d] %s at %s...\n", attempt, maxRetries, venueName, timeSlot)

		// Simulate: attempt 1 fails, attempt 2 succeeds shows retry logic
		if attempt < 2 {
			fmt.Println("  [Retry] Venue API timeout, retrying...")
			continue
		}

		// Success
		confirmationCode := fmt.Sprintf("BRZ-%s-%d", venueName[:3], attempt*1234)
		msg := fmt.Sprintf(
			"Reservation confirmed! Venue: %s | Time: %s | Guests: %s & %s | Code: %s",
			venueName, timeSlot, user1, user2, confirmationCode,
		)
		return true, msg
	}
	return false, "Reservation failed after max retries"
}

func callClaude(apiKey string, messages []Message, tools []Tool, system string) (*AnthropicResponse, error) {
	reqBody := AnthropicRequest{
		Model:     "claude-sonnet-4-20250514",
		MaxTokens: 1000,
		System:    system,
		Tools:     tools,
		Messages:  messages,
	}

	body, _ := json.Marshal(reqBody)
	req, _ := http.NewRequest("POST", "https://api.anthropic.com/v1/messages", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("API error %d: %s", resp.StatusCode, string(respBody))
	}

	var result AnthropicResponse
	json.Unmarshal(respBody, &result)
	return &result, nil
}

func handleToolCall(name string, inputRaw json.RawMessage) string {
	var input map[string]interface{}
	json.Unmarshal(inputRaw, &input)

	switch name {

	case "find_mutual_slot":
		raw1, _ := json.Marshal(input["user1_slots"])
		raw2, _ := json.Marshal(input["user2_slots"])
		var slots1, slots2 []string
		json.Unmarshal(raw1, &slots1)
		json.Unmarshal(raw2, &slots2)

		slot := findMutualSlot(slots1, slots2)
		if slot == "" {
			return `{"slot": "", "found": false}`
		}
		return fmt.Sprintf(`{"slot": "%s", "found": true}`, slot)

	case "check_venue_availability":
		venue := input["venue_name"].(string)
		slot := input["time_slot"].(string)
		available := checkVenueAvailability(venue, slot)
		return fmt.Sprintf(`{"venue": "%s", "available": %v}`, venue, available)

	case "make_reservation":
		venue := input["venue_name"].(string)
		slot := input["time_slot"].(string)
		user1 := input["user1_name"].(string)
		user2 := input["user2_name"].(string)
		success, msg := makeReservation(venue, slot, user1, user2)
		return fmt.Sprintf(`{"success": %v, "message": "%s"}`, success, msg)
	}

	return `{"error": "unknown tool"}`
}

func main() {
	apiKey := os.Getenv("ANTHROPIC_API_KEY")
	if apiKey == "" {
		fmt.Println("Error: set ANTHROPIC_API_KEY environment variable")
		os.Exit(1)
	}

	// Define the tools
	tools := []Tool{
		{
			Name:        "find_mutual_slot",
			Description: "Find a mutual available time slot between two users",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]Property{
					"user1_slots": {Type: "array", Description: "List of available time slots for user 1 (e.g. ['2024-02-15 18:00'])"},
					"user2_slots": {Type: "array", Description: "List of available time slots for user 2"},
				},
				Required: []string{"user1_slots", "user2_slots"},
			},
		},
		{
			Name:        "check_venue_availability",
			Description: "Check if a specific venue has availability at a given time slot",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]Property{
					"venue_name": {Type: "string", Description: "Name of the venue", Enum: []string{"The Rooftop Bar", "Cafe Amsterdam", "Harbor View Bistro"}},
					"time_slot":  {Type: "string", Description: "Time slot to check (e.g. '2024-02-15 18:00')"},
				},
				Required: []string{"venue_name", "time_slot"},
			},
		},
		{
			Name:        "make_reservation",
			Description: "Make a table reservation at a venue for two users",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]Property{
					"venue_name": {Type: "string", Description: "Name of the venue"},
					"time_slot":  {Type: "string", Description: "Time slot for the reservation"},
					"user1_name": {Type: "string", Description: "Name of the first user"},
					"user2_name": {Type: "string", Description: "Name of the second user"},
				},
				Required: []string{"venue_name", "time_slot", "user1_name", "user2_name"},
			},
		},
	}

	system := `You are a reservation agent. Your job is to:
1. Find a mutual time slot between two matched users
2. Check venue availability at that time
3. Make the reservation at an available venue
Always complete all 3 steps in order. Be efficient and decisive.`

	userMessage := `Two users matched:
- Alice is available: 2024-02-15 18:00, 2024-02-16 19:00, 2024-02-17 20:00
- Bob is available: 2024-02-16 19:00, 2024-02-17 18:00, 2024-02-17 20:00

Please find their mutual availability, pick the best venue, and complete the reservation.`

	fmt.Println("=== Reservation Agent ===")
	fmt.Println(userMessage)
	fmt.Println()

	messages := []Message{{Role: "user", Content: userMessage}}

	for {
		fmt.Println(">> Calling Claude...")
		resp, err := callClaude(apiKey, messages, tools, system)
		if err != nil {
			fmt.Println("Error:", err)
			break
		}

		var toolResults []ContentBlock

		for _, block := range resp.Content {
			switch block.Type {
			case "text":
				if block.Text != "" {
					fmt.Println("\n[Agent]", block.Text)
				}
			case "tool_use":
				fmt.Printf("\n[Tool Call] %s\n", block.Name)
				result := handleToolCall(block.Name, block.Input)
				fmt.Printf("[Tool Result] %s\n", result)
				toolResults = append(toolResults, ContentBlock{
					Type:      "tool_result",
					ToolUseID: block.ID,
					Content:   result,
				})
			}
		}

		// If the agent used tools, feed results back and continue loop
		if len(toolResults) > 0 {
			messages = append(messages, Message{Role: "assistant", Content: resp.Content})
			messages = append(messages, Message{Role: "user", Content: toolResults})
			continue
		}

		fmt.Println("\n=== Agent completed ===")
		break
	}
}
