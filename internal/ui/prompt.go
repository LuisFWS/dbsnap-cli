package ui

import (
	"errors"
	"os"
	"strings"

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
	return choose(title, choices, "")
}

func ChooseWithNote(title string, choices []Choice, note string) (string, error) {
	return choose(title, choices, note)
}

func choose(title string, choices []Choice, note string) (string, error) {
	if len(choices) == 0 {
		return "", errors.New("no options are available")
	}
	if os.Getenv("TERM") == "dumb" {
		if note != "" {
			_, _ = os.Stderr.WriteString(RenderDivider(resultDividerWidth(os.Stderr)) + "\n\n" + note + "\n\n")
		}
		options := make([]huh.Option[string], 0, len(choices))
		for _, choice := range choices {
			options = append(options, huh.NewOption(choice.Label, choice.Value))
		}
		var value string
		selectField := huh.NewSelect[string]().Title(title).Options(options...).Value(&value)
		form := huh.NewForm(huh.NewGroup(selectField)).WithTheme(huh.ThemeCatppuccin())
		return value, normalizeFormError(form.Run())
	}
	return runChoiceMenu(title, choices, note)
}

func normalizeFormError(err error) error {
	if errors.Is(err, huh.ErrUserAborted) {
		return ErrExit
	}
	return err
}
