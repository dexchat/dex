package channels

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/dexchat/dex/internal/config"
	"github.com/dexchat/dex/internal/ui/styles"
)

const (
	// left (1) + right (1) borders
	channelsVerticalBordersSize = 2
	bottomPaddingHeight         = 1
	notificationPulseInterval   = 220 * time.Millisecond
	notificationPulseTicks      = 5
)

type notificationPulseTickMsg struct {
	server     string
	buffer     string
	generation uint64
	remaining  int
}

type ChannelSelectionMsg struct {
	Channel string
	Server  string
}

type ChannelNameUpdateMsg struct {
	Server        string
	CanonicalName string
}

type ActivityUpdateMsg struct {
	Server            string
	Buffer            string
	UnreadCount       int
	NotificationCount int
	MentionCount      int
}

// NewBufferMsg notifies this component to add a new buffer to the tree.
// IsChannel tells channels apart from direct messages, which are listed after
// them.
type NewBufferMsg struct {
	Server    string
	Buffer    string
	IsChannel bool
}

// RemoveBufferMsg removes a buffer entry from the sidebar. SelectServer
// moves the cursor to the entry below the removed one when it belongs to the
// same server, otherwise to the entry above it, which is either another
// buffer of that server or the server itself.
type RemoveBufferMsg struct {
	Server       string
	Buffer       string
	SelectServer bool
}

type node struct {
	name                        string
	isServer                    bool
	isChannel                   bool
	parent                      string
	mentionCount                int
	notificationCount           int
	notificationPulseDimmed     bool
	notificationPulseGeneration uint64
	unreadCount                 int
}

type Model struct {
	nodes    []node
	cursor   int
	selected string
	viewport viewport.Model

	theme styles.Theme

	servers            []*config.Server
	notificationNotice string
	notificationServer string
	notificationBuffer string
}

func New(theme styles.Theme, servers []*config.Server) Model {
	var items []node

	for _, server := range servers {
		items = append(items, node{
			name:     server.Name,
			isServer: true,
		})

		// The configuration lists only channels.
		start := len(items)
		for _, channel := range server.Channels {
			items = append(items, node{
				name:      channel,
				isServer:  false,
				isChannel: true,
				parent:    server.Name,
			})
		}
		slices.SortFunc(items[start:], compareBufferNodes)
	}

	vp := viewport.New(
		viewport.WithWidth(0),
		viewport.WithHeight(0),
	)
	vp.Style = lipgloss.NewStyle().
		Background(theme.Colors.Base.Background).
		PaddingBottom(bottomPaddingHeight)

	return Model{
		cursor:   0,
		selected: "",
		nodes:    items,
		viewport: vp,
		theme:    theme,
		servers:  servers,
	}
}

// SetTheme switches the sidebar to theme. The list is re-rendered by the
// next SetSize.
func (m Model) SetTheme(theme styles.Theme) Model {
	m.theme = theme
	m.viewport.Style = m.viewport.Style.Background(theme.Colors.Base.Background)
	return m
}

func (m Model) Init() tea.Cmd {
	return nil
}

