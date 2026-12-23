package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gotd/td/bin"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/telegram/message/peer"
	"github.com/gotd/td/telegram/updates"
	"github.com/gotd/td/tg"
	"golang.org/x/term"
)

var stdin = bufio.NewReader(os.Stdin)

func configDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "bonagram")
}

func readEnv(path string) map[string]string {
	kv := map[string]string{}
	f, err := os.Open(path)
	if err != nil {
		return kv
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v, ok := strings.Cut(strings.TrimSpace(sc.Text()), "=")
		if ok && !strings.HasPrefix(k, "#") {
			k = strings.TrimSpace(strings.TrimPrefix(k, "export ")) // shell-style files write `export KEY=...`
			kv[k] = strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return kv
}

func prompt(label string) (string, error) {
	fmt.Print(label)
	s, err := stdin.ReadString('\n')
	return strings.TrimSpace(s), err
}

// loadCreds reads TG_API_ID / TG_API_HASH from the env file, then the process env; otherwise it asks
// for them and saves them.
func loadCreds() (int, string, error) {
	envFile := filepath.Join(configDir(), "env")
	kv := readEnv(envFile)
	if id, err := strconv.Atoi(kv["TG_API_ID"]); err == nil && kv["TG_API_HASH"] != "" {
		return id, kv["TG_API_HASH"], nil
	}
	if id, err := strconv.Atoi(os.Getenv("TG_API_ID")); err == nil && os.Getenv("TG_API_HASH") != "" {
		return id, os.Getenv("TG_API_HASH"), nil
	}
	fmt.Println("Lấy api_id và api_hash ở https://my.telegram.org (API development tools).")
	idStr, err := prompt("api_id: ")
	if err != nil {
		return 0, "", err
	}
	id, err := strconv.Atoi(idStr)
	if err != nil {
		return 0, "", errors.New("api_id phải là một số")
	}
	hash, err := prompt("api_hash: ")
	if err != nil || hash == "" {
		return 0, "", errors.New("thiếu api_hash")
	}
	if err := os.MkdirAll(configDir(), 0o700); err != nil {
		return 0, "", err
	}
	return id, hash, saveCreds(envFile, id, hash)
}

// saveCreds writes the two credentials and keeps every other line of an existing env file.
func saveCreds(path string, id int, hash string) error {
	var keep []string
	if old, err := os.ReadFile(path); err == nil {
		for _, l := range strings.Split(string(old), "\n") {
			k, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimSpace(l), "export "), "=")
			if l != "" && strings.TrimSpace(k) != "TG_API_ID" && strings.TrimSpace(k) != "TG_API_HASH" {
				keep = append(keep, l)
			}
		}
	}
	keep = append(keep, fmt.Sprintf("TG_API_ID=%d", id), "TG_API_HASH="+hash)
	return os.WriteFile(path, []byte(strings.Join(keep, "\n")+"\n"), 0o600)
}

// normalizePhone turns a local Vietnamese "0372..." number into "+84372...".
func normalizePhone(raw string) string {
	s := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(raw)
	switch {
	case strings.HasPrefix(s, "+"):
		return s
	case strings.HasPrefix(s, "0"):
		return "+84" + s[1:]
	}
	return "+" + s
}

type termAuth struct{}

func (termAuth) Phone(context.Context) (string, error) {
	s, err := prompt("Số điện thoại: ")
	return normalizePhone(s), err
}

func (termAuth) Code(context.Context, *tg.AuthSentCode) (string, error) {
	return prompt("Mã Telegram: ")
}

func (termAuth) Password(context.Context) (string, error) {
	fmt.Print("Mật khẩu 2 bước: ")
	b, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	return string(b), err
}

func (termAuth) AcceptTermsOfService(context.Context, tg.HelpTermsOfService) error {
	return errors.New("hãy đăng ký tài khoản bằng app Telegram chính thức trước")
}

func (termAuth) SignUp(context.Context) (auth.UserInfo, error) {
	return auth.UserInfo{}, errors.New("số này chưa có tài khoản Telegram")
}

func peerOf(mc tg.NotEmptyMessage) tg.PeerClass {
	switch m := mc.(type) {
	case *tg.Message:
		return m.PeerID
	case *tg.MessageService:
		return m.PeerID
	}
	return nil
}

