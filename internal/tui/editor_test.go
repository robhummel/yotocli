package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vgaro/yotocli/pkg/yoto"
)

func TestSplitTitleToKeywords(t *testing.T) {
	kws := splitTitleToKeywords("Arthur and the Lost Library Card")
	expected := []string{"arthur", "lost", "library", "card"}
	if strings.Join(kws, " ") != strings.Join(expected, " ") {
		t.Errorf("expected %v, got %v", expected, kws)
	}
}

func TestEditorModelNavigationAndEdit(t *testing.T) {
	card := &yoto.Card{
		CardID: "card123",
		Title:  "Test Card",
		Content: &yoto.Content{
			Chapters: []yoto.Chapter{
				{
					Key:      "01",
					Title:    "Track One",
					Duration: 120,
					Display:  yoto.Display{Icon16x16: "icon1"},
				},
				{
					Key:      "02",
					Title:    "Track Two",
					Duration: 240,
					Display:  yoto.Display{Icon16x16: "icon2"},
				},
			},
		},
	}

	model, err := NewEditorModel(nil, card)
	if err != nil {
		t.Fatalf("NewEditorModel failed: %v", err)
	}

	// Test Initial View
	view := model.View()
	if !strings.Contains(view, "Track One") || !strings.Contains(view, "Track Two") {
		t.Errorf("expected view to contain track titles, got:\n%s", view)
	}

	// Move cursor down
	m, _ := model.Update(tea.KeyMsg{Type: tea.KeyDown})
	editor := m.(*EditorModel)
	if editor.trackCursor != 1 {
		t.Errorf("expected trackCursor 1, got %d", editor.trackCursor)
	}

	// Test Title Edit
	m, _ = editor.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	editor = m.(*EditorModel)
	if editor.mode != modeEditTitle {
		t.Errorf("expected modeEditTitle, got %v", editor.mode)
	}
	editor.titleInput = "Updated Title Two"
	m, _ = editor.Update(tea.KeyMsg{Type: tea.KeyEnter})
	editor = m.(*EditorModel)
	if editor.card.Content.Chapters[1].Title != "Updated Title Two" {
		t.Errorf("expected title to be updated, got %s", editor.card.Content.Chapters[1].Title)
	}
	if !editor.modified {
		t.Errorf("expected modified to be true")
	}

	// Test Move Track Mode
	m, _ = editor.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	editor = m.(*EditorModel)
	if editor.mode != modeMoveTrack {
		t.Errorf("expected modeMoveTrack, got %v", editor.mode)
	}
	// Move up
	m, _ = editor.Update(tea.KeyMsg{Type: tea.KeyUp})
	editor = m.(*EditorModel)
	if editor.card.Content.Chapters[0].Title != "Updated Title Two" {
		t.Errorf("expected swapped track 0 to be 'Updated Title Two', got %s", editor.card.Content.Chapters[0].Title)
	}
	// Confirm move
	m, _ = editor.Update(tea.KeyMsg{Type: tea.KeyEnter})
	editor = m.(*EditorModel)
	if editor.mode != modeTrackList {
		t.Errorf("expected modeTrackList after confirming move, got %v", editor.mode)
	}

	// Test Delete Track
	m, _ = editor.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	editor = m.(*EditorModel)
	if len(editor.card.Content.Chapters) != 1 {
		t.Errorf("expected 1 track after deletion, got %d", len(editor.card.Content.Chapters))
	}
}

func TestEditorModelCardSelection(t *testing.T) {
	cards := []yoto.Card{
		{CardID: "card1", Title: "Bedtime Stories"},
		{CardID: "card2", Title: "Adventure Tales"},
	}

	model, err := NewCardSelectEditorModel(nil, cards)
	if err != nil {
		t.Fatalf("NewCardSelectEditorModel failed: %v", err)
	}

	if model.mode != modeSelectCard {
		t.Fatalf("expected modeSelectCard, got %v", model.mode)
	}

	view := model.View()
	if !strings.Contains(view, "Bedtime Stories") || !strings.Contains(view, "Adventure Tales") {
		t.Errorf("expected card list view to contain card titles, got:\n%s", view)
	}

	// Move cursor down
	m, _ := model.Update(tea.KeyMsg{Type: tea.KeyDown})
	editor := m.(*EditorModel)
	if editor.cardCursor != 1 {
		t.Errorf("expected cardCursor 1, got %d", editor.cardCursor)
	}
}

