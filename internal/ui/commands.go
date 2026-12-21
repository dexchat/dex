package ui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/dexchat/dex/internal/commands"
	"github.com/dexchat/dex/internal/irc"
	"github.com/dexchat/dex/internal/ui/components/chat"
)

func (m *Model) handleCommand(buffer *Buffer, command commands.Command) tea.Cmd {
	switch command.Name {
	case "away", "back":
		return m.handleAwayCommand(buffer, command)
	case "help":
		m.showHelp()
	case "invite":
		return m.handleInviteCommand(buffer, command.Args)
	case "join":
		return m.handleJoinCommand(buffer, command.Args)
	case "kick":
		return m.handleKickCommand(buffer, command.Args)
	case "leave":
		return m.handleLeaveCommand(buffer, command.Args)
	case "part":
		return m.handleLeaveCommand(buffer, command.Args)
	case "close":
		return m.handleCloseCommand(buffer, command.Args)
	case "list":
		return m.handleListCommand(buffer, command.Args)
	case "me":
		return m.handleMeCommand(buffer, command.Args)
	case "msg":
		return m.handleMsgCommand(buffer, command.Args)
	case "query":
		return m.handleQueryCommand(buffer, command.Args)
	case "notice":
		return m.handleNoticeCommand(buffer, command.Args)
	case "mode":
		return m.handleModeCommand(buffer, command.Args)
	case "quit":
		return m.handleQuitCommand(buffer, command.Args)
	case "nick":
		return m.handleNickCommand(buffer, command.Args)
	case "op":
		return m.handleMemberModeCommand(buffer, command, "+o")
	case "deop":
		return m.handleMemberModeCommand(buffer, command, "-o")
	case "ban":
		return m.handleBanCommand(buffer, command, "+b")
	case "unban":
		return m.handleBanCommand(buffer, command, "-b")
	case "voice":
		return m.handleMemberModeCommand(buffer, command, "+v")
	case "devoice":
		return m.handleMemberModeCommand(buffer, command, "-v")
	case "topic":
		return m.handleTopicCommand(buffer, command.Args)
	case "whois":
		return m.handleWhoisCommand(buffer, command.Args)
	default:
		m.addCommandError(buffer, "unknown command: /"+command.Name)
	}
	return nil
}

func (m *Model) handleJoinCommand(buffer *Buffer, args []string) tea.Cmd {
	if len(args) < 1 || len(args) > 2 {
		m.addCommandError(buffer, "usage: /join <channel> [key]")
		return nil
	}

	key := ""
	if len(args) == 2 {
		key = args[1]
	}
	manager := m.ircClientManager
	if manager == nil {
		return nil
	}
	server, channel := buffer.Server, args[0]
	return ircCommand(buffer, func() error {
		return manager.Join(server, channel, key)
	})
}

func (m *Model) handleLeaveCommand(buffer *Buffer, args []string) tea.Cmd {
	manager := m.ircClientManager
	if manager == nil {
		return nil
	}
	server, channel := buffer.Server, buffer.Buffer
	reason := strings.Join(args, " ")
	return ircCommand(buffer, func() error {
		return manager.Part(server, channel, reason)
	})
}

func (m *Model) handleCloseCommand(buffer *Buffer, args []string) tea.Cmd {
	if len(args) != 0 {
		m.addCommandError(buffer, "usage: /close")
		return nil
	}
	if buffer.Buffer == "" || irc.IsChannel(buffer.Buffer) {
		m.addCommandError(buffer, "error: /close is only available in a private message")
		return nil
	}

	return m.removeBuffer(buffer, true)
}

func (m *Model) handleListCommand(buffer *Buffer, args []string) tea.Cmd {
	if len(args) > 1 {
		m.addCommandError(buffer, "usage: /list [channel]")
		return nil
	}

	channel := ""
	if len(args) == 1 {
		channel = args[0]
	}
	manager := m.ircClientManager
	if manager == nil {
		return nil
	}
	server := buffer.Server
	return ircCommand(buffer, func() error {
		return manager.List(server, channel)
	})
}

