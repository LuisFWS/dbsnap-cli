package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

type Action string

const (
	ActionPull        Action = "pull"
	ActionSnapshots   Action = "snapshots"
	ActionConnections Action = "connections"
	ActionProject     Action = "project"
	ActionConfig      Action = "config"
	ActionDoctor      Action = "doctor"
)

type item struct {
	Label  string
	Action Action
}

var standardMenuItems = []item{
	{"Snapshots", ActionSnapshots},
	{"Synchronize remote to local", ActionPull},
	{"Connections", ActionConnections},
	{"Switch project", ActionProject},
	{"Configure", ActionConfig},
	{"Run diagnostics", ActionDoctor},
}

type Menu struct {
	cursor   int
	selected Action
	done     bool
	summary  string
	items    []item
}

func NewMenu() Menu { return newMenu("", false) }

func NewMenuWithSummary(summary string) Menu { return newMenu(summary, false) }

func NewMenuWithConfiguration(summary string) Menu { return newMenu(summary, true) }

func newMenu(summary string, configureFirst bool) Menu {
	items := make([]item, 0, len(standardMenuItems)+1)
	if configureFirst {
		items = append(items, item{"Configure current project", ActionConfig})
	}
	items = append(items, standardMenuItems...)
	return Menu{summary: summary, items: items}
}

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
		if menu.cursor < len(menu.items)-1 {
			menu.cursor++
		}
	case "enter":
		menu.selected = menu.items[menu.cursor].Action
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
	builder.WriteString(RenderTitle())
	builder.WriteString("\n\n")
	if menu.summary != "" {
		builder.WriteString(RenderSummary(menu.summary))
		builder.WriteString("\n\n")
	}
	for index, item := range menu.items {
		warning := item.Label == "Configure current project"
		fmt.Fprintln(&builder, RenderMenuItem(item.Label, index == menu.cursor, warning))
	}
	builder.WriteString("\n")
	builder.WriteString(RenderFooter())
	builder.WriteString("\n")
	return builder.String()
}

func (menu Menu) Selected() (Action, bool) { return menu.selected, menu.selected != "" }

func Run(summary string, configureFirst ...bool) (Action, error) {
	menu := NewMenu()
	if len(configureFirst) > 0 && configureFirst[0] {
		menu = NewMenuWithConfiguration(summary)
	} else if summary != "" {
		menu = NewMenuWithSummary(summary)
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