func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case ChannelNameUpdateMsg:
		for i, n := range m.nodes {
			if !n.isServer && n.parent == msg.Server && strings.EqualFold(n.name, msg.CanonicalName) {
				m.nodes[i].name = msg.CanonicalName
				break
			}
		}
		return m.updateContent(), nil
	case ActivityUpdateMsg:
		for i, n := range m.nodes {
			if !n.isServer && strings.EqualFold(n.parent, msg.Server) && strings.EqualFold(n.name, msg.Buffer) {
				m.nodes[i].unreadCount = msg.UnreadCount
				m.nodes[i].notificationCount = msg.NotificationCount
				m.nodes[i].mentionCount = msg.MentionCount
				break
			}
		}
		return m.updateContent(), nil
	case notificationPulseTickMsg:
		for i, n := range m.nodes {
			if n.isServer || !strings.EqualFold(n.parent, msg.server) || !strings.EqualFold(n.name, msg.buffer) {
				continue
			}
			if n.notificationPulseGeneration != msg.generation {
				break
			}
			m.nodes[i].notificationPulseDimmed = !n.notificationPulseDimmed
			if msg.remaining > 1 {
				return m.updateContent(), notificationPulseCmd(notificationPulseTickMsg{
					server:     msg.server,
					buffer:     msg.buffer,
					generation: msg.generation,
					remaining:  msg.remaining - 1,
				})
			}
			m.nodes[i].notificationPulseDimmed = false
			break
		}
		return m.updateContent(), nil
	case NewBufferMsg:
		newNode := node{
			name:      msg.Buffer,
			isServer:  false,
			isChannel: msg.IsChannel,
			parent:    msg.Server,
		}
		insertIdx := m.bufferInsertIndex(msg.Server, newNode)
		m.nodes = slices.Insert(m.nodes, insertIdx, newNode)
		// Keep the cursor on the entry it pointed at before the insertion.
		if len(m.nodes) > 1 && insertIdx <= m.cursor {
			m.cursor++
		}
		return m.updateContent(), nil
	case RemoveBufferMsg:
		removeIdx := -1
		for i, existingNode := range m.nodes {
			if !existingNode.isServer && strings.EqualFold(existingNode.parent, msg.Server) && strings.EqualFold(existingNode.name, msg.Buffer) {
				removeIdx = i
				break
			}
		}
		if removeIdx < 0 {
			return m.updateContent(), nil
		}
		m.nodes = append(m.nodes[:removeIdx], m.nodes[removeIdx+1:]...)
		switch {
		case msg.SelectServer:
			m.cursor = removeIdx - 1
			if removeIdx < len(m.nodes) {
				if next := m.nodes[removeIdx]; !next.isServer && strings.EqualFold(next.parent, msg.Server) {
					m.cursor = removeIdx
				}
			}
		case m.cursor > removeIdx:
			m.cursor--
		case m.cursor >= len(m.nodes):
			m.cursor = len(m.nodes) - 1
		}
		return m.updateContent(), nil
	case tea.MouseWheelMsg:
		var cmd tea.Cmd
		m.viewport, cmd = m.viewport.Update(msg)
		return m, cmd
	default:
		return m, nil
	}
}

// bufferInsertIndex returns the position of a new buffer inside its server's
// group, so the sidebar order depends only on which buffers exist and not on
// the order in which they were created. A buffer for an unknown server goes to
// the end of the list.
func (m Model) bufferInsertIndex(server string, buffer node) int {
	serverIdx := slices.IndexFunc(m.nodes, func(n node) bool {
		return n.isServer && n.name == server
	})
	if serverIdx < 0 {
		return len(m.nodes)
	}
	for i := serverIdx + 1; i < len(m.nodes); i++ {
		if m.nodes[i].isServer || compareBufferNodes(buffer, m.nodes[i]) < 0 {
			return i
		}
	}
	return len(m.nodes)
}

// compareBufferNodes orders channels before direct messages, then names
// case-insensitively, as IRC treats them. The exact spelling breaks ties so
// the order stays deterministic.
func compareBufferNodes(a, b node) int {
	if a.isChannel != b.isChannel {
		if a.isChannel {
			return -1
		}
		return 1
	}
	return cmp.Or(
		strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name)),
		strings.Compare(a.name, b.name),
	)
}

func (m Model) SetSize(width, height int) Model {
	contentWidth := width - channelsVerticalBordersSize
	if contentWidth < 0 {
		contentWidth = 0
	}

	helpView := renderFooter(contentWidth, m.notificationNotice, m.theme)
	helpHeight := lipgloss.Height(helpView)
	listHeight := height - m.theme.Styles.Sidebar.GetVerticalFrameSize() - helpHeight
	if listHeight < 0 {
		listHeight = 0
	}

	m.viewport.SetWidth(contentWidth)
	m.viewport.SetHeight(listHeight)
	return m.updateContent()
}

