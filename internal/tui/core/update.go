package tui

import (
	"context"
	"fmt"
	"log/slog"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"github.com/biisal/bai/internal/agent/core/tools"
	"github.com/biisal/bai/internal/config"
	repo "github.com/biisal/bai/internal/db/sqlc"
	"github.com/biisal/bai/internal/files"
	broker "github.com/biisal/bai/internal/pubsub"
	"github.com/biisal/bai/internal/tui/commands"
	"github.com/biisal/bai/internal/tui/styles"
)

func (m Model) streamChat(ctx context.Context, text string) tea.Cmd {
	return func() tea.Msg {
		if err := m.app.Gateway.StreamChat(ctx, text); err != nil {
			m.app.Broker.Publish(m.ctx, broker.Message{
				Type: broker.EventAgentError, Text: err.Error(), IsComplete: true,
			})
			return nil
		}
		return nil
	}
}

func (m Model) disableAutoGitInit() tea.Cmd {
	return func() tea.Msg {
		if err := m.app.DB.UpsertDirectorySettings(m.ctx, repo.UpsertDirectorySettingsParams{
			Directory:   files.CurrentDir(),
			AutoGitInit: false,
		}); err != nil {
			slog.Error("disable auto git init", "error", err)
		}
		return nil
	}
}

func (m *Model) MatchCommand() tea.Cmd {
	if !m.commands.ShowList {
		return nil
	}

	switch item := m.commands.List.SelectedItem().(type) {
	case commands.ConversationItem:
		messages, err := m.app.Gateway.GetMessagesByConversationID(m.ctx, item.Conversation.ID)
		if err != nil {
			slog.Error("match_conversation_get_messages", "err", err)
			return func() tea.Msg {
				m.app.Broker.Publish(m.ctx, broker.Message{
					Type:       broker.EventSystemNoticeError,
					Text:       fmt.Sprintf("Failed to get messages: %v\n", err),
					IsComplete: true,
				})
				return nil
			}
		}
		if err := m.app.Gateway.SetActiveConversation(m.ctx, item.Conversation.ID, nil); err != nil {
			slog.Error("match_conversation_set_active", "err", err)
			m.app.Broker.Publish(m.ctx, broker.Message{
				Type:       broker.EventSystemNoticeError,
				Text:       fmt.Sprintf("Failed to set active conversation: %v\n", err),
				IsComplete: true,
			})
			return nil
		}
		m.commands.ShowList = false
		m.content.ReRenderFromDbConversation(messages)
		m.components.SetChatContent(m.content.Render())
		m.components.ScrollChatToBottom()
		m.components.textArea.SetValue("")
		return nil

	case commands.CommandItem:
		if m.commands.HasSubItems(item.Name) {
			newInput := fmt.Sprintf("%s ", item.Name)
			m.components.SetValue(newInput)
			m.commands.Sync(newInput)
			return nil
		}

		return m.commands.ExecuteCommand(item.Name, commands.CommandContext{
			Gateway:    m.app.Gateway,
			Broker:     m.app.Broker,
			Content:    m.content,
			Components: m.components,
			ShowList:   &m.commands.ShowList,
		})

	case commands.ModelItem:
		if err := m.app.Gateway.AddOrUpdateProvider(m.ctx, item.ProviderName, item.ModelID); err != nil {
			return nil
		}
		m.commands.ShowList = false
		m.components.textArea.SetValue("")
		return func() tea.Msg {
			m.app.Broker.Publish(m.ctx, broker.Message{
				Type:       broker.EventSystemNotice,
				Text:       fmt.Sprintf("Model changed to: %s/%s\n", item.ProviderName, item.ModelID),
				IsComplete: true,
			})
			return nil
		}
	case commands.ThemeItem:
		theme, err := config.NewTheme(item.FilePath)
		if err != nil {
			m.app.Broker.Publish(m.ctx, broker.Message{
				Type: broker.EventSystemNoticeError,
				Text: fmt.Sprintf("failed to get theme from file %s\nError: %s", item.Name, err.Error()),
			})
			return nil
		}
		styles.UpdateStylesUsingConfigTheme(theme)
		m.content.ReRender()
		if err := m.app.Gateway.SetThemeToDB(m.ctx, item.Name); err != nil {
			m.app.Broker.Publish(m.ctx, broker.Message{
				Type: broker.EventSystemNoticeError,
				Text: fmt.Sprintf("failed to set theme to db: %s", err.Error()),
			})
		}
		return Notify(fmt.Sprintf("Theme changed to: %s", item.Name))

	case commands.FileItem:
		m.commands.ShowList = false
		current := m.components.textArea.Value()
		text := files.ReplaceFileQuery(current, item.AbsFilePath)
		m.components.textArea.SetValue(text)
	}
	return nil
}

