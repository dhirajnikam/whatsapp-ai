package store

import (
	"sync"
	"testing"
	"time"

	openai "github.com/sashabaranov/go-openai"
)

func TestNew(t *testing.T) {
	store := New(20, 1)

	if store == nil {
		t.Fatal("New() returned nil")
	}

	if store.maxMessages != 20 {
		t.Errorf("maxMessages = %v, want 20", store.maxMessages)
	}

	if store.maxAge != 24*time.Hour {
		t.Errorf("maxAge = %v, want 24h", store.maxAge)
	}

	if store.conversations == nil {
		t.Error("conversations map not initialized")
	}
}

func TestAddMessage(t *testing.T) {
	store := New(5, 1)
	userPhone := "whatsapp:+1234567890"

	msg1 := openai.ChatCompletionMessage{
		Role:    openai.ChatMessageRoleUser,
		Content: "Hello",
	}

	store.AddMessage(userPhone, msg1)

	messages := store.GetMessages(userPhone)
	if len(messages) != 1 {
		t.Errorf("message count = %v, want 1", len(messages))
	}

	if messages[0].Content != "Hello" {
		t.Errorf("message content = %v, want 'Hello'", messages[0].Content)
	}
}

func TestAddMessageMaxLimit(t *testing.T) {
	store := New(3, 1) // Max 3 messages
	userPhone := "whatsapp:+1234567890"

	// Add 5 messages
	for i := 1; i <= 5; i++ {
		msg := openai.ChatCompletionMessage{
			Role:    openai.ChatMessageRoleUser,
			Content: string(rune('A' + i - 1)),
		}
		store.AddMessage(userPhone, msg)
	}

	messages := store.GetMessages(userPhone)

	// Should only keep last 3 messages
	if len(messages) != 3 {
		t.Errorf("message count = %v, want 3", len(messages))
	}

	// Should have messages C, D, E (last 3)
	expected := []string{"C", "D", "E"}
	for i, msg := range messages {
		if msg.Content != expected[i] {
			t.Errorf("message[%d] = %v, want %v", i, msg.Content, expected[i])
		}
	}
}

func TestGetMessages(t *testing.T) {
	store := New(10, 1)

	// Non-existent user should return empty slice
	messages := store.GetMessages("whatsapp:+9999999999")
	if messages == nil {
		t.Error("GetMessages() returned nil, want empty slice")
	}
	if len(messages) != 0 {
		t.Errorf("GetMessages() length = %v, want 0", len(messages))
	}

	// Add message for user
	userPhone := "whatsapp:+1234567890"
	msg := openai.ChatCompletionMessage{
		Role:    openai.ChatMessageRoleUser,
		Content: "Test",
	}
	store.AddMessage(userPhone, msg)

	messages = store.GetMessages(userPhone)
	if len(messages) != 1 {
		t.Errorf("GetMessages() length = %v, want 1", len(messages))
	}
}

func TestGetMessagesIsolation(t *testing.T) {
	store := New(10, 1)
	userPhone := "whatsapp:+1234567890"

	msg := openai.ChatCompletionMessage{
		Role:    openai.ChatMessageRoleUser,
		Content: "Original",
	}
	store.AddMessage(userPhone, msg)

	// Get messages and modify
	messages := store.GetMessages(userPhone)
	messages[0].Content = "Modified"

	// Original should be unchanged (copy isolation)
	messages2 := store.GetMessages(userPhone)
	if messages2[0].Content != "Original" {
		t.Errorf("message was modified, want isolation")
	}
}

func TestMetadata(t *testing.T) {
	store := New(10, 1)
	userPhone := "whatsapp:+1234567890"

	// Add a message to create the conversation
	msg := openai.ChatCompletionMessage{
		Role:    openai.ChatMessageRoleUser,
		Content: "Hello",
	}
	store.AddMessage(userPhone, msg)

	// Set metadata
	store.SetMetadata(userPhone, "location", "New York")
	store.SetMetadata(userPhone, "project_status", "consultation")

	// Get metadata
	metadata := store.GetMetadata(userPhone)

	if metadata["location"] != "New York" {
		t.Errorf("location = %v, want 'New York'", metadata["location"])
	}

	if metadata["project_status"] != "consultation" {
		t.Errorf("project_status = %v, want 'consultation'", metadata["project_status"])
	}
}

func TestMetadataNonExistentUser(t *testing.T) {
	store := New(10, 1)

	metadata := store.GetMetadata("whatsapp:+9999999999")

	if metadata == nil {
		t.Error("GetMetadata() returned nil, want empty map")
	}

	if len(metadata) != 0 {
		t.Errorf("GetMetadata() length = %v, want 0", len(metadata))
	}
}

