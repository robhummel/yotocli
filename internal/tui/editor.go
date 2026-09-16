package tui

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/vgaro/yotocli/internal/actions"
	"github.com/vgaro/yotocli/internal/actions/notoicons"
	"github.com/vgaro/yotocli/pkg/yoto"
)

type viewMode int

const (
	modeSelectCard viewMode = iota
	modeTrackList
	modeMoveTrack
	modeEditTitle
	modeIconSearch
)

type iconGridItem struct {
	icon  actions.Icon
	lines []string
}

// EditorModel holds the bubbletea state for the card editor.
type EditorModel struct {
	client *yoto.Client
	cache  *actions.IconCache

	card     *yoto.Card
	modified bool
	status   string
	err      error

	mode viewMode

	// Card selector view
	allCards   []yoto.Card
	cardCursor int

	// Track list view
	trackCursor int
	moveTarget  int

	// Title editor
	titleInput string

	// Icon picker
	iconSearchInput string
	searchKeywords  []string
	iconSearching   bool
	iconResults     []iconGridItem
	iconCursor      int
	gridCols        int
	gridRows        int

	showTrackIcons  bool
	cardIcons       map[string][]string // iconRef -> rendered 8 lines
	iconLoading     map[string]bool     // currently fetching in background

	width  int
	height int
}

// NewEditorModel creates an editor for an already loaded card.
func NewEditorModel(client *yoto.Client, card *yoto.Card) (*EditorModel, error) {
	cache, err := actions.GetDefaultIconCache()
	if err != nil {
		slog.Warn("Failed to load icon cache for editor", "error", err)
	}

	m := &EditorModel{
		client:         client,
		cache:          cache,
		card:           card,
		mode:           modeTrackList,
		trackCursor:    0,
		gridCols:       3,
		gridRows:       2,
		showTrackIcons: true,
		cardIcons:      make(map[string][]string),
		iconLoading:    make(map[string]bool),
		width:          80,
		height:         24,
	}

	return m, nil
}

// NewCardSelectEditorModel creates an editor starting at the card picker screen.
func NewCardSelectEditorModel(client *yoto.Client, allCards []yoto.Card) (*EditorModel, error) {
	cache, err := actions.GetDefaultIconCache()
	if err != nil {
		slog.Warn("Failed to load icon cache for editor", "error", err)
	}

	m := &EditorModel{
		client:         client,
		cache:          cache,
		allCards:       allCards,
		mode:           modeSelectCard,
		cardCursor:     0,
		trackCursor:    0,
		gridCols:       3,
		gridRows:       2,
		showTrackIcons: true,
		cardIcons:      make(map[string][]string),
		iconLoading:    make(map[string]bool),
		width:          80,
		height:         24,
		status:         "Select a card to edit, or press 'q' to exit.",
	}

	return m, nil
}

func (m *EditorModel) Init() tea.Cmd {
	if m.card != nil {
		return m.triggerTrackIconsLoad()
	}
	return nil
}

// Messages
type trackIconLoadedMsg struct {
	iconRef string
	lines   []string
	err     error
}

type iconSearchMsg struct {
	query   string
	results []actions.Icon
	err     error
}

type saveCardMsg struct {
	err error
}

