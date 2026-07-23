package ui

import (
	"errors"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type choiceMenu struct {
	title     string
	choices   []Choice
	cursor    int
	selected  string
	submitted bool
	back      bool
	exit      bool
	done      bool
	width     int
	note      string
}

func newChoiceMenu(title string, choices []Choice) choiceMenu {
	return choiceMenu{title: title, choices: choices}
}

func newChoiceMenuWithNote(title string, choices []Choice, note string) choiceMenu {
	return choiceMenu{title: title, choices: choices, note: note}
}

func (choiceMenu) Init() tea.Cmd { return nil }

func (menu choiceMenu) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	switch message := message.(type) {
	case tea.WindowSizeMsg:
		menu.width = message.Width
		return menu, nil
	case tea.KeyMsg:
		switch message.String() {
		case "ctrl+c", "q":
			menu.exit = true
			menu.done = true
			return menu, tea.Quit
		case "left", "esc":
			menu.back = true
			menu.done = true
			return menu, tea.Quit
		case "up", "k":
			if menu.cursor > 0 {
				menu.cursor--
			}
		case "down", "j":
			if menu.cursor < len(menu.choices)-1 {
				menu.cursor++
			}
		case "enter":
			menu.selected = menu.choices[menu.cursor].Value
			menu.submitted = true
			menu.done = true
			return menu, tea.Quit
		}
	}
	return menu, nil
}

func (menu choiceMenu) View() string {
	if menu.done {
		return ""
	}
	lines := make([]string, 0, len(menu.choices))
	for index, choice := range menu.choices {
		lines = append(lines, RenderMenuItem(choice.Label, index == menu.cursor, false))
	}
	view := RenderChoiceMenuBlock(menu.title, strings.Join(lines, "\n"), menu.choiceWidth())
	if menu.note != "" {
		view += "\n\n" + RenderDivider(dividerWidth(menu.width)) + "\n\n" + menu.note
	}
	return view + "\n\n" + RenderChoiceFooter() + "\n"
}

func (menu choiceMenu) choiceWidth() int {
	width := 42
	for _, choice := range menu.choices {
		if candidate := lipgloss.Width(choice.Label) + 4; candidate > width {
			width = candidate
		}
	}
	maximum := 78
	if menu.width > 0 && menu.width-4 < maximum {
		maximum = menu.width - 4
	}
	if maximum < 24 {
		maximum = 24
	}
	if width > maximum {
		return maximum
	}
	return width
}

func runChoiceMenu(title string, choices []Choice, note string) (string, error) {
	result, err := tea.NewProgram(newChoiceMenuWithNote(title, choices, note), tea.WithOutput(os.Stderr)).Run()
	if err != nil {
		return "", err
	}
	menu, ok := result.(choiceMenu)
	if !ok {
		return "", errors.New("selection did not complete")
	}
	if menu.exit {
		return "", ErrExit
	}
	if menu.back {
		return "", ErrBack
	}
	if !menu.submitted {
		return "", errors.New("selection did not complete")
	}
	return menu.selected, nil
}
