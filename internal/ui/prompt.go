package ui

import (
	"errors"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"
)

var (
	ErrBack = errors.New("back requested")
	ErrExit = errors.New("exit requested")
)

type Choice struct {
	Label string
	Value string
}

func Prompt(title string) (string, error) {
	var value string
	input := huh.NewInput().Title(title).Description("ctrl+c exit").Value(&value)
	err := huh.NewForm(huh.NewGroup(input)).WithTheme(huh.ThemeCatppuccin()).Run()
	return strings.TrimSpace(value), normalizeFormError(err)
}

func Choose(title string, choices []Choice) (string, error) {
	if len(choices) == 0 {
		return "", errors.New("no options are available")
	}
	options := make([]huh.Option[string], 0, len(choices))
	for _, choice := range choices {
		options = append(options, huh.NewOption(choice.Label, choice.Value))
	}
	var value string
	selectField := huh.NewSelect[string]().Title(title).
		Description("←/esc back  •  ctrl+c exit  •  ↑/↓ navigate  •  enter select").
		Options(options...).Value(&value)
	form := huh.NewForm(huh.NewGroup(selectField)).WithTheme(huh.ThemeCatppuccin())
	if os.Getenv("TERM") == "dumb" {
		return value, normalizeFormError(form.Run())
	}
	back := false
	form.WithProgramOptions(
		tea.WithOutput(os.Stderr),
		tea.WithFilter(backNavigationFilter(&back)),
	)
	err := form.Run()
	if back {
		return "", ErrBack
	}
	return value, normalizeFormError(err)
}

func normalizeFormError(err error) error {
	if errors.Is(err, huh.ErrUserAborted) {
		return ErrExit
	}
	return err
}

func backNavigationFilter(back *bool) func(tea.Model, tea.Msg) tea.Msg {
	return func(_ tea.Model, message tea.Msg) tea.Msg {
		key, ok := message.(tea.KeyMsg)
		if !ok || (key.Type != tea.KeyLeft && key.Type != tea.KeyEsc) {
			return message
		}
		*back = true
		return tea.KeyMsg{Type: tea.KeyCtrlC}
	}
}
