package file

import (
	"testing"
	"zee-mirror/internal/service"

	"github.com/stretchr/testify/assert"
)

func TestDriveKeyboards(t *testing.T) {
	s := &service.BotService{}
	files := []service.DriveFile{
		{Name: "folder", IsDir: true},
		{Name: "a.txt", Path: "sub/a.txt"},
	}

	kb := buildDriveNavigationKeyboard(s, "id", files, "docs", 0)
	assert.Len(t, kb.InlineKeyboard, 2)
	assert.Contains(t, *kb.InlineKeyboard[0][0].CallbackData, "dr:c:id:")
	assert.Contains(t, *kb.InlineKeyboard[0][1].CallbackData, "dr:i:id:")
	nav := kb.InlineKeyboard[1]
	assert.Equal(t, "dr:h", *nav[0].CallbackData, "parent of a top folder is home")
	assert.Equal(t, "dr:x", *nav[len(nav)-1].CallbackData)

	root := buildDriveNavigationKeyboard(s, "id", nil, "", 0)
	assert.Len(t, root.InlineKeyboard, 1, "root has no Naik button")

	id := (*kb.InlineKeyboard[0][0].CallbackData)[len("dr:c:id:"):]
	got, ok := s.GetPath(id)
	assert.True(t, ok)
	assert.Equal(t, "docs/folder", got)

	var many []service.DriveFile
	for i := 0; i < 80; i++ {
		many = append(many, service.DriveFile{Name: "f"})
	}
	assert.LessOrEqual(t, len(buildSearchNavigationKeyboard(s, "id", many).InlineKeyboard), drivePageSize/2+1)

	info := buildFileInfoKeyboard(s, "id", "docs/a.txt", "https://example.com/x")
	assert.NotNil(t, info.InlineKeyboard[0][0].URL)
	noLink := buildFileInfoKeyboard(s, "id", "docs/a.txt", "not a url")
	assert.Nil(t, noLink.InlineKeyboard[0][0].URL)
}
