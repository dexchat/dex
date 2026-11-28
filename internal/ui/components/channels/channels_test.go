package channels

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/dexchat/dex/internal/config"
	"github.com/dexchat/dex/internal/ui/styles/themes"
)

func TestMouseWheelScrollsListWithoutChangingSelection(t *testing.T) {
	m := newScrollableChannelsModel()
	beforeSelection := m.Selected()

	var cmd tea.Cmd
	m, cmd = m.Update(tea.MouseWheelMsg{
		Button: tea.MouseWheelDown,
	})
	if cmd != nil {
		_ = cmd()
	}

	if m.viewport.YOffset() == 0 {
		t.Fatal("expected mouse wheel down to scroll the channels list")
	}

	afterSelection := m.Selected()
	if afterSelection != beforeSelection {
		t.Fatalf("expected scrolling not to change selected channel, before=%+v after=%+v", beforeSelection, afterSelection)
	}
}

func TestUpdateIgnoresUnrelatedMessages(t *testing.T) {
	m := newScrollableChannelsModel()
	beforeContent := m.viewport.GetContent()
	beforeOffset := m.viewport.YOffset()
	beforeSelection := m.Selected()

	updated, cmd := m.Update(struct{}{})

	if cmd != nil {
		t.Fatal("unrelated message returned a command")
	}
	if got := updated.viewport.GetContent(); got != beforeContent {
		t.Fatal("unrelated message changed rendered content")
	}
	if got := updated.viewport.YOffset(); got != beforeOffset {
		t.Fatalf("unrelated message changed viewport offset to %d, want %d", got, beforeOffset)
	}
	if got := updated.Selected(); got != beforeSelection {
		t.Fatalf("unrelated message changed selection to %#v, want %#v", got, beforeSelection)
	}
}

func TestMoveDownUpdatesRenderedSelection(t *testing.T) {
	m := newScrollableChannelsModel()
	before := m.viewport.GetContent()

	m = m.MoveDown()

	if got := m.viewport.GetContent(); got == before {
		t.Fatal("MoveDown did not update the rendered selection")
	}
}

func TestChannelRowsRenderFullViewportWidth(t *testing.T) {
	m := newScrollableChannelsModel()

	for _, line := range strings.Split(m.viewport.GetContent(), "\n") {
		if line == "" {
			continue
		}
		if got, want := lipgloss.Width(line), m.viewport.Width(); got != want {
			t.Fatalf("expected channel row width %d, got %d for %q", want, got, line)
		}
	}
}

func TestChannelListKeepsOneRowBottomPadding(t *testing.T) {
	m := newScrollableChannelsModel()

	if got, want := m.viewport.VisibleLineCount(), m.viewport.Height()-1; got != want {
		t.Fatalf("expected channel viewport to reserve one bottom padding row, visible lines=%d want=%d", got, want)
	}
}

func TestChannelPaneRendersRequestedHeight(t *testing.T) {
	m := newScrollableChannelsModel()

	lines := strings.Split(m.View(25, 10), "\n")
	if got, want := len(lines), 10; got != want {
		t.Fatalf("expected rendered channel pane height %d, got %d", want, got)
	}
}

func TestRemoveBufferSelectsNeighborWithinServer(t *testing.T) {
	tests := []struct {
		name    string
		servers []*config.Server
		server  string
		remove  string
		want    ChannelSelectionMsg
	}{
		{
			name:    "next buffer",
			servers: []*config.Server{{Name: "libera", Channels: []string{"#go", "#random", "#rust"}}},
			server:  "libera",
			remove:  "#random",
			want:    ChannelSelectionMsg{Server: "libera", Channel: "#rust"},
		},
		{
			name:    "previous buffer when last",
			servers: []*config.Server{{Name: "libera", Channels: []string{"#go", "#random"}}},
			server:  "libera",
			remove:  "#random",
			want:    ChannelSelectionMsg{Server: "libera", Channel: "#go"},
		},
		{
			name:    "server when only buffer",
			servers: []*config.Server{{Name: "libera", Channels: []string{"#go"}}},
			server:  "libera",
			remove:  "#go",
			want:    ChannelSelectionMsg{Server: "libera"},
		},
		{
			name: "stays within server",
			servers: []*config.Server{
				{Name: "libera", Channels: []string{"#go", "#random"}},
				{Name: "oftc", Channels: []string{"#debian"}},
			},
			server: "libera",
			remove: "#random",
			want:   ChannelSelectionMsg{Server: "libera", Channel: "#go"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := New(themes.AyuDark(), tt.servers)
			m, _ = m.Select(tt.server, tt.remove)

			m, _ = m.Update(RemoveBufferMsg{
				Server:       tt.server,
				Buffer:       tt.remove,
				SelectServer: true,
			})

			if got := m.Selected(); got != tt.want {
				t.Fatalf("Selected() = %#v, want %#v", got, tt.want)
			}
			if view := m.View(25, 10); strings.Contains(view, tt.remove) {
				t.Fatalf("removed buffer is still visible:\n%s", view)
			}
		})
	}
}