func (m *Model) handleMsgCommand(buffer *Buffer, args []string) tea.Cmd {
	if len(args) < 2 {
		m.addCommandError(buffer, "usage: /msg <user> <message>")
		return nil
	}

	target := args[0]
	message := strings.Join(args[1:], " ")
	privateBuffer, selectCmd := m.openPrivateBuffer(buffer.Server, target)
	if privateBuffer == nil {
		return nil
	}

	now := time.Now()
	privateBuffer.Chat.AddMessage(chat.Message{
		Timestamp: now,
		Username:  privateBuffer.Chat.Nickname(),
		Text:      message,
	})
	return tea.Batch(selectCmd, m.sendMessageCmd(privateBuffer, message))
}

func (m *Model) handleAwayCommand(buffer *Buffer, command commands.Command) tea.Cmd {
	reason := strings.Join(command.Args, " ")
	if command.Name == "back" {
		if len(command.Args) != 0 {
			m.addCommandError(buffer, "usage: /back")
			return nil
		}
	} else if reason == "" {
		reason = "Away"
	}

	manager := m.ircClientManager
	if manager == nil {
		return nil
	}
	server := buffer.Server
	return ircCommand(buffer, func() error {
		return manager.Away(server, reason)
	})
}

func (m *Model) handleQueryCommand(buffer *Buffer, args []string) tea.Cmd {
	if len(args) != 1 || irc.IsChannel(args[0]) || strings.ContainsAny(args[0], ",:@!\x00") {
		m.addCommandError(buffer, "usage: /query <nick>")
		return nil
	}

	_, cmd := m.openPrivateBuffer(buffer.Server, args[0])
	return cmd
}

func (m *Model) openPrivateBuffer(server, nick string) (*Buffer, tea.Cmd) {
	buffer := m.getOrCreateBuffer(server, nick)
	if buffer == nil {
		return nil, nil
	}

	if m.directMessages.Add(server, nick) {
		m.directMessagesDirty = true
	}
	var cmds []tea.Cmd
	m.selectBuffer(server, nick, &cmds)
	return buffer, tea.Batch(cmds...)
}

func (m *Model) handleMeCommand(buffer *Buffer, args []string) tea.Cmd {
	if len(args) == 0 {
		m.addCommandError(buffer, "usage: /me <action>")
		return nil
	}
	if !buffer.isValid() {
		m.addCommandError(buffer, "error: /me is only available in a channel or private message")
		return nil
	}

	action := strings.Join(args, " ")
	buffer.Chat.AddMessage(chat.Message{
		Timestamp: time.Now(),
		Username:  buffer.Chat.Nickname(),
		Text:      action,
		Action:    true,
	})

	manager := m.ircClientManager
	if manager == nil {
		return nil
	}
	// Persist the server echo with its authoritative timestamp and message ID.
	server, target := buffer.Server, buffer.Buffer
	return ircCommand(buffer, func() error {
		return manager.SendAction(server, target, action)
	})
}

// handleWhoisCommand sends WHOIS for the given nickname or, in a private
// message, for its peer. The replies are shown in the server buffer.
func (m *Model) handleWhoisCommand(buffer *Buffer, args []string) tea.Cmd {
	var nick string
	switch {
	case len(args) == 1:
		nick = args[0]
	case len(args) == 0 && buffer.isValid() && !irc.IsChannel(buffer.Buffer):
		nick = buffer.Buffer
	default:
		m.addCommandError(buffer, "usage: /whois <nick>")
		return nil
	}

	manager := m.ircClientManager
	if manager == nil {
		return nil
	}
	server := buffer.Server
	return ircCommand(buffer, func() error {
		return manager.Whois(server, nick)
	})
}

// handleNickCommand requests a new nickname. The UI keeps the current one
// until the server confirms the change with a NICK event.
func (m *Model) handleNickCommand(buffer *Buffer, args []string) tea.Cmd {
	if len(args) != 1 {
		m.addCommandError(buffer, "usage: /nick <nickname>")
		return nil
	}

	manager := m.ircClientManager
	if manager == nil {
		return nil
	}
	server, nick := buffer.Server, args[0]
	return ircCommand(buffer, func() error {
		return manager.Nick(server, nick)
	})
}

func (m *Model) handleInviteCommand(buffer *Buffer, args []string) tea.Cmd {
	if !buffer.isValid() || !irc.IsChannel(buffer.Buffer) {
		m.addCommandError(buffer, "error: /invite is only available in a channel")
		return nil
	}
	if len(args) != 1 {
		m.addCommandError(buffer, "usage: /invite <nick>")
		return nil
	}

	manager := m.ircClientManager
	if manager == nil {
		return nil
	}
	server, channel, nick := buffer.Server, buffer.Buffer, args[0]
	return ircCommand(buffer, func() error {
		return manager.Invite(server, channel, nick)
	})
}

