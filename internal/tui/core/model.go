package tui

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/biisal/bai/internal/app"
	"github.com/biisal/bai/internal/consts"
	"github.com/biisal/bai/internal/files"
	broker "github.com/biisal/bai/internal/pubsub"
	chatbuilder "github.com/biisal/bai/internal/tui/chat-builder"
	"github.com/biisal/bai/internal/tui/commands"
	"github.com/biisal/bai/internal/update"
)

type chatContext struct {
	ctx    context.Context
	cancel context.CancelFunc
}

type Model struct {
	messages        <-chan broker.Message
	components      *Component
	Width           int
	Height          int
	ChatContent     *strings.Builder
	ThinkingContent *strings.Builder
	ctx             context.Context
	content         *chatbuilder.Content
	app             *app.App

	windowTitle string

	chatCtx      *chatContext
	messageQueue messageQueue

	commands *commands.Commands
}

func InitModel(ctx context.Context, a *app.App) *Model {
	gitRepo := a.Gateway.Git()
	comp := NewComponent()
	cmds := commands.NewCommands(ctx, a.Config.Providers, a.Gateway, gitRepo)

	return &Model{
		messages:   a.Broker.Subscribe(),
		components: comp, ctx: ctx,
		ChatContent:     &strings.Builder{},
		ThinkingContent: &strings.Builder{},
		content:         chatbuilder.NewContent(),
		commands:        cmds,
		windowTitle:     fmt.Sprintf("bai - %s", files.GetBaseDir()),
		app:             a,
	}
}

func waitForMsg(msgChan <-chan broker.Message) tea.Cmd {
	return func() tea.Msg {
		return <-msgChan
	}
}

func gitInit(m *Model) tea.Cmd {
	return func() tea.Msg {
		slog.Debug("git init started")

		initialized, err := m.app.Gateway.Git().CheckIfGitInitialized()
		if err != nil {
			slog.Error("git status check", "error", err)
			return err
		}
		if initialized {
			return nil
		}
		settings, err := m.app.DB.GetDirectorySettings(m.ctx, files.CurrentDir())
		if errors.Is(err, sql.ErrNoRows) || err == nil && settings.AutoGitInit {
			m.components.promptQueue.Enqueue(newGitPrompt(m.app.Gateway.Git(), m.disableAutoGitInit))
			return func() tea.Msg {
				return nil
			}
		}
		return nil
	}
}

func selfUpdate(ctx context.Context) tea.Cmd {
	return func() tea.Msg {
		tag, err := update.Update(ctx, consts.Version)
		if err != nil {
			slog.Warn("self-update failed", "error", err)
			return nil
		}
		if tag == "" {
			return nil
		}
		return NotifyMsg(fmt.Sprintf("Updated to %s, restart to apply", tag))
	}
}

func promptForCleanup(ctx context.Context, m *Model) tea.Cmd {
	count, err := m.app.Gateway.CountExpiredConversations(ctx)
	if err != nil {
		slog.Error("count expired conversations", "error", err)
		return nil
	}
	if count == 0 {
		return nil
	}
	m.components.promptQueue.Enqueue(newClearConversationPrompt(m.ctx, newClearConversationPromptInput{
		expiredConversationsCount: count,
		dbStore:                   m.app.Gateway,
		cfgPath:                   m.app.ConfigPath,
		cfg:                       m.app.Config,
	}))
	return nil
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(waitForMsg(m.messages), gitInit(&m), selfUpdate(m.ctx), promptForCleanup(m.ctx, &m))
}
