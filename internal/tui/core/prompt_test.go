package tui

import (
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestPromptQueueDequeuesOnlyHandledKey(t *testing.T) {
	var answered []string
	newTestPrompt := func(name, key string) *Prompt {
		return &Prompt{Options: []PromptOption{{
			Text: name, KeyBind: key,
			handler: func() tea.Cmd {
				answered = append(answered, name)
				return nil
			},
		}}}
	}

	var q promptQueue
	q.Enqueue(newTestPrompt("first", "y"))
	q.Enqueue(newTestPrompt("second", "n"))

	// A key nobody claims must leave the queue alone.
	if cmd := q.UpdateFront(keyPress('z')); cmd != nil {
		t.Fatal("expected nil cmd for an unhandled key")
	}
	if q.Len() != 2 {
		t.Fatalf("unhandled key changed the queue: len %d", q.Len())
	}

	q.UpdateFront(keyPress('y'))
	if len(answered) != 1 || answered[0] != "first" {
		t.Fatalf("expected only the front prompt to answer, got %v", answered)
	}
	if q.Len() != 1 {
		t.Fatalf("expected one prompt left, got %d", q.Len())
	}

	// A repeat of the answered key must not eat the next prompt.
	q.UpdateFront(keyPress('y'))
	if len(answered) != 1 {
		t.Fatalf("repeat key answered %v", answered)
	}
	if q.Len() != 1 {
		t.Fatalf("repeat key dequeued an extra prompt, len %d", q.Len())
	}

	q.UpdateFront(keyPress('n'))
	if len(answered) != 2 || answered[1] != "second" {
		t.Fatalf("expected the second prompt to answer, got %v", answered)
	}
	if !q.Empty() {
		t.Fatalf("expected empty queue, got %d", q.Len())
	}
	if q.UpdateFront(keyPress('y')) != nil {
		t.Fatal("expected nil cmd on an empty queue")
	}
}

func keyPress(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Text: string(r)}
}

// gitInit enqueues from a background command while the view reads the queue.
func TestPromptQueueConcurrentEnqueue(t *testing.T) {
	var q promptQueue
	var wg sync.WaitGroup

	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			q.Enqueue(&Prompt{})
		}()
	}
	for i := 0; i < 100; i++ {
		_ = q.Empty()
		_ = q.Len()
		q.UpdateFront(keyPress('z'))
	}
	wg.Wait()

	if got := q.Len(); got != 100 {
		t.Fatalf("expected 100 prompts, got %d", got)
	}
}
