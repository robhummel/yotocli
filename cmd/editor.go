package cmd

import (
	"fmt"
	"io"
	"log/slog"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"
	"github.com/vgaro/yotocli/internal/tui"
	"github.com/vgaro/yotocli/internal/utils"
)

var editorCmd = &cobra.Command{
	Use:     "editor [card-name-or-id]",
	Aliases: []string{"edit"},
	Short:   "Interactive TUI editor for card tracks, titles, and icons",
	Long: `Open an interactive terminal UI for a Yoto card.
Allows you to navigate tracks, reorder them, edit titles, delete tracks,
and search & pick icons from all icon providers with live grid previews.
If no card is provided, opens a card selector list.`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		cards, err := apiClient.ListCards()
		if err != nil {
			return fmt.Errorf("failed to list cards: %w", err)
		}

		if len(cards) == 0 {
			return fmt.Errorf("no cards found in your Yoto library")
		}

		// Silence logger output during TUI so it doesn't disturb the alternate screen
		oldLogger := slog.Default()
		slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
		defer slog.SetDefault(oldLogger)

		var model *tui.EditorModel

		if len(args) == 0 {
			// No card provided: open card selector
			m, err := tui.NewCardSelectEditorModel(apiClient, cards)
			if err != nil {
				return err
			}
			model = m
		} else {
			cardQuery := args[0]
			card := utils.FindCard(cards, cardQuery)
			if card == nil {
				return fmt.Errorf("card not found: %s", cardQuery)
			}

			fullCard, err := apiClient.GetCard(card.CardID)
			if err != nil {
				return fmt.Errorf("failed to get full card details: %w", err)
			}

			m, err := tui.NewEditorModel(apiClient, fullCard)
			if err != nil {
				return err
			}
			model = m
		}

		p := tea.NewProgram(model, tea.WithAltScreen())
		if _, err := p.Run(); err != nil {
			return fmt.Errorf("error running editor: %w", err)
		}

		return nil
	},
}

func init() {
	rootCmd.AddCommand(editorCmd)
}
