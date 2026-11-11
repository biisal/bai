package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	tea "charm.land/bubbletea/v2"

	"github.com/biisal/bai/internal/app"
	"github.com/biisal/bai/internal/config"
	repo "github.com/biisal/bai/internal/db/sqlc"
	broker "github.com/biisal/bai/internal/pubsub"
	tui "github.com/biisal/bai/internal/tui/core"
	"github.com/biisal/bai/internal/tui/styles"
)

func SetTheme(ctx context.Context, dbService *repo.Queries, b broker.Service) {
	themes, err := config.GetAllThemes()
	if err != nil {
		// TODO: init model will call content.Rerender which will erase this messages
		b.Publish(ctx, broker.Message{
			Type: broker.EventSystemNoticeError,
			Text: fmt.Sprintf("faild to load themes, continueing with default theme! Error : %s", err),
		})
	}

	_, themeDir := resolveTheme(ctx, dbService, themes)
	theme, err := config.NewTheme(themeDir)
	if err != nil {
		b.Publish(ctx, broker.Message{
			Type: broker.EventSystemNoticeError,
			Text: fmt.Sprintf("faild to load themes, continueing with default theme! Error : %s", err),
		})
		theme = config.DefaultTheme()
	}
	styles.UpdateStylesUsingConfigTheme(theme)
}

func start(cfg *config.Config, configPath string, dev bool) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	a, err := app.New(ctx, cfg, configPath, dev)
	if err != nil {
		return err
	}
	defer a.Close()

	SetTheme(ctx, a.DB, a.Broker)

	a.Notifier.SessionStarted()

	p := tea.NewProgram(tui.InitModel(ctx, a))
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Oof: %v\n", err)
	}
	return nil
}