func TestEditorModelIconSearchTyping(t *testing.T) {
	card := &yoto.Card{
		CardID: "card123",
		Title:  "Test Card",
		Content: &yoto.Content{
			Chapters: []yoto.Chapter{
				{Title: "Intro Track"},
			},
		},
	}

	model, err := NewEditorModel(nil, card)
	if err != nil {
		t.Fatalf("NewEditorModel failed: %v", err)
	}

	// Enter icon search mode
	m, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'i'}})
	editor := m.(*EditorModel)
	if editor.mode != modeIconSearch {
		t.Fatalf("expected modeIconSearch, got %v", editor.mode)
	}

	// Reset search input to empty
	editor.iconSearchInput = ""

	// Type "space" (which includes 's')
	for _, ch := range "space" {
		m, _ = editor.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{ch}})
		editor = m.(*EditorModel)
	}

	if editor.iconSearchInput != "space" {
		t.Errorf("expected iconSearchInput to be 'space', got %q", editor.iconSearchInput)
	}
}

func TestEditorModelCtrlCQuits(t *testing.T) {
	card := &yoto.Card{
		CardID: "card123",
		Title:  "Test Card",
		Content: &yoto.Content{
			Chapters: []yoto.Chapter{
				{Title: "Intro Track"},
			},
		},
	}

	model, err := NewEditorModel(nil, card)
	if err != nil {
		t.Fatalf("NewEditorModel failed: %v", err)
	}

	// 1. In track list mode, ctrl+c should return tea.Quit
	_, cmd := model.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatalf("expected tea.Quit command on ctrl+c in track list mode, got nil")
	}

	// 2. In icon search mode, ctrl+c should return tea.Quit
	m, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'i'}})
	editor := m.(*EditorModel)
	if editor.mode != modeIconSearch {
		t.Fatalf("expected modeIconSearch, got %v", editor.mode)
	}

	_, cmd = editor.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatalf("expected tea.Quit command on ctrl+c in icon search mode, got nil")
	}

	// 3. In edit title mode, ctrl+c should return tea.Quit
	titleModel, err := NewEditorModel(nil, card)
	if err != nil {
		t.Fatalf("NewEditorModel failed: %v", err)
	}
	m, _ = titleModel.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	editor = m.(*EditorModel)
	if editor.mode != modeEditTitle {
		t.Fatalf("expected modeEditTitle, got %v", editor.mode)
	}

	_, cmd = editor.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatalf("expected tea.Quit command on ctrl+c in edit title mode, got nil")
	}
}

func TestEditorModelWindowResize(t *testing.T) {
	card := &yoto.Card{
		CardID: "card123",
		Title:  "Test Card",
		Content: &yoto.Content{
			Chapters: []yoto.Chapter{
				{Title: "Intro Track"},
			},
		},
	}

	model, err := NewEditorModel(nil, card)
	if err != nil {
		t.Fatalf("NewEditorModel failed: %v", err)
	}

	// Default values
	if model.gridCols != 3 || model.gridRows != 2 {
		t.Errorf("expected default 3 cols and 2 rows, got cols=%d rows=%d", model.gridCols, model.gridRows)
	}

	// Large window: 160 width, 60 height
	m, _ := model.Update(tea.WindowSizeMsg{Width: 160, Height: 60})
	editor := m.(*EditorModel)

	// (160 - 4) / 26 = 6 cols
	if editor.gridCols != 6 {
		t.Errorf("expected 6 cols for width 160, got %d", editor.gridCols)
	}
	// (60 - 10) / 11 = 4 rows
	if editor.gridRows != 4 {
		t.Errorf("expected 4 rows for height 60, got %d", editor.gridRows)
	}

	// Small window: 40 width, 15 height
	m, _ = editor.Update(tea.WindowSizeMsg{Width: 40, Height: 15})
	editor = m.(*EditorModel)

	// (40 - 4) / 26 = 1 col
	if editor.gridCols != 1 {
		t.Errorf("expected 1 col for width 40, got %d", editor.gridCols)
	}
	// (15 - 10) / 11 = 0 -> clamped to 1 row
	if editor.gridRows != 1 {
		t.Errorf("expected 1 row for height 15, got %d", editor.gridRows)
	}
}

func TestEditorModelToggleTrackIcons(t *testing.T) {
	card := &yoto.Card{
		CardID: "card123",
		Title:  "Test Card",
		Content: &yoto.Content{
			Chapters: []yoto.Chapter{
				{Title: "Track 1", Duration: 120, Display: yoto.Display{Icon16x16: "test-icon"}},
			},
		},
	}

	model, err := NewEditorModel(nil, card)
	if err != nil {
		t.Fatalf("NewEditorModel failed: %v", err)
	}

	if !model.showTrackIcons {
		t.Errorf("expected showTrackIcons to default to true")
	}

	// Press 'o' to toggle off
	m, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'o'}})
	editor := m.(*EditorModel)
	if editor.showTrackIcons {
		t.Errorf("expected showTrackIcons to be false after 'o'")
	}
	if editor.status != "Hidden track icons." {
		t.Errorf("expected status 'Hidden track icons.', got %q", editor.status)
	}

	// Press 'o' again to toggle back on
	m, cmd := editor.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'o'}})
	editor = m.(*EditorModel)
	if !editor.showTrackIcons {
		t.Errorf("expected showTrackIcons to be true after second 'o'")
	}
	if editor.status != "Showing track icons." {
		t.Errorf("expected status 'Showing track icons.', got %q", editor.status)
	}
	if cmd == nil {
		t.Errorf("expected cmd to trigger loading icons when toggled on")
	}
}

