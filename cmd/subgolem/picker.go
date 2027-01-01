package main

import (
	"os"
	"strings"

	"charm.land/bubbles/v2/filepicker"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

type pickerModel struct {
	picker   filepicker.Model
	selected string
	quit     bool
}

func newPickerModel() pickerModel {
	fp := filepicker.New()
	if wd, err := os.Getwd(); err == nil {
		fp.CurrentDirectory = wd
	}
	fp.AllowedTypes = make([]string, 0, len(videoExts))
	for ext := range videoExts {
		fp.AllowedTypes = append(fp.AllowedTypes, ext)
	}
	fp.ShowHidden = false
	fp.DirAllowed = true
	return pickerModel{picker: fp}
}

func (m pickerModel) Init() tea.Cmd {
	return m.picker.Init()
}

func (m pickerModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if msg, ok := msg.(tea.KeyPressMsg); ok {
		if msg.String() == "ctrl+c" || msg.String() == "q" {
			m.quit = true
			return m, tea.Quit
		}
	}
	var cmd tea.Cmd
	m.picker, cmd = m.picker.Update(msg)
	if ok, path := m.picker.DidSelectFile(msg); ok {
		m.selected = path
		return m, tea.Quit
	}
	return m, cmd
}

func (m pickerModel) View() tea.View {
	var b strings.Builder
	b.WriteString("\n")
	b.WriteString(lipgloss.NewStyle().Bold(true).Render("Select a video/audio file"))
	b.WriteString("\n\n")
	b.WriteString(m.picker.View())
	b.WriteString("\n")
	help := lipgloss.NewStyle().Foreground(lipgloss.ANSIColor(240))
	b.WriteString(help.Render("  ← parent dir · enter select · q quit"))
	b.WriteString("\n")
	return tea.NewView(b.String())
}

// runPicker launches the file picker TUI and returns the selected path.
// Returns "" if the user quit without selecting.
func runPicker() (string, error) {
	m := newPickerModel()
	p := tea.NewProgram(m)
	result, err := p.Run()
	if err != nil {
		return "", err
	}
	if pm, ok := result.(pickerModel); ok && !pm.quit {
		return pm.selected, nil
	}
	return "", nil
}