func TestSelectMovesCursorAndScrollsItIntoView(t *testing.T) {
	m := newScrollableChannelsModel()

	var found bool
	m, found = m.Select("libera", "#channel-29")
	if !found {
		t.Fatal("expected channel to be found")
	}
	if got, want := m.Selected(), (ChannelSelectionMsg{Server: "libera", Channel: "#channel-29"}); got != want {
		t.Fatalf("Selected() = %#v, want %#v", got, want)
	}
	if m.viewport.YOffset() == 0 {
		t.Fatal("expected viewport to follow the selected channel")
	}
}

func TestMoveUpWrapsToLastBufferAndScrollsItIntoView(t *testing.T) {
	m := newScrollableChannelsModel()

	m = m.MoveUp()

	if got, want := m.Selected(), (ChannelSelectionMsg{Server: "libera", Channel: "#channel-29"}); got != want {
		t.Fatalf("Selected() = %#v, want %#v", got, want)
	}
	if m.viewport.YOffset() == 0 {
		t.Fatal("expected viewport to follow the cursor to the last channel")
	}
}

func TestMoveDownWrapsToFirstBufferAndScrollsItIntoView(t *testing.T) {
	m := newScrollableChannelsModel()
	m = m.MoveUp()

	m = m.MoveDown()

	if got, want := m.Selected(), (ChannelSelectionMsg{Server: "libera"}); got != want {
		t.Fatalf("Selected() = %#v, want %#v", got, want)
	}
	if got := m.viewport.YOffset(); got != 0 {
		t.Fatalf("expected viewport to follow the cursor back to the first buffer, offset=%d", got)
	}
}

func TestActivityUpdateRendersUnreadBadge(t *testing.T) {
	m := newScrollableChannelsModel()

	m, _ = m.Update(ActivityUpdateMsg{
		Server:      "libera",
		Buffer:      "#channel-00",
		UnreadCount: 3,
	})

	content := m.viewport.GetContent()
	if !strings.Contains(content, "3") {
		t.Fatalf("expected unread badge count in channel list, got:\n%s", content)
	}
	if !strings.Contains(content, "#channel-00") {
		t.Fatalf("expected channel name to remain visible, got:\n%s", content)
	}
}

func TestActivityUpdateRendersMentionBadgeBeforeUnread(t *testing.T) {
	m := newScrollableChannelsModel()

	m, _ = m.Update(ActivityUpdateMsg{
		Server:       "libera",
		Buffer:       "#channel-00",
		UnreadCount:  7,
		MentionCount: 2,
	})

	content := m.viewport.GetContent()
	if !strings.Contains(content, "@2") {
		t.Fatalf("expected mention badge to render, got:\n%s", content)
	}
}

func TestActivityUpdateRendersNotificationAsNumericBadge(t *testing.T) {
	m := newScrollableChannelsModel()

	m, _ = m.Update(ActivityUpdateMsg{
		Server:            "libera",
		Buffer:            "#channel-00",
		UnreadCount:       4,
		NotificationCount: 2,
	})

	badge := m.renderActivityBadge(m.nodes[1])
	if got := lipgloss.NewStyle().Render(badge); !strings.Contains(got, "2") {
		t.Fatalf("expected notification count in badge, got %q", got)
	}
	if strings.Contains(badge, "!") || strings.Contains(badge, "@") {
		t.Fatalf("notification badge should not use a prefix, got %q", badge)
	}
}

func TestNotificationNoticeReplacesFooter(t *testing.T) {
	m := newScrollableChannelsModel().ShowNotificationNotice("libera", "#channel-00", "alice")

	view := m.View(25, 10)
	if !strings.Contains(view, "libera/#channel-00") {
		t.Fatalf("expected notification source in footer, got:\n%s", view)
	}

	m = m.ClearNotificationNotice()
	if view := m.View(25, 10); strings.Contains(view, "libera/#channel-00") {
		t.Fatalf("expected notification footer to clear, got:\n%s", view)
	}
}

func TestOpeningNotificationSourceClearsItsNoticeOnly(t *testing.T) {
	m := newScrollableChannelsModel().ShowNotificationNotice("libera", "#channel-00", "alice")

	m = m.ClearNotificationNoticeFor("libera", "#channel-01")
	if view := m.View(25, 10); !strings.Contains(view, "libera/#channel-00") {
		t.Fatal("opening another channel cleared the notification notice")
	}

	m = m.ClearNotificationNoticeFor("LIBERA", "#CHANNEL-00")
	if view := m.View(25, 10); strings.Contains(view, "libera/#channel-00") {
		t.Fatal("opening the notification source did not clear its notice")
	}
}