func (m *EditorModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.calcGridLayout()
		return m, nil

	case iconSearchMsg:
		m.iconSearching = false
		if msg.err != nil {
			m.status = fmt.Sprintf("Icon search error: %v", msg.err)
			return m, nil
		}
		m.iconResults = nil
		for _, icon := range msg.results {
			var data []byte
			var err error
			if m.cache != nil {
				data, err = m.cache.Get(icon)
			} else {
				data, err = icon.Bytes()
			}
			var lines []string
			if err == nil {
				lines, _ = actions.RenderIconHalfBlocks(data)
			}
			m.iconResults = append(m.iconResults, iconGridItem{
				icon:  icon,
				lines: lines,
			})
		}
		m.iconCursor = 0
		if len(m.iconResults) == 0 {
			m.status = fmt.Sprintf("No icons found for %q", msg.query)
		} else {
			m.status = fmt.Sprintf("Found %d icons for %q", len(m.iconResults), msg.query)
		}
		return m, nil

	case saveCardMsg:
		if msg.err != nil {
			m.status = fmt.Sprintf("Error saving card: %v", msg.err)
		} else {
			m.modified = false
			m.status = "Card saved successfully!"
		}
		return m, nil

	case loadCardMsg:
		if msg.err != nil {
			m.status = fmt.Sprintf("Failed to load card: %v", msg.err)
			return m, nil
		}
		m.card = msg.card
		m.mode = modeTrackList
		m.trackCursor = 0
		m.status = fmt.Sprintf("Loaded card %q.", m.card.Title)
		return m, m.triggerTrackIconsLoad()

	case trackIconLoadedMsg:
		delete(m.iconLoading, msg.iconRef)
		if len(msg.lines) > 0 {
			m.cardIcons[msg.iconRef] = msg.lines
			if msg.iconRef == defaultAudioIconRef {
				m.cardIcons[""] = msg.lines
			}
		}
		return m, nil

	case tea.KeyMsg:
		if msg.Type == tea.KeyCtrlC || msg.String() == "ctrl+c" {
			return m, tea.Quit
		}

		switch m.mode {
		case modeSelectCard:
			return m.updateSelectCard(msg)
		case modeTrackList:
			return m.updateTrackList(msg)
		case modeMoveTrack:
			return m.updateMoveTrack(msg)
		case modeEditTitle:
			return m.updateEditTitle(msg)
		case modeIconSearch:
			return m.updateIconSearch(msg)
		}
	}

	return m, nil
}

type loadCardMsg struct {
	card *yoto.Card
	err  error
}

func (m *EditorModel) triggerLoadCard(cardID string) tea.Cmd {
	return func() tea.Msg {
		fullCard, err := m.client.GetCard(cardID)
		return loadCardMsg{
			card: fullCard,
			err:  err,
		}
	}
}

func (m *EditorModel) updateSelectCard(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	numCards := len(m.allCards)

	switch msg.String() {
	case "ctrl+c", "q", "esc":
		return m, tea.Quit

	case "up", "k":
		if m.cardCursor > 0 {
			m.cardCursor--
		}
	case "down", "j":
		if m.cardCursor < numCards-1 {
			m.cardCursor++
		}

	case "enter":
		if numCards > 0 && m.cardCursor >= 0 && m.cardCursor < numCards {
			selected := m.allCards[m.cardCursor]
			m.status = fmt.Sprintf("Loading card %q...", selected.Title)
			return m, m.triggerLoadCard(selected.CardID)
		}
	}

	return m, nil
}

func (m *EditorModel) updateTrackList(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	numChapters := 0
	if m.card != nil && m.card.Content != nil {
		numChapters = len(m.card.Content.Chapters)
	}

	switch msg.String() {
	case "ctrl+c", "q":
		if m.modified {
			// Ask or save before quitting
			m.saveCardChanges()
		}
		if len(m.allCards) > 0 {
			// If we opened from the card selector, return to card selection on 'q'
			m.mode = modeSelectCard
			m.status = "Select a card to edit, or press 'q' to exit."
			return m, nil
		}
		return m, tea.Quit

	case "up", "k":
		if m.trackCursor > 0 {
			m.trackCursor--
		}
	case "down", "j":
		if m.trackCursor < numChapters-1 {
			m.trackCursor++
		}

	case "s":
		// Save card
		return m, m.saveCardCmd()

	case "m":
		// Move track
		if numChapters > 1 {
			m.mode = modeMoveTrack
			m.moveTarget = m.trackCursor
			m.status = fmt.Sprintf("Moving track #%d. Use up/down/enter to place, esc to cancel.", m.trackCursor+1)
		}

	case "o":
		// Toggle showTrackIcons
		m.showTrackIcons = !m.showTrackIcons
		if m.showTrackIcons {
			m.status = "Showing track icons."
			return m, m.triggerTrackIconsLoad()
		} else {
			m.status = "Hidden track icons."
			return m, nil
		}

	case "t":
		// Edit title
		if numChapters > 0 {
			m.mode = modeEditTitle
			m.titleInput = m.card.Content.Chapters[m.trackCursor].Title
			m.status = "Edit title and press enter, or esc to cancel."
		}

	case "i", "enter":
		// Edit icon -> trigger icon search using words from title
		if numChapters > 0 {
			m.mode = modeIconSearch
			currTitle := m.card.Content.Chapters[m.trackCursor].Title
			m.iconSearchInput = currTitle
			words := splitTitleToKeywords(currTitle)
			m.searchKeywords = words
			m.iconSearching = true
			m.status = fmt.Sprintf("Searching icons for: %s", strings.Join(words, " "))
			return m, m.triggerIconSearch(words)
		}

	case "d", "x":
		// Delete track
		if numChapters > 0 {
			deletedTitle := m.card.Content.Chapters[m.trackCursor].Title
			m.card.Content.Chapters = append(m.card.Content.Chapters[:m.trackCursor], m.card.Content.Chapters[m.trackCursor+1:]...)
			if m.trackCursor >= len(m.card.Content.Chapters) && m.trackCursor > 0 {
				m.trackCursor--
			}
			m.modified = true
			m.recalculateCardMetadata()
			m.status = fmt.Sprintf("Deleted track %q", deletedTitle)
		}
	}

	return m, nil
}

