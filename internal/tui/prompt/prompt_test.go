package prompt

import (
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
)

var enter = tea.KeyPressMsg{Code: tea.KeyEnter}

func TestQueueDequeuesOnlyAnsweredPrompt(t *testing.T) {
	var answered []string
	mk := func(name string) *Prompt {
		return New(name, "", []Choice{{Label: "ok", OnClick: func() tea.Cmd {
			answered = append(answered, name)
			return nil
		}}})
	}
	var q Queue
	q.Enqueue(mk("first"))
	q.Enqueue(mk("second"))

	q.UpdateFront(tea.KeyPressMsg{Code: 'z', Text: "z"})
	if q.Len() != 2 {
		t.Fatalf("unhandled key changed the queue: len %d", q.Len())
	}
	q.UpdateFront(enter)
	if len(answered) != 1 || answered[0] != "first" || q.Len() != 1 {
		t.Fatalf("answered %v, len %d", answered, q.Len())
	}
	q.UpdateFront(enter)
	if len(answered) != 2 || !q.Empty() {
		t.Fatalf("answered %v, len %d", answered, q.Len())
	}
	if q.UpdateFront(enter) != nil {
		t.Fatal("expected nil cmd on an empty queue")
	}
}

func TestQueueConcurrentEnqueue(t *testing.T) {
	var q Queue
	var wg sync.WaitGroup
	for range 100 {
		wg.Add(1)
		go func() { defer wg.Done(); q.Enqueue(New("q", "", nil)) }()
	}
	for range 100 {
		_ = q.Empty()
		q.UpdateFront(tea.KeyPressMsg{Code: 'z', Text: "z"})
	}
	wg.Wait()
	if q.Len() != 100 {
		t.Fatalf("expected 100 prompts, got %d", q.Len())
	}
}