func TestClearConversation(t *testing.T) {
	store := New(10, 1)
	userPhone := "whatsapp:+1234567890"

	msg := openai.ChatCompletionMessage{
		Role:    openai.ChatMessageRoleUser,
		Content: "Hello",
	}
	store.AddMessage(userPhone, msg)

	// Verify message exists
	messages := store.GetMessages(userPhone)
	if len(messages) != 1 {
		t.Errorf("Before clear: message count = %v, want 1", len(messages))
	}

	// Clear conversation
	store.ClearConversation(userPhone)

	// Verify conversation is cleared
	messages = store.GetMessages(userPhone)
	if len(messages) != 0 {
		t.Errorf("After clear: message count = %v, want 0", len(messages))
	}
}

func TestGetConversationCount(t *testing.T) {
	store := New(10, 1)

	// Initial count should be 0
	count := store.GetConversationCount()
	if count != 0 {
		t.Errorf("Initial count = %v, want 0", count)
	}

	// Add conversations for 3 users
	users := []string{
		"whatsapp:+1234567890",
		"whatsapp:+1234567891",
		"whatsapp:+1234567892",
	}

	for _, user := range users {
		msg := openai.ChatCompletionMessage{
			Role:    openai.ChatMessageRoleUser,
			Content: "Hello",
		}
		store.AddMessage(user, msg)
	}

	count = store.GetConversationCount()
	if count != 3 {
		t.Errorf("count = %v, want 3", count)
	}

	// Clear one conversation
	store.ClearConversation(users[0])

	count = store.GetConversationCount()
	if count != 2 {
		t.Errorf("After clear count = %v, want 2", count)
	}
}

func TestConcurrentAccess(t *testing.T) {
	store := New(10, 1)
	userPhone := "whatsapp:+1234567890"

	var wg sync.WaitGroup

	// Concurrent writes
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			msg := openai.ChatCompletionMessage{
				Role:    openai.ChatMessageRoleUser,
				Content: string(rune('A' + n%26)),
			}
			store.AddMessage(userPhone, msg)
		}(i)
	}

	// Concurrent reads
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = store.GetMessages(userPhone)
		}()
	}

	wg.Wait()

	// Should have max 10 messages (due to limit)
	messages := store.GetMessages(userPhone)
	if len(messages) > 10 {
		t.Errorf("message count = %v, want <= 10", len(messages))
	}
}

func TestCleanupOldConversations(t *testing.T) {
	store := New(10, 1) // 1 day max age

	userPhone := "whatsapp:+1234567890"

	// Add message
	msg := openai.ChatCompletionMessage{
		Role:    openai.ChatMessageRoleUser,
		Content: "Hello",
	}
	store.AddMessage(userPhone, msg)

	// Manually set UpdatedAt to old time
	store.mu.Lock()
	store.conversations[userPhone].UpdatedAt = time.Now().Add(-25 * time.Hour)
	store.mu.Unlock()

	// Run cleanup
	store.cleanup()

	// Conversation should be removed
	count := store.GetConversationCount()
	if count != 0 {
		t.Errorf("After cleanup count = %v, want 0", count)
	}
}

func TestCleanupDoesNotRemoveRecentConversations(t *testing.T) {
	store := New(10, 1) // 1 day max age

	userPhone := "whatsapp:+1234567890"

	// Add message
	msg := openai.ChatCompletionMessage{
		Role:    openai.ChatMessageRoleUser,
		Content: "Hello",
	}
	store.AddMessage(userPhone, msg)

	// Run cleanup immediately
	store.cleanup()

	// Conversation should still exist
	count := store.GetConversationCount()
	if count != 1 {
		t.Errorf("After cleanup count = %v, want 1", count)
	}
}

func TestMultipleUsersIndependence(t *testing.T) {
	store := New(10, 1)

	user1 := "whatsapp:+1234567890"
	user2 := "whatsapp:+1234567891"

	// Add different messages for different users
	msg1 := openai.ChatCompletionMessage{
		Role:    openai.ChatMessageRoleUser,
		Content: "User 1 message",
	}
	msg2 := openai.ChatCompletionMessage{
		Role:    openai.ChatMessageRoleUser,
		Content: "User 2 message",
	}

	store.AddMessage(user1, msg1)
	store.AddMessage(user2, msg2)

	// Verify independence
	messages1 := store.GetMessages(user1)
	messages2 := store.GetMessages(user2)

	if len(messages1) != 1 || messages1[0].Content != "User 1 message" {
		t.Error("User 1 messages incorrect")
	}

	if len(messages2) != 1 || messages2[0].Content != "User 2 message" {
		t.Error("User 2 messages incorrect")
	}

	// Clear user 1
	store.ClearConversation(user1)

	// User 2 should be unaffected
	messages2 = store.GetMessages(user2)
	if len(messages2) != 1 {
		t.Error("User 2 should still have messages")
	}
}