func (m *Model) handleKickCommand(buffer *Buffer, args []string) tea.Cmd {
	if !buffer.isValid() || !irc.IsChannel(buffer.Buffer) {
		m.addCommandError(buffer, "error: /kick is only available in a channel")
		return nil
	}
	if len(args) == 0 {
		m.addCommandError(buffer, "usage: /kick <nick> [reason]")
		return nil
	}

	manager := m.ircClientManager
	if manager == nil {
		return nil
	}
	server, channel, nick := buffer.Server, buffer.Buffer, args[0]
	reason := strings.Join(args[1:], " ")
	return ircCommand(buffer, func() error {
		return manager.Kick(server, channel, nick, reason)
	})
}

func (m *Model) handleMemberModeCommand(buffer *Buffer, command commands.Command, mode string) tea.Cmd {
	if !buffer.isValid() || !irc.IsChannel(buffer.Buffer) {
		m.addCommandError(buffer, "error: /"+command.Name+" is only available in a channel")
		return nil
	}
	if len(command.Args) == 0 {
		m.addCommandError(buffer, "usage: /"+command.Name+" <nick> [nick...]")
		return nil
	}

	manager := m.ircClientManager
	if manager == nil {
		return nil
	}
	server, channel := buffer.Server, buffer.Buffer
	return ircCommand(buffer, func() error {
		return manager.SetChannelMemberMode(server, channel, mode, command.Args)
	})
}

// handleNoticeCommand sends a NOTICE to a nickname or channel. It opens no
// buffer: the notice is shown in the buffer it was sent from.
func (m *Model) handleNoticeCommand(buffer *Buffer, args []string) tea.Cmd {
	if !buffer.isValid() {
		return nil
	}
	if len(args) < 2 {
		m.addCommandError(buffer, "usage: /notice <target> <message>")
		return nil
	}

	manager := m.ircClientManager
	if manager == nil {
		return nil
	}
	server, target, text := buffer.Server, args[0], strings.Join(args[1:], " ")
	m.addCommandError(buffer, fmt.Sprintf("Notice to %s: %s", target, text))
	return ircCommand(buffer, func() error {
		return manager.Notice(server, target, text)
	})
}

// handleQuitCommand exits dexchat. The optional reason is sent with QUIT to
// every connected server once the program stops; see QuitReason.
func (m *Model) handleQuitCommand(buffer *Buffer, args []string) tea.Cmd {
	reason := strings.Join(args, " ")
	if strings.ContainsAny(reason, "\r\n\x00") {
		m.addCommandError(buffer, "error: invalid quit reason")
		return nil
	}
	m.quitReason = reason
	return m.requestShutdown()
}

// handleModeCommand queries or changes modes. The target is the first
// argument when it is a channel or nickname, and the active channel when
// the first argument is a mode string such as +m.
func (m *Model) handleModeCommand(buffer *Buffer, args []string) tea.Cmd {
	if !buffer.isValid() {
		return nil
	}
	target, rest := "", args
	switch {
	case len(args) > 0 && !strings.HasPrefix(args[0], "+") && !strings.HasPrefix(args[0], "-"):
		target, rest = args[0], args[1:]
	case irc.IsChannel(buffer.Buffer):
		target = buffer.Buffer
	default:
		m.addCommandError(buffer, "usage: /mode [channel|nick] [modes [args...]]")
		return nil
	}

	manager := m.ircClientManager
	if manager == nil {
		return nil
	}
	server := buffer.Server
	return ircCommand(buffer, func() error {
		return manager.Mode(server, target, rest)
	})
}

// handleBanCommand adds or removes channel bans. A bare nick becomes the
// mask nick!*@*.
func (m *Model) handleBanCommand(buffer *Buffer, command commands.Command, mode string) tea.Cmd {
	if !buffer.isValid() || !irc.IsChannel(buffer.Buffer) {
		m.addCommandError(buffer, "error: /"+command.Name+" is only available in a channel")
		return nil
	}
	if len(command.Args) == 0 {
		m.addCommandError(buffer, "usage: /"+command.Name+" <nick|mask> [nick|mask...]")
		return nil
	}

	manager := m.ircClientManager
	if manager == nil {
		return nil
	}
	server, channel := buffer.Server, buffer.Buffer
	return ircCommand(buffer, func() error {
		return manager.SetChannelBan(server, channel, mode, command.Args)
	})
}

