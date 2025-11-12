package store

import (
	"sync"
	"time"

	openai "github.com/sashabaranov/go-openai"
)

// ConversationHistory stores the message history for each user
type ConversationHistory struct {
	Messages  []openai.ChatCompletionMessage
	UpdatedAt time.Time
	Metadata  map[string]interface{} // For storing user preferences, project info, etc.
}

// ConversationStore manages all user conversations
type ConversationStore struct {
	mu            sync.RWMutex
	conversations map[string]*ConversationHistory
	maxMessages   int
	maxAge        time.Duration
}

// New creates a new conversation store
func New(maxMessages int, maxAgeDays int) *ConversationStore {
	cs := &ConversationStore{
		conversations: make(map[string]*ConversationHistory),
		maxMessages:   maxMessages,
		maxAge:        time.Duration(maxAgeDays) * 24 * time.Hour,
	}

	// Start cleanup goroutine
	go cs.startCleanup()

	return cs
}

// AddMessage adds a message to a user's conversation history
func (cs *ConversationStore) AddMessage(userPhone string, message openai.ChatCompletionMessage) {
	cs.mu.Lock()
	defer cs.mu.Unlock()

	if _, exists := cs.conversations[userPhone]; !exists {
		cs.conversations[userPhone] = &ConversationHistory{
			Messages:  []openai.ChatCompletionMessage{},
			UpdatedAt: time.Now(),
			Metadata:  make(map[string]interface{}),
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
	cs.mu.RLock()
	defer cs.mu.RUnlock()

	if history, exists := cs.conversations[userPhone]; exists {
		// Return a copy to avoid race conditions
		messages := make([]openai.ChatCompletionMessage, len(history.Messages))
		copy(messages, history.Messages)
		return messages
	}
	return []openai.ChatCompletionMessage{}
}

// GetMetadata retrieves metadata for a user
func (cs *ConversationStore) GetMetadata(userPhone string) map[string]interface{} {
	cs.mu.RLock()
	defer cs.mu.RUnlock()

	if history, exists := cs.conversations[userPhone]; exists {
		// Return a copy
		metadata := make(map[string]interface{})
		for k, v := range history.Metadata {
			metadata[k] = v
		}
		return metadata
	}
	return make(map[string]interface{})
}

// SetMetadata sets metadata for a user
func (cs *ConversationStore) SetMetadata(userPhone string, key string, value interface{}) {
	cs.mu.Lock()
	defer cs.mu.Unlock()

	if history, exists := cs.conversations[userPhone]; exists {
		history.Metadata[key] = value
	}
}

// ClearConversation clears a user's conversation history
func (cs *ConversationStore) ClearConversation(userPhone string) {
	cs.mu.Lock()
	defer cs.mu.Unlock()

	delete(cs.conversations, userPhone)
}

// GetConversationCount returns the number of active conversations
func (cs *ConversationStore) GetConversationCount() int {
	cs.mu.RLock()
	defer cs.mu.RUnlock()

	return len(cs.conversations)
}

// startCleanup periodically removes old conversations
func (cs *ConversationStore) startCleanup() {
	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()

	for range ticker.C {
		cs.cleanup()
	}
}

// cleanup removes conversations older than maxAge
func (cs *ConversationStore) cleanup() {
	cs.mu.Lock()
	defer cs.mu.Unlock()

	now := time.Now()
	for phone, history := range cs.conversations {
		if now.Sub(history.UpdatedAt) > cs.maxAge {
			delete(cs.conversations, phone)
		}
	}
}
