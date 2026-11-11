package tui

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/biisal/bai/internal/agent"
	"github.com/biisal/bai/internal/config"
	"github.com/biisal/bai/internal/git"
	broker "github.com/biisal/bai/internal/pubsub"
	"github.com/biisal/bai/internal/tui/commands"
	"github.com/biisal/bai/internal/tui/styles"
)

type Variant int

const (
	VariantDefault Variant = iota
	VariantSuccess
	VariantError

	narrowWidth = 80
)

func (v Variant) style() lipgloss.Style {
	switch v {
	case VariantSuccess:
		return styles.StylePromptSuccess
	case VariantError:
		return styles.StylePromptError
	default:
		return styles.StylePromptButton
	}
}

type PromptOption struct {
	Text    string
	KeyBind string
	Variant Variant
	handler func() tea.Cmd
}

type Prompt struct {
	Text        string
	Description string
	Options     []PromptOption
	Width       int
}

func (p *Prompt) UpdateSize(width int) {
	p.Width = width
}

func (p *Prompt) View() (string, CompSize) {
	buttons := make([]string, len(p.Options))
	for i, o := range p.Options {
		buttons[i] = o.Variant.style().Render(fmt.Sprintf("%s [%s]", o.Text, o.KeyBind))
	}

	separator := " "
	if p.Width < narrowWidth {
		separator = "\n\n"
	}

	body := lipgloss.JoinVertical(
		lipgloss.Left,
		styles.StylePromptText.Render(p.Text+"\n"),
	)

	if p.Description != "" {
		body = lipgloss.JoinVertical(
			lipgloss.Left,
			body,
			styles.StylePromptText.Faint(true).Render(p.Description+"\n"),
		)
	}

	body = lipgloss.JoinVertical(
		lipgloss.Left,
		body,
		styles.StylePromptText.Render(strings.Join(buttons, separator)),
	)
	view := styles.StyleInput.Width(p.Width).Render(body)
	w, h := lipgloss.Size(view)
	return view, CompSize{Width: w, Height: h}
}

func (p *Prompt) Update(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	for _, o := range p.Options {
		if o.handler != nil && strings.EqualFold(msg.String(), o.KeyBind) {
			return o.handler(), true
		}
	}
	return nil, false
}

func newGitPrompt(repo git.GitRepo, neverAsk func() tea.Cmd) *Prompt {
	return &Prompt{
		Text: "Keep an undo history of every change — invisible to your project's git.",
		Description: fmt.Sprintf(`Creates a shadow repo in %s and adds it to .gitignore.
Your project's .git is left untouched. Ask again later with %s.`,
			repo.Dir(), commands.GitInitCommand),
		Options: []PromptOption{
			{Text: "Yes (Recommended)", KeyBind: "y", Variant: VariantSuccess, handler: func() tea.Cmd {
				if inited, err := repo.CheckIfGitInitialized(); err == nil && inited {
					return Notify("Already initialized")
				}
				if err := repo.Init(); err != nil {
					slog.Error("git init", "error", err)
				}
				if err := repo.InsertToGitIgnore(repo.Dir()); err != nil {
					slog.Error("git insert to gitignore", "error", err)
				}
				return Notify("Git repository initialized successfully.")
			}},
			{Text: "No", KeyBind: "n", Variant: VariantError, handler: func() tea.Cmd { return nil }},
			{Text: "Don't ask again", KeyBind: "d", handler: func() tea.Cmd {
				return tea.Sequence(
					func() tea.Msg {
						return broker.Message{
							Type: broker.EventSystemNotice,
							Text: fmt.Sprintf(
								"we won't ask again for this Directory :! but still you can re-enable it using %s",
								commands.GitInitCommand,
							),
							IsComplete: true,
						}
					},
					neverAsk(),
				)
			}},
		},
	}
}

type newClearConversationPromptInput struct {
	expiredConversationsCount int
	dbStore                   *agent.Gateway
	cfgPath                   string
	cfg                       *config.Config
}

func newClearConversationPrompt(ctx context.Context, input newClearConversationPromptInput) *Prompt {
	return &Prompt{
		Text: fmt.Sprintf("Do you want to clear the conversation? (expired: %d)",
			input.expiredConversationsCount),
		Description: fmt.Sprintf(
			"Deletes conversations older than %d days.\nChange the limit with cleanup_period_days in %s.",
			input.cfg.CleanupPeriodDays, input.cfgPath),
		Options: []PromptOption{
			{
				Text:    "Yes",
				KeyBind: "y",
				Variant: VariantSuccess,
				handler: func() tea.Cmd {
					if err := input.dbStore.
						DeleteExpiredConversations(ctx); err != nil {
						return Notify("Failed to delete Conversation")
					}
					return nil
				},
			},
			{
				Text:    "No",
				KeyBind: "n",
				Variant: VariantError,
				handler: func() tea.Cmd { return nil },
			},
		},
	}
}

type promptQueue struct {
	mu      sync.Mutex
	prompts []*Prompt
	width   int
}

func (q *promptQueue) SetWidth(width int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.width = width
	for _, p := range q.prompts {
		p.UpdateSize(width)
	}
}

func (q *promptQueue) Enqueue(prompt *Prompt) {
	q.mu.Lock()
	defer q.mu.Unlock()
	prompt.UpdateSize(q.width)
	q.prompts = append(q.prompts, prompt)
}

func (q *promptQueue) Dequeue() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.prompts) != 0 {
		q.prompts = q.prompts[1:]
	}
}

func (q *promptQueue) Front() *Prompt {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.prompts) == 0 {
		return nil
	}
	return q.prompts[0]
}

func (q *promptQueue) Empty() bool {
	return q.Len() == 0
}

func (q *promptQueue) Len() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.prompts)
}

func (q *promptQueue) UpdateFront(msg tea.KeyPressMsg) tea.Cmd {
	q.mu.Lock()
	if len(q.prompts) == 0 {
		q.mu.Unlock()
		return nil
	}
	front := q.prompts[0]
	q.mu.Unlock()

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
