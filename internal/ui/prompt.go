package ui

import (
	"strings"

	"github.com/charmbracelet/huh"
)

func Prompt(title string) (string, error) {
	var value string
	err := huh.NewInput().Title(title).Value(&value).Run()
	return strings.TrimSpace(value), err
}