func TestNotificationPulseIsBoundedAndIgnoresOlderGenerations(t *testing.T) {
	m := newScrollableChannelsModel()
	m, _ = m.Update(ActivityUpdateMsg{
		Server:       "libera",
		Buffer:       "#channel-00",
		UnreadCount:  1,
		MentionCount: 1,
	})
	strongView := m.viewport.GetContent()

	var cmd tea.Cmd
	m, cmd = m.StartNotificationPulse("libera", "#channel-00")
	if cmd == nil {
		t.Fatal("expected notification pulse to schedule a tick")
	}
	node := m.nodes[1]
	if !node.notificationPulseDimmed {
		t.Fatal("expected notification pulse to begin in its dimmed phase")
	}
	if dimmedView := m.viewport.GetContent(); dimmedView == strongView {
		t.Fatal("expected a mention pulse to change the rendered channel name")
	}

	m, _ = m.Update(notificationPulseTickMsg{
		server:     "libera",
		buffer:     "#channel-00",
		generation: node.notificationPulseGeneration - 1,
		remaining:  1,
	})
	if !m.nodes[1].notificationPulseDimmed {
		t.Fatal("an older pulse generation changed the current animation")
	}

	m, cmd = m.Update(notificationPulseTickMsg{
		server:     "libera",
		buffer:     "#channel-00",
		generation: node.notificationPulseGeneration,
		remaining:  1,
	})
	if cmd != nil {
		t.Fatal("expected the last pulse tick not to schedule another tick")
	}
	if m.nodes[1].notificationPulseDimmed {
		t.Fatal("expected notification pulse to finish in its persistent strong state")
	}
	if finalView := m.viewport.GetContent(); finalView != strongView {
		t.Fatal("expected mention pulse to restore its persistent mention style")
	}
}

func TestActivityBadgeCapsLargeCounts(t *testing.T) {
	m := newScrollableChannelsModel()

	m, _ = m.Update(ActivityUpdateMsg{
		Server:       "libera",
		Buffer:       "#channel-00",
		UnreadCount:  120,
		MentionCount: 120,
	})

	content := m.viewport.GetContent()
	if !strings.Contains(content, "@99+") {
		t.Fatalf("expected capped mention badge, got:\n%s", content)
	}
}

func newScrollableChannelsModel() Model {
	theme := themes.RosePine()
	var channelNames []string
	for i := 0; i < 30; i++ {
		channelNames = append(channelNames, fmt.Sprintf("#channel-%02d", i))
	}

	m := New(theme, []*config.Server{
		{
			Name:     "libera",
			Channels: channelNames,
		},
	})
	return m.SetSize(25, 10)
}

func TestNoneThemeSelectionReversesTerminalColors(t *testing.T) {
	m := New(themes.None(), []*config.Server{{Name: "libera", Channels: []string{"#go"}}})
	m = m.SetSize(30, 10)

	reverse := regexp.MustCompile(`\x1b\[(?:\d+;)*7[;m]`)
	if view := m.View(30, 10); !reverse.MatchString(view) {
		t.Fatalf("expected selected row to use reverse video, got %q", view)
	}
}

func sidebarNames(m Model) []string {
	names := make([]string, 0, len(m.nodes))
	for _, n := range m.nodes {
		names = append(names, n.name)
	}
	return names
}

func TestNewBufferOrderDoesNotDependOnCreationOrder(t *testing.T) {
	servers := []*config.Server{
		{Name: "libera", Channels: []string{"#go", "#Dex"}},
		{Name: "oftc", Channels: []string{"#debian"}},
	}
	want := []string{
		"libera", "#alpha", "#Dex", "#go", "#zeta", "alice", "Bob",
		"oftc", "#debian", "carol",
	}

	orders := [][]NewBufferMsg{
		{
			{Server: "libera", Buffer: "Bob"},
			{Server: "oftc", Buffer: "carol"},
			{Server: "libera", Buffer: "#zeta", IsChannel: true},
			{Server: "libera", Buffer: "alice"},
			{Server: "libera", Buffer: "#alpha", IsChannel: true},
		},
		{
			{Server: "libera", Buffer: "#alpha", IsChannel: true},
			{Server: "libera", Buffer: "alice"},
			{Server: "libera", Buffer: "#zeta", IsChannel: true},
			{Server: "oftc", Buffer: "carol"},
			{Server: "libera", Buffer: "Bob"},
		},
	}
	for i, msgs := range orders {
		m := New(themes.None(), servers)
		for _, msg := range msgs {
			m, _ = m.Update(msg)
		}
		if got := sidebarNames(m); strings.Join(got, ",") != strings.Join(want, ",") {
			t.Fatalf("order %d: got %v, want %v", i, got, want)
		}
	}
}

func TestNewBufferKeepsCursorOnSelectedEntry(t *testing.T) {
	servers := []*config.Server{
		{Name: "libera", Channels: []string{"#go"}},
		{Name: "oftc", Channels: []string{"#debian"}},
	}
	m := New(themes.None(), servers)
	m, ok := m.Select("oftc", "#debian")
	if !ok {
		t.Fatal("expected #debian to be selectable")
	}

	m, _ = m.Update(NewBufferMsg{Server: "libera", Buffer: "#alpha", IsChannel: true})

	want := ChannelSelectionMsg{Server: "oftc", Channel: "#debian"}
	if got := m.Selected(); got != want {
		t.Fatalf("selection moved to %+v, want %+v", got, want)
	}
}