// handleTopicCommand shows the channel's topic or, with text, changes it.
// The topic and its setter arrive when joining and with every change, so
// showing it needs no request to the server.
func (m *Model) handleTopicCommand(buffer *Buffer, args []string) tea.Cmd {
	if !buffer.isValid() || !irc.IsChannel(buffer.Buffer) {
		m.addCommandError(buffer, "error: /topic is only available in a channel")
		return nil
	}

	if len(args) == 0 {
		m.showTopic(buffer)
		return nil
	}

	manager := m.ircClientManager
	if manager == nil {
		return nil
	}
	server, channel := buffer.Server, buffer.Buffer
	topic := strings.Join(args, " ")
	return ircCommand(buffer, func() error {
		return manager.SetTopic(server, channel, topic)
	})
}

func (m *Model) showTopic(buffer *Buffer) {
	topic := buffer.Chat.Topic()
	if topic == "" {
		m.addCommandError(buffer, "No topic is set for "+buffer.Buffer)
		return
	}
	m.addCommandError(buffer, fmt.Sprintf("Topic for %s: %s", buffer.Buffer, topic))
	if buffer.topicSetBy == "" {
		return
	}
	setBy := "Topic set by " + buffer.topicSetBy
	if !buffer.topicSetAt.IsZero() {
		setBy += " on " + buffer.topicSetAt.Format("2006-01-02 15:04")
	}
	m.addCommandError(buffer, setBy)
}

// sendMessageCmd sends message to buffer's target. Failures are reported in
// buffer, where the message was displayed.
func (m *Model) sendMessageCmd(buffer *Buffer, message string) tea.Cmd {
	manager := m.ircClientManager
	if manager == nil {
		return nil
	}

	server, target := buffer.Server, buffer.Buffer
	return ircCommand(buffer, func() error {
		return manager.Send(server, target, message)
	})
}

// sendPastedLines shows lines in buffer and sends them to its target as
// messages. Lines that start with a slash are text, not commands. girc
// paces them to the server's flood limits, so the last ones can arrive
// long after they are shown; a failure reports how many were not sent.
func (m *Model) sendPastedLines(buffer *Buffer, lines []string) tea.Cmd {
	manager := m.ircClientManager
	if manager == nil || !buffer.isValid() {
		return nil
	}
	now := time.Now()
	for _, line := range lines {
		buffer.Chat.QueueMessage(chat.Message{
			Timestamp: now,
			Username:  buffer.Chat.Nickname(),
			Text:      line,
		})
	}
	buffer.Chat.FlushQueue()

	server, target := buffer.Server, buffer.Buffer
	return ircCommand(buffer, func() error {
		sent, err := manager.SendLines(server, target, lines)
		if err != nil {
			return fmt.Errorf("%w; %d pasted lines were not sent", err, len(lines)-sent)
		}
		return nil
	})
}

// ircCommandFailedMsg reports that an IRC command could not be sent. It
// carries the buffer that issued the command, so the error is shown where the
// user typed it even if another buffer is active by then.
type ircCommandFailedMsg struct {
	server string
	key    BufferKey
	err    error
}

// ircCommand runs send outside the update loop and reports its error to
// buffer.
func ircCommand(buffer *Buffer, send func() error) tea.Cmd {
	server, key := buffer.Server, buffer.Key
	return func() tea.Msg {
		if err := send(); err != nil {
			return ircCommandFailedMsg{server: server, key: key, err: err}
		}
		return nil
	}
}

func (m *Model) showIRCCommandError(msg ircCommandFailedMsg) {
	buf := m.buffers[msg.key]
	if buf == nil {
		// The buffer was closed while the command ran.
		buf = m.buffers[makeBufferKey(msg.server, "")]
	}
	if buf != nil {
		m.addCommandError(buf, msg.err.Error())
	}
}

func (m *Model) addCommandError(buffer *Buffer, text string) {
	buffer.Chat.AddMessage(chat.Message{
		Timestamp: time.Now(),
		Username:  "--",
		Text:      text,
		Type:      irc.MessageTypeServer,
	})
}
