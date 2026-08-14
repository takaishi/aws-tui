package ui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/sahilm/fuzzy"
)

// Choice is one selectable entry in Select.
type Choice struct {
	Name string
	Desc string
}

// Select shows a fuzzy-filterable list of choices, fzf-style, and returns
// the Name of the one the user picks. It returns "" with a nil error if the
// user cancels (esc/ctrl+c) instead of picking one.
func Select(ctx context.Context, title string, choices []Choice) (string, error) {
	names := make([]string, len(choices))
	for i, c := range choices {
		names[i] = c.Name
	}
	m := selectModel{
		title:   title,
		choices: choices,
		names:   names,
		input:   newFilterInput("commands"),
	}
	m.applyFilter()
	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithContext(ctx))
	result, err := p.Run()
	if err != nil {
		return "", fmt.Errorf("failed to run selector: %w", err)
	}
	return result.(selectModel).selected, nil
}

type selectModel struct {
	title    string
	choices  []Choice
	names    []string
	input    textinput.Model
	filtered []listItem
	cursor   int
	selected string
	quitting bool
}

func (m *selectModel) applyFilter() {
	query := strings.TrimSpace(m.input.Value())
	m.filtered = m.filtered[:0]
	if query == "" {
		for i := range m.choices {
			m.filtered = append(m.filtered, listItem{itemIndex: i})
		}
	} else {
		for _, match := range fuzzy.Find(query, m.names) {
			m.filtered = append(m.filtered, listItem{itemIndex: match.Index, matchedRunes: match.MatchedIndexes})
		}
	}
	if m.cursor >= len(m.filtered) {
		m.cursor = len(m.filtered) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
}

func (m selectModel) Init() tea.Cmd {
	return textinput.Blink
}

func (m selectModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if keyMsg, ok := msg.(tea.KeyMsg); ok {
		switch keyMsg.String() {
		case "ctrl+c", "esc":
			m.quitting = true
			return m, tea.Quit
		case "up", "ctrl+p":
			if m.cursor > 0 {
				m.cursor--
			}
			return m, nil
		case "down", "ctrl+n":
			if m.cursor < len(m.filtered)-1 {
				m.cursor++
			}
			return m, nil
		case "enter":
			if len(m.filtered) > 0 {
				m.selected = m.choices[m.filtered[m.cursor].itemIndex].Name
			}
			m.quitting = true
			return m, tea.Quit
		}
	}

	var cmd tea.Cmd
	before := m.input.Value()
	m.input, cmd = m.input.Update(msg)
	if m.input.Value() != before {
		m.applyFilter()
	}
	return m, cmd
}

func (m selectModel) View() string {
	if m.quitting {
		return ""
	}
	var b strings.Builder
	b.WriteString(titleStyle.Render(m.title))
	b.WriteString("\n")
	b.WriteString(m.input.View())
	b.WriteString("\n")
	for i, li := range m.filtered {
		c := m.choices[li.itemIndex]
		desc := ""
		if c.Desc != "" {
			desc = "  " + metaStyle.Render(c.Desc)
		}
		if i == m.cursor {
			name := lipgloss.StyleRunes(c.Name, li.matchedRunes, selectedMatchedStyle, selectedStyle)
			b.WriteString(selectedStyle.Render("> ") + name + desc)
		} else {
			name := lipgloss.StyleRunes(c.Name, li.matchedRunes, matchedStyle, normalStyle)
			b.WriteString("  " + name + desc)
		}
		b.WriteString("\n")
	}
	b.WriteString(helpStyle.Render("↑/↓: move  enter: select  esc: quit"))
	return b.String()
}
