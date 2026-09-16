//go:generate go run ../../tools/gennoto

package notoicons

import "embed"

// FS embeds all 32x32 Noto Emoji PNG images.
//
//go:embed images/*.png
var FS embed.FS

// FindEmoji looks up a Noto Emoji entry by its ID.
func FindEmoji(id string) (NotoEmojiEntry, bool) {
	for _, e := range AllEmojis {
		if e.ID == id {
			return e, true
		}
	}
	return NotoEmojiEntry{}, false
}
