package cmd

import (
	"fmt"
	"log/slog"

	"github.com/spf13/cobra"
	"github.com/vgaro/yotocli/internal/actions"
)

var iconCmd = &cobra.Command{
	Use:   "icon",
	Short: "Manage icons",
}

var uploadIconCmd = &cobra.Command{
	Use:   "upload <file_or_url>",
	Short: "Upload a custom icon (local file or URL)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		source := args[0]
		slog.Info("Uploading icon", "source", source)

		id, err := actions.UploadIcon(apiClient, source)
		if err != nil {
			return err
		}

		slog.Info("Icon uploaded successfully", "id", id)
		fmt.Println(id)
		return nil
	},
}

var pickerIconCmd = &cobra.Command{
	Use:   "picker [card-name-or-id]",
	Short: "Interactive TUI editor and icon picker for card tracks",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return editorCmd.RunE(cmd, args)
	},
}

func init() {
	iconCmd.AddCommand(uploadIconCmd)
	iconCmd.AddCommand(pickerIconCmd)
	rootCmd.AddCommand(iconCmd)
}
