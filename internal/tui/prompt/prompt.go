// Package prompt renders list-based modal questions and queues them.
package prompt

import (
	"sync"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/biisal/bai/internal/tui/commands"
	"github.com/biisal/bai/internal/tui/styles"
)

const maxItems = 10

type Choice struct {
	Label   string
	OnClick func() tea.Cmd
}

func (c Choice) FilterValue() string { return c.Label }

type Prompt struct {
	Text        string
	Description string
	Width       int
	choices     list.Model
}

func New(text, description string, choices []Choice) *Prompt {
	items := make([]list.Item, len(choices))
	for i, c := range choices {
		items[i] = c
	}
	return &Prompt{
		Text:        text,
		Description: description,
		choices:     commands.NewList(items, 0, len(items)),
	}
}

func (p *Prompt) UpdateSize(width int) {
	p.Width = width
	p.choices.SetWidth(width)
	n := len(p.choices.Items())
	p.choices.SetShowPagination(n > maxItems)
	if n > maxItems {
		p.choices.SetHeight(maxItems + 2)
		return
	}
	p.choices.SetHeight(n)
}

func (p *Prompt) View() string {
	body := styles.StylePromptText.Render(p.Text + "\n")
	if p.Description != "" {
		body = lipgloss.JoinVertical(lipgloss.Left, body,
			styles.StylePromptText.Faint(true).Render(p.Description+"\n"))
	}
	helpLable := "j/k/up/down: navigate, enter: select, esc: cancel"

	body = lipgloss.JoinVertical(lipgloss.Left, body, p.choices.View(),
		styles.StylePromptText.Faint(true).Render("\n"+helpLable))
	return styles.StyleInput.Width(p.Width).Render(body)
}

func (p *Prompt) Update(msg tea.KeyPressMsg) (cmd tea.Cmd, handled bool) {
	switch msg.String() {
	case "esc":
		return nil, true
	case "enter":
		if c, ok := p.choices.SelectedItem().(Choice); ok && c.OnClick != nil {
			return c.OnClick(), true
		}
	}
	p.choices, _ = p.choices.Update(msg)
	return nil, false
}

type Queue struct {
	mu      sync.Mutex
	prompts []*Prompt
	width   int
}

func (q *Queue) SetWidth(width int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.width = width
	for _, p := range q.prompts {
		p.UpdateSize(width)
	}
}

func (q *Queue) Enqueue(p *Prompt) {
	q.mu.Lock()
	defer q.mu.Unlock()
	p.UpdateSize(q.width)
	q.prompts = append(q.prompts, p)
}

func (q *Queue) Front() *Prompt {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.prompts) == 0 {
		return nil
	}
	return q.prompts[0]
}

func (q *Queue) Empty() bool { return q.Len() == 0 }

func (q *Queue) Len() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.prompts)
}

func (q *Queue) UpdateFront(msg tea.KeyPressMsg) tea.Cmd {
	front := q.Front()
	if front == nil {
		return nil
	}
	cmd, handled := front.Update(msg)
	if handled {
		q.mu.Lock()
		if len(q.prompts) > 0 && q.prompts[0] == front {
			q.prompts = q.prompts[1:]
		}
		q.mu.Unlock()
	}
	return cmd
}