func (m *EditorModel) updateMoveTrack(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	numChapters := len(m.card.Content.Chapters)

	switch msg.String() {
	case "esc":
		m.mode = modeTrackList
		m.status = "Move cancelled."
		return m, nil

	case "up", "k":
		if m.moveTarget > 0 {
			// Swap with previous
			ch := m.card.Content.Chapters[m.moveTarget]
			m.card.Content.Chapters[m.moveTarget] = m.card.Content.Chapters[m.moveTarget-1]
			m.card.Content.Chapters[m.moveTarget-1] = ch
			m.moveTarget--
			m.trackCursor = m.moveTarget
			m.modified = true
			m.recalculateCardMetadata()
		}
	case "down", "j":
		if m.moveTarget < numChapters-1 {
			// Swap with next
			ch := m.card.Content.Chapters[m.moveTarget]
			m.card.Content.Chapters[m.moveTarget] = m.card.Content.Chapters[m.moveTarget+1]
			m.card.Content.Chapters[m.moveTarget+1] = ch
			m.moveTarget++
			m.trackCursor = m.moveTarget
			m.modified = true
			m.recalculateCardMetadata()
		}

	case "enter":
		m.mode = modeTrackList
		m.status = fmt.Sprintf("Track moved to position #%d.", m.trackCursor+1)
		return m, nil
	}

	return m, nil
}

func (m *EditorModel) updateEditTitle(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.mode = modeTrackList
		m.status = "Title edit cancelled."
		return m, nil

	case "enter":
		trimmed := strings.TrimSpace(m.titleInput)
		if trimmed != "" {
			m.card.Content.Chapters[m.trackCursor].Title = trimmed
			if len(m.card.Content.Chapters[m.trackCursor].Tracks) > 0 {
				m.card.Content.Chapters[m.trackCursor].Tracks[0].Title = trimmed
			}
			m.modified = true
			m.status = fmt.Sprintf("Updated title to %q.", trimmed)
		}
		m.mode = modeTrackList
		return m, nil

	case "backspace":
		if len(m.titleInput) > 0 {
			m.titleInput = m.titleInput[:len(m.titleInput)-1]
		}
	default:
		if len(msg.String()) == 1 {
			m.titleInput += msg.String()
		}
	}

	return m, nil
}