func toNewMsg(e tg.Entities, msg tg.MessageClass) tea.Msg {
	mc, ok := msg.AsNotEmpty()
	if !ok {
		return nil
	}
	pid := peerOf(mc)
	key := peerKey(pid)
	if key == "" {
		return nil
	}
	ent := peer.EntitiesFromUpdate(e)
	l, ok := toLine(mc, ent)
	if !ok {
		return nil
	}
	in, err := ent.ExtractPeer(pid)
	if err != nil {
		in = nil
	}
	user, forum := peerExtra(ent, pid)
	return newMsg{key: key, title: peerTitle(ent, pid), username: user, forum: forum, peer: in, line: l}
}

// toEdit turns "message was edited" into an editMsg: bots stream an answer by editing one message again and again.
func toEdit(e tg.Entities, msg tg.MessageClass) tea.Msg {
	mc, ok := msg.AsNotEmpty()
	if !ok {
		return nil
	}
	key := peerKey(peerOf(mc))
	l, ok := toLine(mc, peer.EntitiesFromUpdate(e))
	if key == "" || !ok || l.msg == nil {
		return nil
	}
	return editMsg{key: key, line: l}
}

// replyWait is how long a request that only reads may wait for its answer.
const replyWait = 30 * time.Second

// readGroups are the API groups whose get…/search… methods the app calls and may ask twice without harm.
var readGroups = map[string]bool{"messages": true, "channels": true, "contacts": true, "users": true}

// readVerbs start the names of the methods that only read.
var readVerbs = []string{"get", "search"}

// notReads are named like reads but do something: asked twice, the bot would get the button press twice.
var notReads = map[string]bool{"messages.getBotCallbackAnswer": true}

// replyWithin gives requests that only read a deadline on the main connection: when it passes gotd reconnects,
// sends the request once more and then fails it. Without one a lost answer waited for ever: the opened chat
// stayed empty, a search kept spinning, older messages could not be loaded again (m.loading). Everything else
// gets none: a send or a delete must not go twice, downloads have their own watchdog (fetchP), and the
// updates manager looks after its own requests.
func replyWithin(in bin.Encoder) time.Duration {
	n, ok := in.(interface{ TypeName() string })
	if !ok {
		return 0
	}
	group, method, _ := strings.Cut(n.TypeName(), ".")
	if notReads[n.TypeName()] {
		return 0
	}
	for _, verb := range readVerbs {
		if readGroups[group] && strings.HasPrefix(method, verb) {
			return replyWait
		}
	}
	return 0
}

// optOff is the value that turns an on-by-default BONAGRAM_* option off.
const optOff = "off"

// loadConfig reads the optional BONAGRAM_* settings (env file first, then the environment);
// bad or out-of-range values fall back to the default or the nearest bound.
func loadConfig() config {
	kv := readEnv(filepath.Join(configDir(), "env"))
	get := func(k string) string {
		if v, ok := kv[k]; ok {
			return v
		}
		return os.Getenv(k)
	}
	num := func(k string, def, lo, hi int) int {
		n, err := strconv.Atoi(get(k))
		if err != nil {
			return def
		}
		return max(lo, min(hi, n))
	}
	return config{
		maxMsgs:     num("BONAGRAM_MAX_MESSAGES", 500, 40, 5000),
		previews:    get("BONAGRAM_PREVIEWS") == "1",
		previewRows: num("BONAGRAM_PREVIEW_ROWS", 8, 0, 30),
		previewCnt:  num("BONAGRAM_PREVIEW_COUNT", 8, 0, 50),
		images:      get("BONAGRAM_IMAGES"),
		fps:         num("BONAGRAM_FPS", 60, 10, 120),
		icons:       get("BONAGRAM_ICONS") != optOff,
		ghost:       get("BONAGRAM_GHOST") != optOff,
		hideNotice:  get("BONAGRAM_NOTIFY_PREVIEW") == optOff,
		keepDays:    num("BONAGRAM_KEEP", 7, 0, 365),
		downloads:   folderOf(get("BONAGRAM_DOWNLOADS")),
	}
}

// folderOf is a folder setting as a full path: a leading ~ is the home folder; "" when it is not a full path
// (a relative one would depend on where the app was started).
func folderOf(p string) string {
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(p, "~") && (len(p) == 1 || os.IsPathSeparator(p[1])) {
		p = filepath.Join(home, p[1:])
	}
	if !filepath.IsAbs(p) {
		return ""
	}
	return filepath.Clean(p)
}

func fileMissing(path string) bool {
	_, err := os.Stat(path)
	return err != nil
}

func loadSide() int {
	b, err := os.ReadFile(filepath.Join(configDir(), "width"))
	n, err2 := strconv.Atoi(strings.TrimSpace(string(b)))
	switch {
	case err != nil || err2 != nil:
		return sideDef
	case n == railW: // folded by dragging the divider all the way left
		return railW
	}
	return max(sideMin, min(sideMax, n))
}

