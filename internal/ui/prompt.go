package ui

import (
	"errors"
	"strings"

	"github.com/charmbracelet/huh"
)

type Choice struct {
	Label string
	Value string
}

func Prompt(title string) (string, error) {
	var value string
	input := huh.NewInput().Title(title).Value(&value)
	err := huh.NewForm(huh.NewGroup(input)).WithTheme(huh.ThemeCatppuccin()).Run()
	return strings.TrimSpace(value), err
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
	selectField := huh.NewSelect[string]().Title(title).Options(options...).Value(&value)
	err := huh.NewForm(huh.NewGroup(selectField)).WithTheme(huh.ThemeCatppuccin()).Run()
	return value, err
}