func (m *EditorModel) updateIconSearch(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.mode = modeTrackList
		m.status = "Icon picking cancelled."
		return m, nil

	case "enter":
		// If on grid, select icon and upload/assign
		if len(m.iconResults) > 0 && m.iconCursor >= 0 && m.iconCursor < len(m.iconResults) {
			selected := m.iconResults[m.iconCursor].icon
			m.status = fmt.Sprintf("Applying icon %s...", selected.Title())

			iconRef, err := actions.UploadIconAsset(m.client, selected, m.cache)
			if err != nil {
				m.status = fmt.Sprintf("Failed to set icon: %v", err)
				return m, nil
			}

			m.card.Content.Chapters[m.trackCursor].Display.Icon16x16 = iconRef
			for j := range m.card.Content.Chapters[m.trackCursor].Tracks {
				m.card.Content.Chapters[m.trackCursor].Tracks[j].Display.Icon16x16 = iconRef
			}
			if len(m.iconResults[m.iconCursor].lines) > 0 {
				m.cardIcons[iconRef] = m.iconResults[m.iconCursor].lines
			}
			m.modified = true
			m.mode = modeTrackList
			m.status = fmt.Sprintf("Assigned icon %q to track #%d.", selected.Title(), m.trackCursor+1)
			return m, nil
		}

	case "left":
		if m.iconCursor > 0 {
			m.iconCursor--
		}
	case "right":
		if m.iconCursor < len(m.iconResults)-1 {
			m.iconCursor++
		}
	case "up":
		if m.iconCursor-m.gridCols >= 0 {
			m.iconCursor -= m.gridCols
		}
	case "down":
		if m.iconCursor+m.gridCols < len(m.iconResults) {
			m.iconCursor += m.gridCols
		}

	case "backspace":
		if len(m.iconSearchInput) > 0 {
			m.iconSearchInput = m.iconSearchInput[:len(m.iconSearchInput)-1]
		}
	case "ctrl+r":
		// Re-trigger search with current input
		words := splitTitleToKeywords(m.iconSearchInput)
		m.iconSearching = true
		m.status = fmt.Sprintf("Searching icons for: %s", strings.Join(words, " "))
		return m, m.triggerIconSearch(words)

	default:
		// Append any typed rune/character
		if msg.Type == tea.KeyRunes || msg.Type == tea.KeySpace {
			m.iconSearchInput += msg.String()
		} else if len(msg.String()) == 1 {
			m.iconSearchInput += msg.String()
		}
	}

	return m, nil
}

func (m *EditorModel) triggerIconSearch(keywords []string) tea.Cmd {
	return func() tea.Msg {
		var searchers = []actions.IconSearcher{
			actions.NewYotoIconSearcher(m.client),
			actions.NewNotoEmojiSearcher(),
			actions.NewYotoIconsDotComSearcher(nil),
		}

		var all []actions.Icon
		seen := make(map[string]bool)

		for _, s := range searchers {
			results, err := s.SearchForIcon(keywords)
			if err != nil {
				continue
			}
			for _, r := range results {
				key := r.Provider() + ":" + r.ID()
				if !seen[key] {
					seen[key] = true
					all = append(all, r)
				}
			}
		}

		return iconSearchMsg{
			query:   strings.Join(keywords, " "),
			results: all,
		}
	}
}

func (m *EditorModel) triggerTrackIconsLoad() tea.Cmd {
	if m.card == nil || m.card.Content == nil {
		return nil
	}

	var cmds []tea.Cmd
	for _, ch := range m.card.Content.Chapters {
		ref := ch.Display.Icon16x16
		if ref == "" {
			ref = defaultAudioIconRef
		}
		if _, ok := m.cardIcons[ref]; ok {
			continue
		}
		if m.iconLoading[ref] {
			continue
		}
		m.iconLoading[ref] = true
		cmds = append(cmds, m.fetchTrackIconCmd(ref))
	}

	if len(cmds) == 0 {
		return nil
	}
	return tea.Batch(cmds...)
}

func (m *EditorModel) fetchTrackIconCmd(iconRef string) tea.Cmd {
	return func() tea.Msg {
		lines, err := m.resolveAndRenderIcon(iconRef)
		return trackIconLoadedMsg{
			iconRef: iconRef,
			lines:   lines,
			err:     err,
		}
	}
}

const defaultAudioIconRef = "yoto:#aUm9i3ex3qqAMYBv-i-O-pYMKuMJGICtR3Vhf289u2Q"

