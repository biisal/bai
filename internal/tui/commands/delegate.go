package commands

import (
	"fmt"
	"io"
	"log/slog"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	themestyles "github.com/biisal/bai/internal/tui/styles"
)

type styles struct {
	title        lipgloss.Style
	item         lipgloss.Style
	selectedItem lipgloss.Style
	pagination   lipgloss.Style
	help         lipgloss.Style
}

func newStyles(width int) styles {
	var s styles
	s.title = lipgloss.NewStyle().MarginLeft(2)
	s.item = lipgloss.NewStyle().PaddingLeft(4).Width(width).Inline(true)
	s.selectedItem = lipgloss.NewStyle().
		PaddingLeft(2).
		Foreground(lipgloss.Color(themestyles.ActiveTheme.Primary)).
		Width(width).
		Inline(true)
	s.pagination = list.DefaultStyles(true).PaginationStyle.PaddingLeft(4)
	s.help = list.DefaultStyles(true).HelpStyle.PaddingLeft(4).PaddingBottom(1)
	return s
}

type itemDelegate struct {
	styles *styles
}

func (d itemDelegate) Height() int                             { return 1 }
func (d itemDelegate) Spacing() int                            { return 0 }
func (d itemDelegate) Update(_ tea.Msg, _ *list.Model) tea.Cmd { return nil }
func (d itemDelegate) Render(w io.Writer,
	m list.Model,
	index int,
	listItem list.Item,
) {
	str := fmt.Sprintf("%d. %s ", index+1, listItem.FilterValue())
	switch v := listItem.(type) {
	case ConversationItem:
		str = fmt.Sprintf("%s - %s", v.Title(), v.Description())
	case ModelItem:
		str = fmt.Sprintf("%s/%s", v.ProviderName, v.ModelID)
	case CommandItem:
		str = fmt.Sprintf("%s - %s", v.Name, v.Desc)
	case FileItem:
		str = v.RelFilePath
	}

	style := d.styles.item
	prefix := "  "

	if index == m.Index() {
		style = d.styles.selectedItem
		prefix = "> "
	}

	if _, err := fmt.Fprint(w, style.Render(prefix+str)); err != nil {
		slog.Error("render_item", "error", err)
	}
}

func NewList(items []list.Item, w, h int) list.Model {
	s := newStyles(0)
	l := list.New(items, itemDelegate{styles: &s}, w, h)
	l.SetShowStatusBar(false)
	l.SetShowTitle(false)
	l.SetShowHelp(false)
	l.SetShowFilter(false)
	l.SetFilteringEnabled(false)
	return l
}
