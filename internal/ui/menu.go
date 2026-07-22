package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

type Action string

const (
	ActionPull        Action = "pull"
	ActionSnapshot    Action = "snapshot"
	ActionRestore     Action = "restore"
	ActionList        Action = "list"
	ActionConnections Action = "connections"
	ActionConfig      Action = "config"
	ActionDoctor      Action = "doctor"
)

type item struct {
	Label  string
	Action Action
}

var menuItems = []item{
	{"Synchronize remote to local", ActionPull},
	{"Create snapshot", ActionSnapshot},
	{"Restore snapshot", ActionRestore},
	{"List snapshots", ActionList},
	{"Manage connections", ActionConnections},
	{"Configure DBS", ActionConfig},
	{"Run diagnostics", ActionDoctor},
}

type Menu struct {
	cursor   int
	selected Action
	done     bool
	summary  string
}

func NewMenu() Menu { return Menu{} }

func NewMenuWithSummary(summary string) Menu { return Menu{summary: summary} }

func (Menu) Init() tea.Cmd { return nil }

func (menu Menu) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	key, ok := message.(tea.KeyMsg)
	if !ok {
		return menu, nil
	}
	switch key.String() {
	case "ctrl+c", "q", "esc":
		menu.done = true
		return menu, tea.Quit
	case "up", "k":
		if menu.cursor > 0 {
			menu.cursor--
		}
	case "down", "j":
		if menu.cursor < len(menuItems)-1 {
			menu.cursor++
		}
	case "enter":
		menu.selected = menuItems[menu.cursor].Action
		menu.done = true
		return menu, tea.Quit
	}
	return menu, nil
}

func (menu Menu) View() string {
	if menu.done {
		return ""
	}
	var builder strings.Builder
	builder.WriteString("DBS — database snapshots and safe synchronization\n\n")
	if menu.summary != "" {
		builder.WriteString(menu.summary)
		builder.WriteString("\n\n")
	}
	for index, item := range menuItems {
		cursor := "  "
		if index == menu.cursor {
			cursor = "> "
		}
		fmt.Fprintf(&builder, "%s%s\n", cursor, item.Label)
	}
	builder.WriteString("\n↑/↓ navigate • enter select • q quit\n")
	return builder.String()
}

func (menu Menu) Selected() (Action, bool) { return menu.selected, menu.selected != "" }

func Run(summary ...string) (Action, error) {
	menu := NewMenu()
	if len(summary) > 0 {
		menu = NewMenuWithSummary(summary[0])
	}
	result, err := tea.NewProgram(menu).Run()
	if err != nil {
		return "", err
	}
	menu, ok := result.(Menu)
	if !ok {
		return "", nil
	}
	action, _ := menu.Selected()
	return action, nil
}