func (m *EditorModel) resolveAndRenderIcon(iconRef string) ([]string, error) {
	if iconRef == "" || iconRef == "default" {
		iconRef = defaultAudioIconRef
	}

	cleanRef := yoto.ParseMediaID(iconRef)
	var data []byte
	var err error

	// 1. Try local cache across known provider subdirectories (yoto, noto-emoji, yotoicons.com)
	if m.cache != nil && m.cache.BaseDir() != "" {
		for _, provider := range []string{"yoto", "noto-emoji", "yotoicons.com"} {
			cacheFile := filepath.Join(m.cache.BaseDir(), provider, cleanRef)
			if d, readErr := os.ReadFile(cacheFile); readErr == nil && len(d) > 0 {
				data = d
				break
			}
		}
	}

	// 2. Check if it's an embedded Noto Emoji
	if len(data) == 0 {
		entry, found := notoicons.FindEmoji(cleanRef)
		if found {
			icon := actions.NewNotoEmojiIcon(entry)
			data, _ = icon.Bytes()
			if len(data) > 0 && m.cache != nil {
				_ = m.cache.StoreCached("noto-emoji", cleanRef, data)
			}
		}
	}

	// 3. If iconRef is a full URL, fetch directly via client
	if len(data) == 0 && (strings.HasPrefix(iconRef, "http://") || strings.HasPrefix(iconRef, "https://")) {
		if m.client != nil {
			data, err = m.client.FetchBytes(iconRef)
			if err == nil && len(data) > 0 && m.cache != nil {
				_ = m.cache.StoreCached("yoto", cleanRef, data)
			}
		}
	}

	// 4. Search user icons and public icons
	if len(data) == 0 && m.client != nil {
		if userIcons, err := m.client.GetUserIcons(); err == nil {
			for _, ui := range userIcons {
				if ui.MediaID == cleanRef || ui.DisplayIconID == cleanRef {
					icon := actions.NewYotoIcon(m.client, ui)
					if m.cache != nil {
						data, _ = m.cache.Get(icon)
					} else {
						data, _ = icon.Bytes()
					}
					break
				}
			}
		}
	}

	if len(data) == 0 && m.client != nil {
		if publicIcons, err := m.client.GetPublicIcons(); err == nil {
			for _, pi := range publicIcons {
				if pi.MediaID == cleanRef || pi.DisplayIconID == cleanRef {
					icon := actions.NewYotoIcon(m.client, pi)
					if m.cache != nil {
						data, _ = m.cache.Get(icon)
					} else {
						data, _ = icon.Bytes()
					}
					break
				}
			}
		}
	}

	if len(data) == 0 {
		return nil, fmt.Errorf("icon data not available for %s", iconRef)
	}

	return actions.RenderIconHalfBlocks(data)
}

func (m *EditorModel) saveCardCmd() tea.Cmd {
	return func() tea.Msg {
		err := m.saveCardChanges()
		return saveCardMsg{err: err}
	}
}

func (m *EditorModel) saveCardChanges() error {
	if !m.modified {
		return nil
	}
	m.recalculateCardMetadata()
	err := m.client.UpdateCard(m.card.CardID, m.card)
	if err == nil {
		m.modified = false
	}
	return err
}

func (m *EditorModel) recalculateCardMetadata() {
	if m.card.Content == nil {
		return
	}
	var totalDur, totalSize int
	for i := range m.card.Content.Chapters {
		key := fmt.Sprintf("%02d", i+1)
		m.card.Content.Chapters[i].Key = key
		m.card.Content.Chapters[i].OverlayLabel = fmt.Sprintf("%d", i+1)
		for j := range m.card.Content.Chapters[i].Tracks {
			m.card.Content.Chapters[i].Tracks[j].Key = key
			m.card.Content.Chapters[i].Tracks[j].OverlayLabel = fmt.Sprintf("%d", i+1)
		}
		totalDur += m.card.Content.Chapters[i].Duration
		if len(m.card.Content.Chapters[i].Tracks) > 0 {
			totalSize += m.card.Content.Chapters[i].Tracks[0].FileSize
		}
	}
	if m.card.Metadata == nil {
		m.card.Metadata = &yoto.Metadata{}
	}
	m.card.Metadata.Media.Duration = totalDur
	m.card.Metadata.Media.FileSize = totalSize
}

