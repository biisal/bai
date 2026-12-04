package tui

import (
	"context"
	"fmt"
	"log/slog"

	tea "charm.land/bubbletea/v2"
	"github.com/biisal/bai/internal/agent"
	"github.com/biisal/bai/internal/agent/core/tools"
	"github.com/biisal/bai/internal/config"
	"github.com/biisal/bai/internal/git"
	broker "github.com/biisal/bai/internal/pubsub"
	"github.com/biisal/bai/internal/tui/commands"
	"github.com/biisal/bai/internal/tui/prompt"
)

func newGitPrompt(repo git.GitRepo, neverAsk func() tea.Cmd) *prompt.Prompt {
	return prompt.New(
		"Keep an undo history of every change — invisible to your project's git.",
		fmt.Sprintf(`Creates a shadow repo in %s and adds it to .gitignore.
Your project's .git is left untouched. Ask again later with %s.`,
			repo.Dir(), commands.GitInitCommand),
		[]prompt.Choice{
			{Label: "Yes (Recommended)", OnClick: func() tea.Cmd {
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
			{Label: "No", OnClick: func() tea.Cmd { return nil }},
			{Label: "Don't ask again", OnClick: func() tea.Cmd {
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
	)
}

type newClearConversationPromptInput struct {
	expiredConversationsCount int
	dbStore                   *agent.Gateway
	cfgPath                   string
	cfg                       *config.Config
}

func newClearConversationPrompt(ctx context.Context, input newClearConversationPromptInput) *prompt.Prompt {
	return prompt.New(
		fmt.Sprintf("Do you want to clear the conversation? (expired: %d)",
			input.expiredConversationsCount),
		fmt.Sprintf(
			"Deletes conversations older than %d days.\nChange the limit with cleanup_period_days in %s.",
			input.cfg.CleanupPeriodDays, input.cfgPath,
		),
		[]prompt.Choice{
			{Label: "Yes", OnClick: func() tea.Cmd {
				if err := input.dbStore.DeleteExpiredConversations(ctx); err != nil {
					return Notify("Failed to delete Conversation")
				}
				return nil
			}},
			{Label: "No", OnClick: func() tea.Cmd { return nil }},
		},
	)
}

func formatSubmitMessage(question, choices string) string {
	return fmt.Sprintf("QUESTION: %s\nCHOICES: %s", question, choices)
}

func newAskUserPrompt(input tools.AskInput, m *Model) *prompt.Prompt {
	choices := make([]prompt.Choice, len(input.Choices))
	for i, c := range input.Choices {
		choices[i] = prompt.Choice{Label: c, OnClick: func() tea.Cmd {
			return tea.Sequence(
				m.submitMessage(formatSubmitMessage(input.Question, c)),
				waitForMsg(m.messages),
			)
		}}
	}
	return prompt.New(input.Question, "", choices)
}
