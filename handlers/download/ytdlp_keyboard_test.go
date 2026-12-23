package download

import (
	"testing"
	"zee-mirror/internal/downloader"

	"github.com/stretchr/testify/assert"
)

func TestBuildYTDLPKeyboard(t *testing.T) {
	res := map[int]downloader.FormatInfo{1080: {FPS: 60, Size: 1 << 20}, 720: {}}
	kb := buildYTDLPKeyboard("id", []int{1080, 720}, res, "sess123")

	assert.Equal(t, "ytdlp_q:1080:sess123", *kb.InlineKeyboard[0][0].CallbackData)
	assert.Contains(t, kb.InlineKeyboard[0][0].Text, "1080p60")
	assert.Equal(t, "ytdlp_q:720:sess123", *kb.InlineKeyboard[0][1].CallbackData)

	last := kb.InlineKeyboard[len(kb.InlineKeyboard)-1]
	assert.Equal(t, "ytdlp_q:best:sess123", *last[0].CallbackData)
	assert.Equal(t, "ytdlp_q:audio:sess123", *last[1].CallbackData)

	assert.Len(t, buildYTDLPKeyboard("id", nil, nil, "s").InlineKeyboard, 1, "no heights still offers best and audio")
}
