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
	form.SubmitCmd = tea.Quit
	form.CancelCmd = tea.Quit
	model := &backableSelect{form: form}
	result, err := tea.NewProgram(model, tea.WithOutput(os.Stderr)).Run()
	if err != nil {
		return "", err
	}
	completed, ok := result.(*backableSelect)
	if !ok {
		return "", errors.New("selection did not complete")
	}
	if completed.back {
		return "", ErrBack
	}
	if completed.form.State == huh.StateAborted {
		return "", ErrExit
	}
	return value, nil
}

func normalizeFormError(err error) error {
	if errors.Is(err, huh.ErrUserAborted) {
		return ErrExit
	}
	return err
}

type backableSelect struct {
	form *huh.Form
	back bool
}

func (model *backableSelect) Init() tea.Cmd { return model.form.Init() }

func (model *backableSelect) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := message.(tea.KeyMsg); ok && (key.Type == tea.KeyLeft || key.Type == tea.KeyEsc) {
		model.back = true
		return model, tea.Quit
	}
	updated, command := model.form.Update(message)
	model.form = updated.(*huh.Form)
	return model, command
}

func (model *backableSelect) View() string { return model.form.View() }