func (m Model) updateContent() Model {
	var lines []string
	lastServerName := ""

	for i, node := range m.nodes {
		if node.isServer && lastServerName != "" {
			lines = append(lines, "")
		}

		if node.isServer {
			lastServerName = node.name
		}

		var itemStyle = m.theme.Styles.App

		if node.isServer {
			itemStyle = m.theme.Styles.ServerItem
		} else if node.mentionCount > 0 {
			itemStyle = m.theme.Styles.MentionedItem
		} else if node.notificationCount > 0 {
			itemStyle = m.theme.Styles.NotifiedItem
		} else if node.unreadCount > 0 {
			itemStyle = m.theme.Styles.UnreadItem
		}
		if !node.isServer && node.notificationPulseDimmed {
			itemStyle = itemStyle.Foreground(m.theme.Colors.Base.Dimmed)
		}

		if i == m.cursor {
			// Without a selection color, swap the terminal's own colors so
			// the selection stays readable with any palette.
			if _, ok := m.theme.Colors.Sidebar.Selection.(lipgloss.NoColor); ok {
				itemStyle = itemStyle.Reverse(true)
			} else {
				itemStyle = itemStyle.Background(m.theme.Colors.Sidebar.Selection)
			}
		}

		itemStyle = itemStyle.Width(m.viewport.Width())

		if node.isServer {
			lines = append(lines, itemStyle.Render(node.name))
		} else {
			lines = append(lines, itemStyle.Render(m.renderChannelRow(node, m.viewport.Width())))
		}
	}

	m.viewport.SetContent(strings.Join(lines, "\n"))
	return m
}

func (m Model) renderChannelRow(node node, width int) string {
	label := "  " + node.name
	badge := m.renderActivityBadge(node)
	if badge == "" {
		return label
	}

	available := width - lipgloss.Width(badge)
	if available < 0 {
		available = 0
	}

	label = truncateWidth(label, available)
	spacing := available - lipgloss.Width(label)
	if spacing < 0 {
		spacing = 0
	}

	return label + strings.Repeat(" ", spacing) + badge
}

func (m Model) renderActivityBadge(node node) string {
	switch {
	case node.mentionCount > 0:
		return m.activityBadge("@"+formatActivityCount(node.mentionCount), m.theme.Styles.MentionedItem)
	case node.notificationCount > 0:
		return m.notificationBadge(formatActivityCount(node.notificationCount))
	case node.unreadCount > 0:
		return m.activityBadge(formatActivityCount(node.unreadCount), m.theme.Styles.UnreadItem)
	default:
		return ""
	}
}

func (m Model) notificationBadge(text string) string {
	return lipgloss.NewStyle().
		Foreground(m.theme.Colors.Base.OnAccent).
		Background(m.theme.Colors.Sidebar.Notification).
		Bold(true).
		PaddingLeft(1).
		PaddingRight(1).
		Render(text)
}

func (m Model) ShowNotificationNotice(server, buffer, sender string) Model {
	m.notificationNotice = server + "/" + buffer + " · " + sender
	m.notificationServer = server
	m.notificationBuffer = buffer
	return m
}

func (m Model) ClearNotificationNotice() Model {
	m.notificationNotice = ""
	m.notificationServer = ""
	m.notificationBuffer = ""
	return m
}

func (m Model) ClearNotificationNoticeFor(server, buffer string) Model {
	if strings.EqualFold(m.notificationServer, server) && strings.EqualFold(m.notificationBuffer, buffer) {
		return m.ClearNotificationNotice()
	}
	return m
}

func (m Model) StartNotificationPulse(server, buffer string) (Model, tea.Cmd) {
	for i, node := range m.nodes {
		if node.isServer || !strings.EqualFold(node.parent, server) || !strings.EqualFold(node.name, buffer) {
			continue
		}
		m.nodes[i].notificationPulseGeneration++
		m.nodes[i].notificationPulseDimmed = true
		generation := m.nodes[i].notificationPulseGeneration
		return m.updateContent(), notificationPulseCmd(notificationPulseTickMsg{
			server:     server,
			buffer:     buffer,
			generation: generation,
			remaining:  notificationPulseTicks,
		})
	}
	return m, nil
}