func (m *EditorModel) calcGridLayout() {
	// Each icon preview card in grid is ~24 chars wide (title/preview + margin)
	cols := (m.width - 4) / 26
	if cols < 1 {
		cols = 1
	}
	if cols > 8 {
		cols = 8
	}
	m.gridCols = cols

	// Header + title + query prompt + padding ~ 6 lines
	// Status + footer help + padding ~ 4 lines
	// Total vertical overhead is ~ 10 lines
	overhead := 10
	availableHeight := m.height - overhead
	// Each icon row is 11 lines (title + provider + 8 block lines + 1 blank line)
	rows := availableHeight / 11
	if rows < 1 {
		rows = 1
	}
	m.gridRows = rows
}

func splitTitleToKeywords(title string) []string {
	re := regexp.MustCompile(`[a-zA-Z0-9]+`)
	words := re.FindAllString(title, -1)
	var keywords []string
	for _, w := range words {
		wLower := strings.ToLower(w)
		// Skip short noise words
		if len(wLower) > 1 && wLower != "the" && wLower != "and" && wLower != "for" && wLower != "with" {
			keywords = append(keywords, wLower)
		}
	}
	if len(keywords) == 0 && len(words) > 0 {
		return words
	}
	return keywords
}

func (m *EditorModel) View() string {
	var b strings.Builder

	// Header
	headerStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FF5F00"))
	if m.mode == modeSelectCard {
		b.WriteString(headerStyle.Render(" YOTO LIBRARY: SELECT A CARD TO EDIT "))
	} else if m.card != nil {
		b.WriteString(headerStyle.Render(fmt.Sprintf(" YOTO CARD EDITOR: %s (%s) ", m.card.Title, m.card.CardID)))
		if m.modified {
			modStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FFFF00"))
			b.WriteString(modStyle.Render(" [UNSAVED CHANGES]"))
		}
	}
	b.WriteString("\n\n")

	switch m.mode {
	case modeSelectCard:
		b.WriteString(m.renderCardSelectView())
	case modeTrackList, modeMoveTrack:
		b.WriteString(m.renderTrackListView())
	case modeEditTitle:
		b.WriteString(m.renderEditTitleView())
	case modeIconSearch:
		b.WriteString(m.renderIconSearchView())
	}

	// Footer / Status
	b.WriteString("\n")
	if m.status != "" {
		statusStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#5FD7FF"))
		b.WriteString(statusStyle.Render(" "+m.status) + "\n")
	}

	// Help instructions
	helpStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#888888"))
	switch m.mode {
	case modeSelectCard:
		b.WriteString(helpStyle.Render(" [↑/↓] Navigate Cards  [Enter] Select Card  [q/Esc] Quit\n"))
	case modeTrackList:
		b.WriteString(helpStyle.Render(" [↑/↓] Navigate  [i/Enter] Pick Icon  [t] Edit Title  [o] Toggle Icons  [m] Move  [d] Delete  [s] Save  [q] Back/Quit\n"))
	case modeMoveTrack:
		b.WriteString(helpStyle.Render(" [↑/↓] Move Position  [Enter] Confirm  [Esc] Cancel\n"))
	case modeEditTitle:
		b.WriteString(helpStyle.Render(" [Type] Title  [Enter] Save  [Esc] Cancel\n"))
	case modeIconSearch:
		b.WriteString(helpStyle.Render(" [Arrows] Select Icon  [Enter] Choose  [Type+Ctrl+R] Search Term  [Esc] Back\n"))
	}

	return b.String()
}

func (m *EditorModel) renderCardSelectView() string {
	var b strings.Builder

	if len(m.allCards) == 0 {
		return "  No cards found in your Yoto library.\n"
	}

	numCards := len(m.allCards)
	// Calculate window size for card select
	overhead := 8
	availHeight := m.height - overhead
	if availHeight < 3 {
		availHeight = 3
	}

	itemsPerPage := availHeight
	startIdx := 0
	if m.cardCursor >= itemsPerPage {
		startIdx = m.cardCursor - itemsPerPage + 1
	}
	endIdx := startIdx + itemsPerPage
	if endIdx > numCards {
		endIdx = numCards
		startIdx = endIdx - itemsPerPage
		if startIdx < 0 {
			startIdx = 0
		}
	}

	if startIdx > 0 {
		indicatorStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#888888")).Italic(true)
		b.WriteString(indicatorStyle.Render(fmt.Sprintf("    ▲ %d more cards above ▲", startIdx)) + "\n")
	}

	for i := startIdx; i < endIdx; i++ {
		c := m.allCards[i]
		cursor := "  "
		itemStyle := lipgloss.NewStyle()
		if i == m.cardCursor {
			cursor = "▶ "
			itemStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#00FFAF"))
		}

		duration := "0:00"
		if c.Metadata != nil {
			d := c.Metadata.Media.Duration
			duration = fmt.Sprintf("%d:%02d", d/60, d%60)
		}

		line := fmt.Sprintf("%s%2d. %-35s  [%s]  ID: %s", cursor, i+1, truncateStr(c.Title, 35), duration, c.CardID)
		b.WriteString(itemStyle.Render(line) + "\n")
	}

	if endIdx < numCards {
		indicatorStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#888888")).Italic(true)
		b.WriteString(indicatorStyle.Render(fmt.Sprintf("    ▼ %d more cards below ▼", numCards-endIdx)) + "\n")
	}

	return b.String()
}

