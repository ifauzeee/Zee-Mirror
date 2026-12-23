package userbot

import (
	"context"
	"testing"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/tg"
	"github.com/stretchr/testify/require"
)

type fakeInvoker struct{ calls []bin.Encoder }

func (f *fakeInvoker) Invoke(_ context.Context, in bin.Encoder, out bin.Decoder) error {
	f.calls = append(f.calls, in)
	out.(*tg.MessagesMessagesBox).Messages = &tg.MessagesChannelMessages{}
	return nil
}

func TestGetChannelMessage_NeverReadsPrivateChats(t *testing.T) {
	inv := &fakeInvoker{}
	api := tg.NewClient(inv)

	_, err := getChannelMessage(context.Background(), api, &tg.InputPeerChannel{ChannelID: 5, AccessHash: 6}, 42)
	require.NoError(t, err)
	require.Len(t, inv.calls, 1)
	req, ok := inv.calls[0].(*tg.ChannelsGetMessagesRequest)
	require.True(t, ok, "got %T", inv.calls[0])
	require.Equal(t, &tg.InputChannel{ChannelID: 5, AccessHash: 6}, req.Channel)

	_, err = getChannelMessage(context.Background(), api, &tg.InputPeerUser{UserID: 7}, 42)
	require.Error(t, err)
	require.Len(t, inv.calls, 1, "a user link must not reach Telegram")
}

func TestParseLink(t *testing.T) {
	for link, want := range map[string]struct {
		name    string
		channel int64
		msg     int
	}{
		"https://t.me/news/12":            {"news", 0, 12},
		"https://t.me/s/news/12":          {"news", 0, 12},
		"https://t.me/news/3/12?single":   {"news", 0, 12},
		"https://t.me/c/1234567890/12":    {"", 1234567890, 12},
		"https://t.me/c/1234567890/3/12/": {"", 1234567890, 12},
	} {
		name, channel, msg, err := parseLink(link)
		if err != nil || name != want.name || channel != want.channel || msg != want.msg {
			t.Errorf("parseLink(%q) = %q, %d, %d, %v", link, name, channel, msg, err)
		}
	}
	for _, link := range []string{"https://t.me/", "https://t.me/news", "https://t.me/c/12", "https://t.me/c/x/12", "https://t.me/news/x"} {
		if _, _, _, err := parseLink(link); err == nil {
			t.Errorf("parseLink(%q) should fail", link)
		}
	}
}