func notificationPulseCmd(msg notificationPulseTickMsg) tea.Cmd {
	return tea.Tick(notificationPulseInterval, func(_ time.Time) tea.Msg {
		return msg
	})
}

func (m Model) activityBadge(text string, style lipgloss.Style) string {
	return style.
		Background(m.theme.Colors.Base.Surface).
		PaddingLeft(1).
		PaddingRight(1).
		Render(text)
}

func formatActivityCount(count int) string {
	if count > 99 {
		return "99+"
	}
	return fmt.Sprintf("%d", count)
}

func truncateWidth(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= width {
		return s
	}

	var out strings.Builder
	for _, r := range s {
		next := out.String() + string(r)
		if lipgloss.Width(next) > width {
			break
		}
		out.WriteRune(r)
	}
	return out.String()
}

func (m Model) View(width, height int) string {
	contentWidth := width - channelsVerticalBordersSize
	if contentWidth < 0 {
		contentWidth = 0
	}

	helpView := renderFooter(contentWidth, m.notificationNotice, m.theme)
	helpHeight := lipgloss.Height(helpView)
	listHeight := height - m.theme.Styles.Sidebar.GetVerticalFrameSize() - helpHeight
	if listHeight < 0 {
		listHeight = 0
	}

	if m.viewport.Width() != contentWidth || m.viewport.Height() != listHeight {
		m = m.SetSize(width, height)
	}

	body := lipgloss.JoinVertical(
		lipgloss.Left,
		m.viewport.View(),
		helpView,
	)

	return m.theme.Styles.Sidebar.
		BorderStyle(styles.RightDividerBorder()).
		BorderRightForeground(m.theme.Colors.Base.Divider).
		Height(height).
		Render(body)
}

// MoveUp moves the cursor up to the previous channel
func (m Model) MoveUp() Model {
	if len(m.nodes) == 0 {
		return m
	}

	if m.cursor > 0 {
		m.cursor--
	} else {
		m.cursor = len(m.nodes) - 1
	}

	if m.cursor < len(m.nodes) {
		currentItem := m.nodes[m.cursor]
		if !currentItem.isServer {
			m.selected = currentItem.parent + ":" + currentItem.name
		}
	}
	return m.ensureCursorVisible().updateContent()
}

// MoveDown moves the cursor down to the next channel
func (m Model) MoveDown() Model {
	if len(m.nodes) == 0 {
		return m
	}

	if m.cursor < len(m.nodes)-1 {
		m.cursor++
	} else {
		m.cursor = 0
	}

	if m.cursor < len(m.nodes) {
		currentItem := m.nodes[m.cursor]
		if !currentItem.isServer {
			m.selected = currentItem.parent + ":" + currentItem.name
		}
	}
	return m.ensureCursorVisible().updateContent()
}

func (m Model) Selected() ChannelSelectionMsg {
	if len(m.nodes) == 0 {
		return ChannelSelectionMsg{}
	}
	currentItem := m.nodes[m.cursor]
	if currentItem.isServer {
		return ChannelSelectionMsg{
			Server: currentItem.name,
		}
	}
	return ChannelSelectionMsg{
		Channel: currentItem.name,
		Server:  currentItem.parent,
	}
}

func (m Model) Select(server, channel string) (Model, bool) {
	for i, item := range m.nodes {
		if strings.EqualFold(item.parent, server) && strings.EqualFold(item.name, channel) {
			m.cursor = i
			m.selected = item.parent + ":" + item.name
			return m.ensureCursorVisible().updateContent(), true
		}
	}
	return m, false
}

func (m Model) renderedLine(nodeIndex int) int {
	line := nodeIndex
	seenServer := false
	for i := 0; i <= nodeIndex && i < len(m.nodes); i++ {
		if !m.nodes[i].isServer {
			continue
		}
		if seenServer {
			line++
		}
		seenServer = true
	}
	return line
}

func (m Model) ensureCursorVisible() Model {
	m.viewport.EnsureVisible(m.renderedLine(m.cursor), 0, 0)
	return m
}