func (m *EditorModel) renderTrackListView() string {
	var b strings.Builder

	if m.card.Content == nil || len(m.card.Content.Chapters) == 0 {
		return "  No tracks on this card.\n"
	}

	numChapters := len(m.card.Content.Chapters)

	// Determine height per item based on showTrackIcons
	itemHeight := 1
	if m.showTrackIcons {
		itemHeight = 9 // 8 lines of icon + 1 blank line
	}

	overhead := 5
	availHeight := m.height - overhead
	if availHeight < itemHeight {
		availHeight = itemHeight
	}

	itemsPerPage := availHeight / itemHeight
	if itemsPerPage < 1 {
		itemsPerPage = 1
	}

	startIdx := 0
	if m.trackCursor >= itemsPerPage {
		startIdx = m.trackCursor - itemsPerPage + 1
	}
	endIdx := startIdx + itemsPerPage
	if endIdx > numChapters {
		endIdx = numChapters
		startIdx = endIdx - itemsPerPage
		if startIdx < 0 {
			startIdx = 0
		}
	}

	if startIdx > 0 {
		indicatorStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#888888")).Italic(true)
		b.WriteString(indicatorStyle.Render(fmt.Sprintf("    ▲ %d more tracks above ▲", startIdx)) + "\n\n")
	}

	for i := startIdx; i < endIdx; i++ {
		ch := m.card.Content.Chapters[i]
		cursor := "  "
		itemStyle := lipgloss.NewStyle()
		isSelected := i == m.trackCursor
		if isSelected {
			cursor = "▶ "
			itemStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#00FFAF"))
			if m.mode == modeMoveTrack {
				cursor = "⇄ "
				itemStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FFAF00"))
			}
		}

		duration := fmt.Sprintf("%d:%02d", ch.Duration/60, ch.Duration%60)
		iconRef := ch.Display.Icon16x16
		cleanIconRef := iconRef
		if cleanIconRef == "" {
			cleanIconRef = "default"
		} else if strings.HasPrefix(cleanIconRef, "yoto:#") {
			cleanIconRef = strings.TrimPrefix(cleanIconRef, "yoto:#")
		}

		if !m.showTrackIcons {
			line := fmt.Sprintf("%s%2d. %-35s  [%s]  Icon: %s", cursor, i+1, truncateStr(ch.Title, 35), duration, truncateStr(cleanIconRef, 20))
			b.WriteString(itemStyle.Render(line) + "\n")
			continue
		}

		// When showTrackIcons is true: render side-by-side with 8-line icon
		iconLookupRef := iconRef
		if iconLookupRef == "" {
			iconLookupRef = defaultAudioIconRef
		}
		iconLines, hasIcon := m.cardIcons[iconLookupRef]
		if !hasIcon && iconRef != "" {
			iconLines, hasIcon = m.cardIcons[iconRef]
		}

		var preview [8]string
		for row := 0; row < 8; row++ {
			if hasIcon && row < len(iconLines) {
				preview[row] = iconLines[row]
			} else if (m.iconLoading[iconLookupRef] || m.iconLoading[iconRef]) && row == 3 {
				preview[row] = " [loading...]   "
			} else {
				preview[row] = strings.Repeat(" ", 16)
			}
		}

		// Track title & info on lines 1-3
		infoStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#888888"))
		titleLine := fmt.Sprintf("%s%2d. %s", cursor, i+1, ch.Title)
		detailLine := fmt.Sprintf("     Duration: %s   Icon: %s", duration, truncateStr(cleanIconRef, 30))

		for row := 0; row < 8; row++ {
			b.WriteString("  " + preview[row] + "  ")
			switch row {
			case 1:
				b.WriteString(itemStyle.Render(titleLine))
			case 2:
				b.WriteString(infoStyle.Render(detailLine))
			}
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}

	if endIdx < numChapters {
		indicatorStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#888888")).Italic(true)
		b.WriteString(indicatorStyle.Render(fmt.Sprintf("    ▼ %d more tracks below ▼", numChapters-endIdx)) + "\n")
	}

	return b.String()
}

func (m *EditorModel) renderEditTitleView() string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf(" Edit Title for Track #%d:\n\n", m.trackCursor+1))
	inputStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FFFF00")).Background(lipgloss.Color("#333333")).Padding(0, 1)
	b.WriteString("  " + inputStyle.Render(m.titleInput+"█") + "\n\n")
	return b.String()
}