func TestEditorModelTrackListScrolling(t *testing.T) {
	// Create a card with 10 tracks
	var chapters []yoto.Chapter
	for i := 1; i <= 10; i++ {
		chapters = append(chapters, yoto.Chapter{
			Title:    fmt.Sprintf("Track %02d", i),
			Duration: 60,
		})
	}
	card := &yoto.Card{
		CardID:  "card123",
		Title:   "Long Album",
		Content: &yoto.Content{Chapters: chapters},
	}

	model, err := NewEditorModel(nil, card)
	if err != nil {
		t.Fatalf("NewEditorModel failed: %v", err)
	}

	// Set height to 24 lines. With showTrackIcons=true (itemHeight=9), (24-5)/9 = 2 items per page
	model.height = 24
	model.showTrackIcons = true

	view := model.View()
	// Should see Track 01 and Track 02 initially, with overflow below
	if !strings.Contains(view, "Track 01") || !strings.Contains(view, "Track 02") {
		t.Errorf("expected top tracks in view initially")
	}
	if strings.Contains(view, "Track 10") {
		t.Errorf("Track 10 should not be in initial window view")
	}
	if !strings.Contains(view, "more tracks below") {
		t.Errorf("expected 'more tracks below' indicator")
	}

	// Move cursor down to the last track
	for i := 0; i < 9; i++ {
		m, _ := model.Update(tea.KeyMsg{Type: tea.KeyDown})
		model = m.(*EditorModel)
	}

	if model.trackCursor != 9 {
		t.Fatalf("expected trackCursor 9, got %d", model.trackCursor)
	}

	// View should now show Track 10 and indicator for tracks above
	view = model.View()
	if !strings.Contains(view, "Track 10") {
		t.Errorf("expected Track 10 in view when scrolled to end")
	}
	if !strings.Contains(view, "more tracks above") {
		t.Errorf("expected 'more tracks above' indicator when scrolled down")
	}
	if strings.Contains(view, "Track 01") {
		t.Errorf("Track 01 should be scrolled out of view")
	}
}

func TestEditorModelCardSelectScrolling(t *testing.T) {
	var cards []yoto.Card
	for i := 1; i <= 20; i++ {
		cards = append(cards, yoto.Card{
			CardID: fmt.Sprintf("id%02d", i),
			Title:  fmt.Sprintf("Card %02d", i),
		})
	}

	model, err := NewCardSelectEditorModel(nil, cards)
	if err != nil {
		t.Fatalf("NewCardSelectEditorModel failed: %v", err)
	}

	// Set height to 12. availHeight = 12 - 8 = 4 items per page
	model.height = 12

	view := model.View()
	if !strings.Contains(view, "Card 01") {
		t.Errorf("expected Card 01 initially")
	}
	if strings.Contains(view, "Card 20") {
		t.Errorf("Card 20 should not be visible initially")
	}
	if !strings.Contains(view, "more cards below") {
		t.Errorf("expected 'more cards below' indicator")
	}

	// Scroll to end
	for i := 0; i < 19; i++ {
		m, _ := model.Update(tea.KeyMsg{Type: tea.KeyDown})
		model = m.(*EditorModel)
	}

	view = model.View()
	if !strings.Contains(view, "Card 20") {
		t.Errorf("expected Card 20 when scrolled to bottom")
	}
	if !strings.Contains(view, "more cards above") {
		t.Errorf("expected 'more cards above' indicator")
	}
}

func TestEditorModelResolveAndRenderIcon(t *testing.T) {
	model, err := NewEditorModel(nil, nil)
	if err != nil {
		t.Fatalf("NewEditorModel failed: %v", err)
	}

	// Test embedded noto emoji resolution (e.g. 1f436 -> dog emoji)
	lines, err := model.resolveAndRenderIcon("1f436")
	if err != nil {
		t.Errorf("expected to resolve embedded emoji 1f436, got error: %v", err)
	}
	if len(lines) != 8 {
		t.Errorf("expected 8 lines for rendered icon, got %d", len(lines))
	}

	// Test default icon resolution for empty string
	// (Will attempt default audio icon ref. If not cached, returns error or data depending on disk cache)
	linesEmpty, _ := model.resolveAndRenderIcon("")
	// If local cache has default icon, it should render 8 lines; otherwise gracefully returns error without panic
	if linesEmpty != nil && len(linesEmpty) != 8 {
		t.Errorf("expected 8 lines if rendered, got %d", len(linesEmpty))
	}
}
