package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

var (
	primaryColor = lipgloss.Color("63")
	accentColor  = lipgloss.Color("86")
	successColor = lipgloss.Color("42")
	warningColor = lipgloss.Color("214")
	errorColor   = lipgloss.Color("196")
	mutedColor   = lipgloss.Color("245")

	titleStyle    = lipgloss.NewStyle().Bold(true).Foreground(primaryColor)
	subtitleStyle = lipgloss.NewStyle().Foreground(mutedColor)
	selectedStyle = lipgloss.NewStyle().Bold(true).Foreground(accentColor)
	mutedStyle    = lipgloss.NewStyle().Foreground(mutedColor)
	warningStyle  = lipgloss.NewStyle().Bold(true).Foreground(warningColor)
	summaryStyle  = lipgloss.NewStyle().BorderStyle(lipgloss.NormalBorder()).
			BorderLeft(true).BorderForeground(primaryColor).PaddingLeft(1)
	commandStyle       = lipgloss.NewStyle().Foreground(accentColor).PaddingLeft(2)
	inlineCommandStyle = lipgloss.NewStyle().Foreground(accentColor)
	successStyle       = lipgloss.NewStyle().Bold(true).Foreground(successColor)
	errorStyle         = lipgloss.NewStyle().Bold(true).Foreground(errorColor)
	infoStyle          = lipgloss.NewStyle().Bold(true).Foreground(primaryColor)
	contextLabelStyle  = lipgloss.NewStyle().Foreground(mutedColor)
	menuLabelStyle     = lipgloss.NewStyle().Bold(true).Foreground(primaryColor)
	menuBlockStyle     = lipgloss.NewStyle().BorderStyle(lipgloss.RoundedBorder()).
				BorderForeground(primaryColor).Padding(0, 1).Width(42)
)

func RenderTitle() string {
	return titleStyle.Render("DBSnap CLI") + subtitleStyle.Render("  database snapshots and safe synchronization")
}

func RenderSummary(summary string) string {
	lines := strings.Split(summary, "\n")
	for index, line := range lines {
		key, value, found := strings.Cut(line, ":")
		if !found {
			continue
		}
		lines[index] = mutedStyle.Render(strings.TrimSpace(key)+":") + " " + strings.TrimSpace(value)
	}
	return summaryStyle.Render(strings.Join(lines, "\n"))
}

func RenderProjectContext(project string) string {
	return contextLabelStyle.Render("Project: ") + selectedStyle.Render(project)
}

func RenderMenuBlock(content string) string {
	return menuLabelStyle.Render("ACTIONS") + "\n" + menuBlockStyle.Render(content)
}

func RenderChoiceMenuBlock(title, content string, width int) string {
	return menuLabelStyle.Render(strings.ToUpper(title)) + "\n" + menuBlockStyle.Width(width).Render(content)
}

func RenderMenuItem(label string, selected, warning bool) string {
	if selected {
		return selectedStyle.Render("● " + label)
	}
	if warning {
		return warningStyle.Render("! " + label)
	}
	return "  " + label
}

func RenderFooter() string {
	return mutedStyle.Render("↑/↓ navigate  •  enter select  •  q/ctrl+c quit")
}

func RenderChoiceFooter() string {
	return mutedStyle.Render("↑/↓ navigate  •  enter select  •  ←/esc back  •  q/ctrl+c quit")
}

func RenderResultTitle() string {
	return menuLabelStyle.Render("RESULT")
}

func RenderResultPrefix() string {
	return titleStyle.Render("│") + " "
}

func RenderDivider(width int) string {
	if width < 1 {
		return ""
	}
	return mutedStyle.Render(strings.Repeat("─", width))
}

func dividerWidth(terminalWidth int) int {
	const fallbackWidth = 60
	if terminalWidth <= 1 {
		return fallbackWidth
	}
	// Leave the final terminal column empty to prevent automatic line wrapping.
	return terminalWidth - 1
}

func RenderSectionTitle(title string) string {
	return titleStyle.Render(strings.ToUpper(title))
}

func RenderListItem(title string) string {
	return selectedStyle.Render("● " + title)
}

func RenderField(label, value string) string {
	return mutedStyle.Render(fmt.Sprintf("  %-15s", label+":")) + value
}

func RenderCommandField(label, command string) string {
	return mutedStyle.Render(fmt.Sprintf("  %-15s", label+":")) + inlineCommandStyle.Render("$ "+command)
}

func CommandMessage(command, help string, flags []string) string {
	message := mutedStyle.Render("Equivalent direct command") + "\n" + commandStyle.Render("$ "+command)
	if len(flags) > 0 {
		message += "\n\n" + mutedStyle.Render("Available flags")
		for _, flag := range flags {
			message += "\n" + commandStyle.Render(flag)
		}
	}
	if help != "" {
		message += "\n\n" + mutedStyle.Render("Examples and full help") + "\n" + commandStyle.Render("$ "+help)
	}
	return message
}

func SuccessMessage(message string) string {
	return successStyle.Render("✓ " + message)
}

func ErrorMessage(message string) string {
	return errorStyle.Render("✗ " + message)
}

func InfoMessage(message string) string {
	return infoStyle.Render("→ " + message)
}