func (m *EditorModel) renderIconSearchView() string {
	var b strings.Builder

	searchStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FFFF00"))
	b.WriteString(fmt.Sprintf(" Icon Search Query (press Ctrl+R to run): %s\n\n", searchStyle.Render(m.iconSearchInput+"█")))

	if m.iconSearching {
		b.WriteString("  Searching icons across providers...\n")
		return b.String()
	}

	if len(m.iconResults) == 0 {
		b.WriteString("  No icons found. Type a new search query and press Ctrl+R.\n")
		return b.String()
	}

	// Render results in grid
	cols := m.gridCols
	if cols < 1 {
		cols = 1
	}
	rows := m.gridRows
	if rows < 1 {
		rows = 1
	}

	// We display a window around the cursor
	itemsPerPage := cols * rows
	page := m.iconCursor / itemsPerPage
	totalPages := (len(m.iconResults) + itemsPerPage - 1) / itemsPerPage
	if totalPages > 1 {
		b.WriteString(fmt.Sprintf("  Showing page %d of %d (%d icons total):\n\n", page+1, totalPages, len(m.iconResults)))
	}

	startIdx := page * itemsPerPage
	endIdx := startIdx + itemsPerPage
	if endIdx > len(m.iconResults) {
		endIdx = len(m.iconResults)
	}

	for rStart := startIdx; rStart < endIdx; rStart += cols {
		rEnd := rStart + cols
		if rEnd > endIdx {
			rEnd = endIdx
		}

		// Each icon preview is 8 lines high + header/title
		// Print title row
		for c := rStart; c < rEnd; c++ {
			card := m.iconResults[c]
			prefix := "  "
			titleStyle := lipgloss.NewStyle()
			if c == m.iconCursor {
				prefix = "▶ "
				titleStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#00FFAF"))
			}
			titleText := fmt.Sprintf("%s%-18s", prefix, truncateStr(card.icon.Title(), 18))
			b.WriteString(titleStyle.Render(titleText) + "   ")
		}
		b.WriteString("\n")

		// Print provider/attribution row
		for c := rStart; c < rEnd; c++ {
			card := m.iconResults[c]
			info := fmt.Sprintf("   %-18s", truncateStr(card.icon.Provider(), 18))
			infoStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#888888"))
			b.WriteString(infoStyle.Render(info) + "   ")
		}
		b.WriteString("\n")

		// Print 8 lines of half-block icon rendering
		for row := 0; row < 8; row++ {
			for c := rStart; c < rEnd; c++ {
				card := m.iconResults[c]
				var iconLine string
				if row < len(card.lines) {
					iconLine = card.lines[row]
				} else {
					iconLine = strings.Repeat(" ", 16)
				}
				b.WriteString("   " + iconLine + "     ")
			}
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}

	return b.String()
}

func truncateStr(s string, max int) string {
	if len(s) <= max {
		return s
	}
	if max <= 3 {
		return s[:max]
	}
	return s[:max-3] + "..."
}