func (m *Model) SetSize(w, h int) {
	m.Width = w
	m.Height = h

	m.components.textArea.SetWidth(w)
	m.components.promptQueue.SetWidth(w)

	// using viewport
	m.content.SetSize(w, h)
	m.commands.SetSize(w)

	m.components.chatViewPort.SetWidth(w)
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.FocusMsg:
		m.components.SetCursorActive()
		return m, nil
	case tea.BlurMsg:
		m.components.SetCursorInactive()
		return m, nil
	case spinner.TickMsg:
		return m, m.components.handleSpinnerTick(msg)

	case broker.Message:
		switch msg.Type {
		case broker.EventAgentAsk:
			input := msg.Data.(tools.AskInput)
			m.components.promptQueue.Enqueue(newAskUserPrompt(input, &m))
		default:
			m.content.AddSegment(msg.Type, msg.Text, msg.IsComplete)
			m.components.SetChatContent(m.content.Render())

			m.components.ScrollChatToBottomFor(msg)

			if msg.Type == broker.EventStreamDone {
				return m, tea.Batch(waitForMsg(m.messages),
					m.releaseNextQueuedMessage())
			}

		}
		return m, waitForMsg(m.messages)
	case tea.WindowSizeMsg:
		m.SetSize(msg.Width, msg.Height)
		m.content.ReRender()
		m.components.SetChatContent(m.content.Render())

	case commands.GitInitMsg:
		m.components.promptQueue.Enqueue(newGitPrompt(m.app.Gateway.Git(), m.disableAutoGitInit))
		return m, nil

	case NotifyMsg:
		return m, m.components.showNotice(string(msg))
	case notifyExpiredMsg:
		m.components.expireNotice(int(msg))
		return m, nil

	case tea.MouseClickMsg, tea.MouseMotionMsg, tea.MouseReleaseMsg:
		return m, m.components.handleMouse(msg.(tea.MouseMsg))

	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		if !m.components.promptQueue.Empty() {
			return m, m.components.promptQueue.UpdateFront(msg)
		}
		switch msg.String() {
		case "esc":
			if m.commands.ShowList {
				m.commands.ShowList = false
				return m, nil
			}

			if m.chatCtx != nil {
				m.chatCtx.cancel()
				return m, nil
			}
		case "enter":
			text := m.components.textArea.Value()
			if text == "" {
				return m, nil
			}
			if !m.commands.IsCommand(text) {
				m.components.textArea.SetValue("")
				return m, m.submitMessage(text)
			}

			return m, m.MatchCommand()
		}

	}
	var textCmd, listCmd, vpCmd tea.Cmd

	m.components.textArea, textCmd = m.components.textArea.Update(msg)
	m.components.chatViewPort, vpCmd = m.components.chatViewPort.Update(msg)

	m.commands.Sync(m.components.textArea.Value())
	m.commands.List, listCmd = m.commands.List.Update(msg)

	return m, tea.Batch(textCmd, listCmd, vpCmd)
}