func saveSide(n int) {
	_ = os.WriteFile(filepath.Join(configDir(), "width"), []byte(strconv.Itoa(n)), 0o600) // a nicety: ignore failure
}

func main() {
	if done, code := cli(os.Args[1:], os.Stdout, os.Stderr); done {
		os.Exit(code)
	}
	// closing the terminal sends SIGHUP: shut down like for Ctrl+C instead of lingering with the session open
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	if err := run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, "bonagram:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	id, hash, err := loadCreds()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(configDir(), 0o700); err != nil {
		return err
	}

	events := make(chan tea.Msg, 256)
	push := func(msg tea.Msg) {
		if msg == nil {
			return
		}
		select {
		case events <- msg:
		case <-ctx.Done():
		}
	}
	// typing and online updates come often and are only worth something right now: when the queue is full
	// they are dropped instead of holding up the updates that matter
	pushLossy := func(msg tea.Msg) {
		select {
		case events <- msg:
		default:
		}
	}
	d := tg.NewUpdateDispatcher()
	d.OnUserTyping(func(_ context.Context, e tg.Entities, u *tg.UpdateUserTyping) error {
		key := peerKey(&tg.PeerUser{UserID: u.UserID})
		if ev, ok := typingFrom(e, key, &tg.PeerUser{UserID: u.UserID}, u.TopMsgID, u.Action); ok {
			pushLossy(ev)
		}
		return nil
	})
	d.OnChatUserTyping(func(_ context.Context, e tg.Entities, u *tg.UpdateChatUserTyping) error {
		if ev, ok := typingFrom(e, peerKey(&tg.PeerChat{ChatID: u.ChatID}), u.FromID, 0, u.Action); ok {
			pushLossy(ev)
		}
		return nil
	})
	d.OnChannelUserTyping(func(_ context.Context, e tg.Entities, u *tg.UpdateChannelUserTyping) error {
		if ev, ok := typingFrom(e, peerKey(&tg.PeerChannel{ChannelID: u.ChannelID}), u.FromID, u.TopMsgID, u.Action); ok {
			pushLossy(ev)
		}
		return nil
	})
	d.OnUserStatus(func(_ context.Context, _ tg.Entities, u *tg.UpdateUserStatus) error {
		pushLossy(statusMsg{key: peerKey(&tg.PeerUser{UserID: u.UserID}), p: presenceOf(u.Status)})
		return nil
	})
	// folders changed on another device: read them again
	d.OnDialogFilter(func(context.Context, tg.Entities, *tg.UpdateDialogFilter) error { push(foldersChanged{}); return nil })
	d.OnDialogFilters(func(context.Context, tg.Entities, *tg.UpdateDialogFilters) error { push(foldersChanged{}); return nil })
	d.OnDialogFilterOrder(func(context.Context, tg.Entities, *tg.UpdateDialogFilterOrder) error {
		push(foldersChanged{})
		return nil
	})
	d.OnNewMessage(func(_ context.Context, e tg.Entities, u *tg.UpdateNewMessage) error {
		push(toNewMsg(e, u.Message))
		return nil
	})
	d.OnMessageReactions(func(_ context.Context, e tg.Entities, u *tg.UpdateMessageReactions) error {
		if key := peerKey(u.Peer); key != "" {
			ent := peer.EntitiesFromUpdate(e)
			var news []newReact
			for _, r := range u.Reactions.RecentReactions {
				if r.Unread {
					news = append(news, newReact{who: peerKey(r.PeerID), name: peerTitle(ent, r.PeerID), emoji: reactionEmoji(r.Reaction)})
				}
			}
			push(reactMsg{key: key, id: u.MsgID, rs: toReactions(u.Reactions), news: news, canSee: u.Reactions.CanSeeList})
		}
		return nil
	})
	d.OnEditMessage(func(_ context.Context, e tg.Entities, u *tg.UpdateEditMessage) error {
		push(toEdit(e, u.Message))
		return nil
	})
	d.OnEditChannelMessage(func(_ context.Context, e tg.Entities, u *tg.UpdateEditChannelMessage) error {
		push(toEdit(e, u.Message))
		return nil
	})
	d.OnNewChannelMessage(func(_ context.Context, e tg.Entities, u *tg.UpdateNewChannelMessage) error {
		push(toNewMsg(e, u.Message))
		return nil
	})
	// deleted messages are only marked: the journal keeps what they said (journal.go)
	d.OnDeleteMessages(func(_ context.Context, _ tg.Entities, u *tg.UpdateDeleteMessages) error {
		push(delMsg{ids: u.Messages})
		return nil
	})
	d.OnDeleteChannelMessages(func(_ context.Context, _ tg.Entities, u *tg.UpdateDeleteChannelMessages) error {
		push(delMsg{key: peerKey(&tg.PeerChannel{ChannelID: u.ChannelID}), ids: u.Messages})
		return nil
	})
	// we read messages on another device: the unread count follows
	d.OnReadHistoryInbox(func(_ context.Context, _ tg.Entities, u *tg.UpdateReadHistoryInbox) error {
		if key := peerKey(u.Peer); key != "" {
			push(readInMsg{key: key, unread: u.StillUnreadCount})
		}
		return nil
	})
	d.OnReadChannelInbox(func(_ context.Context, _ tg.Entities, u *tg.UpdateReadChannelInbox) error {
		push(readInMsg{key: peerKey(&tg.PeerChannel{ChannelID: u.ChannelID}), unread: u.StillUnreadCount})
		return nil
	})
	d.OnReadChannelDiscussionInbox(func(_ context.Context, _ tg.Entities, u *tg.UpdateReadChannelDiscussionInbox) error {
		push(readInMsg{key: peerKey(&tg.PeerChannel{ChannelID: u.ChannelID}), topic: u.TopMsgID})
		return nil
	})
	// the other side read our messages: ✓ becomes ✓✓
	d.OnReadHistoryOutbox(func(_ context.Context, _ tg.Entities, u *tg.UpdateReadHistoryOutbox) error {
		if key := peerKey(u.Peer); key != "" {
			push(readOutMsg{key: key, id: u.MaxID})
		}
		return nil
	})
	d.OnReadChannelOutbox(func(_ context.Context, _ tg.Entities, u *tg.UpdateReadChannelOutbox) error {
		push(readOutMsg{key: peerKey(&tg.PeerChannel{ChannelID: u.ChannelID}), id: u.MaxID})
		return nil
	})
	d.OnReadChannelDiscussionOutbox(func(_ context.Context, _ tg.Entities, u *tg.UpdateReadChannelDiscussionOutbox) error {
		push(readOutMsg{key: peerKey(&tg.PeerChannel{ChannelID: u.ChannelID}), topic: u.TopMsgID, id: u.ReadMaxID})
		return nil
	})

	d.OnMessagePoll(func(_ context.Context, _ tg.Entities, u *tg.UpdateMessagePoll) error {
		push(toPollMsg(u))
		return nil
	})
	// what other devices change about the chats themselves (sync.go)
	d.OnNotifySettings(func(_ context.Context, _ tg.Entities, u *tg.UpdateNotifySettings) error {
		if p, ok := u.Peer.(*tg.NotifyPeer); ok {
			push(muteMsg{key: peerKey(p.Peer), until: u.NotifySettings.MuteUntil})
		}
		return nil
	})
	d.OnDialogPinned(func(_ context.Context, _ tg.Entities, u *tg.UpdateDialogPinned) error {
		if ks := dialogKeys([]tg.DialogPeerClass{u.Peer}); len(ks) == 1 && u.FolderID == mainFolder {
			push(pinMoveMsg{key: ks[0], pinned: u.Pinned})
		}
		return nil
	})
	d.OnPinnedDialogs(func(_ context.Context, _ tg.Entities, u *tg.UpdatePinnedDialogs) error {
		if u.FolderID == mainFolder {
			push(pinOrderMsg{order: dialogKeys(u.Order), unknown: len(u.Order) == 0})
		}
		return nil
	})
	d.OnFolderPeers(func(_ context.Context, _ tg.Entities, u *tg.UpdateFolderPeers) error {
		ev := folderMoveMsg{}
		for _, p := range u.FolderPeers {
			ev[peerKey(p.Peer)] = p.FolderID
		}
		push(ev)
		return nil
	})

	// the manager fetches what was missed after a gap or a reconnect and hands updates to the dispatcher in order
	gaps := updates.New(updates.Config{
		Handler: d,
		// it could not fetch all of it (a long sleep, a busy group): the app reads those chats again (onGap)
		OnChannelTooLong: func(id int64) { push(gapMsg{key: peerKey(&tg.PeerChannel{ChannelID: id})}) },
		OnTooLong:        func() { push(gapMsg{}) },
	})
	conn := &connState{}
	var store telegram.SessionStorage = &telegram.FileSessionStorage{Path: filepath.Join(configDir(), plainFile)}
	var sealed *sealedSession
	if runtime.GOOS == "darwin" {
		sealed = &sealedSession{dir: configDir(), ask: macKey}
		store = sealed
	}
	opts := telegram.Options{
		SessionStorage: store,
		UpdateHandler:  gaps,
		RequestTimeout: replyWithin,
		PingInterval:   pingEvery,
		PingTimeout:    pingWait,
		OnConnectionState: func(s telegram.ConnectionState) { // must not block
			conn.set(s == telegram.ConnectionStateReady, time.Now())
			go push(connMsg{})
		},
	}
	if loadConfig().ghost {
		opts.Middlewares = []telegram.Middleware{offlineAfter(time.Second)}
	}
	client := telegram.NewClient(id, hash, opts)
	return client.Run(ctx, func(ctx context.Context) error {
		if err := client.Auth().IfNecessary(ctx, auth.NewFlow(termAuth{}, auth.SendCodeOptions{})); err != nil {
			return err
		}
		self, err := client.Self(ctx)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		cfg := loadConfig()
		downloadsTo = cfg.downloads
		switch cfg.images { // BONAGRAM_IMAGES=kitty|iterm|sixel|blocks overrides the terminal guess
		case "kitty":
			kitty, rawProto = true, ""
		case "iterm", "sixel":
			kitty, rawProto = false, cfg.images
		case "blocks":
			kitty, rawProto = false, ""
		}
		cfg.premium = self.Premium
		mdl := newModel(ctx, client.API(), events, cfg, loadSide())
		if marker := filepath.Join(configDir(), "help-seen"); fileMissing(marker) {
			mdl.help = true // the very first launch opens the guide; F1 brings it back
			_ = os.WriteFile(marker, nil, 0o600)
		}
		mdl.conn = conn
		drafts := filepath.Join(configDir(), draftsFile)
		mdl.drafts = loadDrafts(drafts)
		mdl.selfKey = "u" + strconv.FormatInt(self.ID, 10)
		if mdl.jr, err = openJournal(configDir(), cfg.keepDays, time.Now); err != nil {
			mdl.err = "không mở được nhật ký tin nhắn: " + err.Error()
		}
		if why := sealed.unsealed(); why != nil {
			mdl.err = "phiên đăng nhập chưa được mã hoá (" + plainFile + "): " + why.Error()
		}
		go mdl.jr.savePics(ctx, client.API())
		mdl.track = func(ctx context.Context, ts []chanTrack) {
			for _, t := range ts {
				_ = gaps.TrackChannel(ctx, t.id, t.hash, t.pts) // errors only mean "not tracked": updates still arrive on next message
			}
		}
		// The renderer wakes up once per frame even when idle: idle CPU was 0.67% at 60 fps, 0.41% at 30.
		// 60 is the default because lower rates felt slower to type and scroll with; BONAGRAM_FPS changes it.
		// Once quitting starts (Ctrl+Q, or a closed terminal / signal), nothing may keep the process alive for
		// more than 3 s: a leftover process would keep the account's session open.
		forceExit := func() { time.AfterFunc(3*time.Second, func() { os.Exit(0) }) }
		go func() { <-ctx.Done(); forceExit() }()
		leak := &mouseLeak{}
		filter := func(m tea.Model, msg tea.Msg) tea.Msg {
			if _, quit := msg.(tea.QuitMsg); quit {
				forceExit()
			}
			if msg = answerBeat(msg); msg == nil {
				return nil
			}
			return leak.filter(m, msg)
		}
		p := tea.NewProgram(mdl, tea.WithFPS(cfg.fps), tea.WithFilter(filter),
			tea.WithOutput(lockedOut{os.Stdout}), tea.WithAltScreen(), tea.WithMouseAllMotion(),
			tea.WithReportFocus(), tea.WithContext(ctx))
		go stallWatch{path: filepath.Join(configDir(), stallFile), every: stallEvery, after: stallAfter, send: p.Send}.run(ctx)
		done := make(chan error, 1)
		go func() {
			last, err := p.Run()
			dropAllImages()
			if m, ok := last.(model); ok {
				if err := m.saveDrafts(drafts); err != nil {
					fmt.Fprintln(os.Stderr, "bonagram: không lưu được bản nháp:", err)
				}
			}
			cancel() // the UI ended: stop the updates manager too
			done <- err
		}()
		gerr := gaps.Run(ctx, client.API(), self.ID, updates.AuthOptions{})
		uerr := <-done // wait until the terminal is restored
		switch {
		case uerr != nil && !errors.Is(uerr, tea.ErrProgramKilled) && !errors.Is(uerr, context.Canceled):
			return uerr
		case gerr != nil && !errors.Is(gerr, context.Canceled):
			return gerr
		}
		return nil
	})
}
