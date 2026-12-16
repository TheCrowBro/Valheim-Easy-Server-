// Package waker is the companion that runs on the IP KVM next to the server
// computer (a JetKVM, which is always on). It stays in Discord, and when
// someone types a game's command (/valheim, /minecraft…) in that game's
// channel it wakes the server computer with Wake-on-LAN. The app on the
// server computer hears the same signal when it's already awake, and
// starts that game either way.
package waker

import (
	"context"
	cryptorand "crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"valheim-easy-server/internal/discord"
	"valheim-easy-server/internal/wol"
)

// Config is the waker's settings file, which the app writes.
type Config struct {
	Token string `json:"token"`           // the Discord bot's token
	MAC   string `json:"mac"`             // the server computer's network adapter
	Query string `json:"query,omitempty"` // where it answers Steam queries (game port + 1), to see whether it's up
	Name  string `json:"name,omitempty"`  // the server's name, for replies
	Guild string `json:"guild,omitempty"` // the only Discord server it answers in; any when empty

	// Games are the slash commands to register (games.go), when an R3 app
	// wrote them: nil (the key absent) in a file from R2 or before, which
	// means /valheim from Query and Name as always; a non-nil pointer means
	// exactly these, so an empty list (written as []) means no commands at
	// all. omitempty drops only the nil pointer, never an empty list.
	Games *[]GameCommand `json:"games,omitempty"`

	// Secret is what the app signs its /cmnd sleep request with (wol.SleepPacket):
	// the app chose it and holds the same. Without it there is no /cmnd sleep.
	Secret string `json:"secret,omitempty"`

	// For tests: Discord's addresses, and where wake packets go instead of
	// the local network's broadcast addresses.
	API     string   `json:"api,omitempty"`
	Gateway string   `json:"gateway,omitempty"`
	Targets []string `json:"targets,omitempty"`
}

// LoadConfig reads the settings file.
func LoadConfig(path string) (Config, error) {
	var c Config
	b, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return c, fmt.Errorf("%s: %w", path, err)
	}
	if strings.TrimSpace(c.Token) == "" {
		return c, errors.New("no Discord bot token in the settings")
	}
	if _, err := wol.ParseMAC(c.MAC); err != nil {
		return c, err
	}
	return c, nil
}

// Status is what the waker is up to, for the app to show.
type Status struct {
	Version   string     `json:"version"`
	Connected bool       `json:"connected"`          // to Discord
	Bot       string     `json:"bot,omitempty"`      // its name there
	Servers   int        `json:"servers"`            // Discord servers it's in
	LastWake  *time.Time `json:"lastWake,omitempty"` // when it last woke the server computer
	WokenBy   string     `json:"wokenBy,omitempty"`
	// Key is a fingerprint of the secret it signs /cmnd sleep with
	// (wol.SleepKeyID), so the app can tell whether it has the app's.
	Key string `json:"key,omitempty"`
	// LastSleep is when it last sent a /cmnd sleep request, and
	// SleepAnswer what the server computer answered: "going" (it went to
	// sleep), "busy" (someone was playing) or "none" (no answer: it was
	// asleep already, or its firewall dropped the request); "" while it
	// waits.
	LastSleep   *time.Time `json:"lastSleep,omitempty"`
	SleepAnswer string     `json:"sleepAnswer,omitempty"`
	Error       string     `json:"error,omitempty"`
	Updated     time.Time  `json:"updated"`
}

// commandName is what people type: /valheim. It is the one command of a
// settings file from an app of R2 or before (no Games); an R3 app names
// every command itself (games.go).
const commandName = "valheim"

var command = map[string]any{
	"name":        commandName,
	"description": "Wake the server computer and start the Valheim server",
	"type":        1,
}

// invitePermissions are what the link that adds the bot asks for: View
// Channel (1024) and Read Message History (65536). The bot itself needs
// none to add and answer its commands, but the app reads a game's channel
// with the bot's token for the "still playing?" question (spec 4.6), to see
// whether anyone answered, and a bot that can't see the channel can't tell.
const invitePermissions = "66560"

// Bot is the waker in Discord.
type Bot struct {
	Config     Config
	StatusFile string // where to keep its status; none when empty
	Version    string

	log     *log.Logger
	http    *http.Client
	api     string
	gateway string
	// send sends one wake packet: tag tells requests apart, and id names the
	// game ("" for the legacy /valheim, whose packet names none, as always).
	send func(mac net.HardwareAddr, tag []byte, id string, targets []string) error
	// sleepConn opens the socket a /cmnd sleep request goes out from, and
	// its answer comes back to (wol.SendSleep).
	sleepConn func() (net.PacketConn, error)
	query     func(context.Context, string) (Info, error)
	// How often wake packets go out, for how long, and how long to wait for
	// a game that answers queries (Valheim) to answer.
	wakeEvery, wakeFor, waitFor time.Duration
	sleepEvery                  time.Duration // between a /cmnd sleep request's repeats
	sleepWait                   time.Duration // how long to wait for the server computer's answer

	fileMu     sync.Mutex // saving the status file, one change at a time
	mu         sync.Mutex
	appID      string
	sessionID  string
	resumeURL  string
	seq        int64
	guilds     map[string]bool   // where the commands are set up (true) or being set up
	waking     map[string]waking // the wakes under way, by command: each game has its own
	sleepAsked waking            // the last /sleep
	queryWorks bool              // the legacy /valheim's server has answered a query at least once
	status     Status
}

// waking is a wake under way for one command.
type waking struct {
	since time.Time
	by    string // who asked
}

// New makes a bot with the settings.
func New(cfg Config, logger *log.Logger) *Bot {
	b := &Bot{
		Config: cfg, Version: "dev", log: logger,
		http:      &http.Client{Timeout: 20 * time.Second},
		api:       apiURL,
		gateway:   gatewayURL,
		send:      sendWake,
		sleepConn: func() (net.PacketConn, error) { return net.ListenPacket("udp4", ":0") },
		query:     Query,
		guilds:    map[string]bool{},
		waking:    map[string]waking{},

		sleepEvery: time.Second,
		sleepWait:  time.Minute,
		wakeEvery:  10 * time.Second,
		wakeFor:    3 * time.Minute,
		waitFor:    10 * time.Minute,
	}
	if cfg.API != "" {
		b.api = strings.TrimRight(cfg.API, "/")
	}
	if cfg.Gateway != "" {
		b.gateway = strings.TrimRight(cfg.Gateway, "/")
	}
	return b
}

// sendWake sends the wake packet for the game id, or today's packet when
// id is "" (wol.PacketFor).
func sendWake(mac net.HardwareAddr, tag []byte, id string, targets []string) error {
	return wol.SendPacket(wol.PacketFor(mac, tag, id), targets)
}

type user struct {
	Username   string `json:"username"`
	GlobalName string `json:"global_name"`
}

func (u user) name() string {
	if u.GlobalName != "" {
		return u.GlobalName
	}
	return u.Username
}

// ErrToken is Discord not accepting the bot's token.
var ErrToken = errors.New("Discord doesn’t accept the bot token. Copy it again from the Discord Developer Portal (Bot → Reset Token)")

// Check asks Discord who the bot is, which also checks its token.
func (b *Bot) Check(ctx context.Context) (string, error) {
	var me user
	if err := b.rest(ctx, http.MethodGet, "/users/@me", true, nil, &me); err != nil {
		var ae *apiError
		if errors.As(err, &ae) && ae.Status == http.StatusUnauthorized {
			return "", ErrToken
		}
		return "", err
	}
	return me.name(), nil
}

// Application asks Discord for the bot's application ID, which the link
// that adds the bot to a Discord server needs.
func (b *Bot) Application(ctx context.Context) (string, error) {
	var app struct {
		ID string `json:"id"`
	}
	if err := b.rest(ctx, http.MethodGet, "/applications/@me", true, nil, &app); err != nil {
		var ae *apiError
		if errors.As(err, &ae) && ae.Status == http.StatusUnauthorized {
			return "", ErrToken
		}
		return "", err
	}
	if app.ID == "" {
		return "", errors.New("Discord didn’t say which application the bot belongs to")
	}
	return app.ID, nil
}

// Invite is the link that adds the bot to a Discord server: guild, when
// given, is the only one it offers. It asks to see channels and read their
// history (invitePermissions), for the app's "still playing?" question.
func Invite(appID, guild string) string {
	q := url.Values{"client_id": {appID}, "scope": {"bot applications.commands"}, "permissions": {invitePermissions}}
	if guild != "" {
		q.Set("guild_id", guild)
		q.Set("disable_guild_select", "true")
	}
	return "https://discord.com/oauth2/authorize?" + q.Encode()
}

// Run stays in Discord until ctx ends, reconnecting whenever the connection
// drops.
func (b *Bot) Run(ctx context.Context) error {
	b.setStatus(func(s *Status) {})
	backoff := 2 * time.Second
	for ctx.Err() == nil {
		wait := backoff
		name, err := b.Check(ctx)
		if err == nil {
			b.setStatus(func(s *Status) { s.Bot, s.Error = name, "" })
			started := time.Now()
			err = b.session(ctx)
			if ctx.Err() != nil {
				break
			}
			b.log.Printf("Discord connection ended: %v", err)
			if time.Since(started) > time.Minute {
				backoff = 2 * time.Second
			}
			wait = backoff
			if errors.Is(err, errReconnect) {
				wait = time.Second
			}
		} else {
			b.log.Printf("can't reach Discord: %v", err)
			if errors.Is(err, ErrToken) {
				wait = 10 * time.Minute // it won't work until someone changes the token
			}
		}
		b.setStatus(func(s *Status) {
			s.Connected = false
			if err != nil && !errors.Is(err, errReconnect) {
				s.Error = err.Error()
			}
		})
		select {
		case <-time.After(wait):
		case <-ctx.Done():
		}
		backoff = min(backoff*2, 2*time.Minute)
	}
	b.setStatus(func(s *Status) { s.Connected = false })
	return nil
}

// dispatch handles an event from Discord. Work that takes a while gets its
// own goroutine, so heartbeats aren't held up; it lives on after a
// reconnect.
func (b *Bot) dispatch(ctx context.Context, event string, d json.RawMessage) {
	switch event {
	case "READY":
		var r struct {
			SessionID   string `json:"session_id"`
			ResumeURL   string `json:"resume_gateway_url"`
			Application struct {
				ID string `json:"id"`
			} `json:"application"`
			User user `json:"user"`
		}
		json.Unmarshal(d, &r)
		b.mu.Lock()
		b.sessionID, b.resumeURL, b.appID = r.SessionID, strings.TrimRight(r.ResumeURL, "/"), r.Application.ID
		b.mu.Unlock()
		b.setStatus(func(s *Status) { s.Connected, s.Bot, s.Error = true, r.User.name(), "" })
		b.log.Printf("in Discord as %s", r.User.name())
	case "RESUMED":
		b.setStatus(func(s *Status) { s.Connected, s.Error = true, "" })
	case "GUILD_CREATE":
		var g struct {
			ID string `json:"id"`
		}
		json.Unmarshal(d, &g)
		go b.register(ctx, g.ID)
	case "INTERACTION_CREATE":
		go b.interaction(ctx, d)
	}
}

// register sets up the commands in a Discord server, all of them in one go:
// a bulk overwrite, so a command nobody wants any more goes too, and an
// empty list leaves none. That's instant, unlike a command for all servers
// at once.
func (b *Bot) register(ctx context.Context, guild string) {
	cmds, skipped := b.Config.commands()
	what := label(cmds)
	allowed := b.allowed(guild)
	b.mu.Lock()
	app := b.appID
	_, done := b.guilds[guild]
	if allowed && !done {
		b.guilds[guild] = false // under way
	}
	b.mu.Unlock()
	if done || app == "" || guild == "" {
		return
	}
	path := "/applications/" + app + "/guilds/" + guild + "/commands"
	if !allowed {
		// It may be there from before the app limited the bot to one
		// Discord server: take it away.
		if err := b.rest(ctx, http.MethodPut, path, true, []any{}, nil); err != nil {
			b.log.Printf("removing %s from a Discord server it isn't for: %v", what, err)
		}
		return
	}
	for _, why := range skipped {
		b.log.Printf("not setting up %s", why)
	}
	list := make([]any, len(cmds)) // [] rather than null when there are none
	for i, c := range cmds {
		list[i] = c.discord()
	}
	err := b.rest(ctx, http.MethodPut, path, true, list, nil)
	b.mu.Lock()
	if err != nil {
		delete(b.guilds, guild) // try again next time
	} else {
		b.guilds[guild] = true
	}
	b.mu.Unlock()
	if err != nil {
		var ae *apiError
		if errors.As(err, &ae) && ae.Status == http.StatusForbidden {
			err = errors.New("Discord didn’t let the bot add " + what + ": add it again with the link from the app")
		}
		b.log.Printf("setting up %s: %v", what, err)
		b.setStatus(func(s *Status) { s.Error = err.Error() })
		return
	}
	// Counted as the status changes, not before: another Discord server set
	// up at the same moment could otherwise save its newer count first, and
	// this older one over it.
	b.setStatus(func(s *Status) {
		s.Servers = 0
		for _, ok := range b.guilds {
			if ok {
				s.Servers++
			}
		}
	})
}

// allowed reports whether the bot answers in a Discord server.
func (b *Bot) allowed(guild string) bool {
	return b.Config.Guild == "" || guild == b.Config.Guild
}

// find is the command people typed, if the bot has it.
func (b *Bot) find(name string) (slash, bool) {
	cmds, _ := b.Config.commands()
	for _, c := range cmds {
		if c.Command == name {
			return c, true
		}
	}
	return slash{}, false
}

// interaction answers a game's command.
func (b *Bot) interaction(ctx context.Context, raw json.RawMessage) {
	var in struct {
		ID            string `json:"id"`
		Token         string `json:"token"`
		Type          int    `json:"type"`
		ApplicationID string `json:"application_id"`
		GuildID       string `json:"guild_id"`
		ChannelID     string `json:"channel_id"`
		Channel       *struct {
			ID string `json:"id"`
		} `json:"channel"`
		Data struct {
			Name    string `json:"name"`
			Options []struct {
				Name string `json:"name"`
			} `json:"options"`
		} `json:"data"`
		Member *struct {
			User user   `json:"user"`
			Nick string `json:"nick"`
		} `json:"member"`
		User *user `json:"user"`
	}
	if json.Unmarshal(raw, &in) != nil || in.Type != 2 {
		return
	}
	cmd, ok := b.find(in.Data.Name)
	if !ok {
		return // a command from before, not taken away yet
	}
	if cmd.kind == kindApp {
		sub := ""
		if len(in.Data.Options) > 0 {
			sub = in.Data.Options[0].Name
		}
		if cmd, ok = cmd.sub(sub); !ok {
			return // a subcommand from before, not taken away yet
		}
	}
	if !b.allowed(in.GuildID) {
		text := wrongServerText
		if cmd.legacy {
			text = "🔒 This only works in the Discord server the Valheim server belongs to."
		}
		b.replyOnly(ctx, in.ID, in.Token, text)
		return
	}
	// Each game's command works only in its own channel, where the app
	// posts about that game, so that's where people see what happens next.
	channel := in.ChannelID
	if channel == "" && in.Channel != nil {
		channel = in.Channel.ID
	}
	switch {
	case cmd.kind != kindGame:
		if !b.Config.channelOf(channel) {
			b.replyOnly(ctx, in.ID, in.Token, wrongChannelWakeText(cmd))
			return
		}
	case !cmd.legacy && channel != cmd.Channel:
		b.replyOnly(ctx, in.ID, in.Token, wrongChannelText(cmd))
		return
	}
	who := "someone"
	switch {
	case in.Member != nil && in.Member.Nick != "":
		who = in.Member.Nick
	case in.Member != nil:
		who = in.Member.User.name()
	case in.User != nil:
		who = in.User.name()
	}
	name := cmd.title()
	if cmd.kind == kindSleep {
		b.sleep(ctx, in.ID, in.Token, in.ApplicationID, who)
		return
	}

	if info, ok := b.up(ctx, cmd.Query); ok {
		b.reply(ctx, in.ID, in.Token, fmt.Sprintf("🟢 %s is already online%s.", name, playing(info)))
		return
	}
	// Waking is per game: /minecraft while /valheim is waking starts
	// Minecraft too.
	b.mu.Lock()
	cur, busy := b.waking[cmd.Command]
	if !busy {
		b.waking[cmd.Command] = waking{since: time.Now(), by: who}
	}
	b.mu.Unlock()
	if busy {
		text := stillWakingText(cmd, cur.by, ago(time.Since(cur.since)))
		if cmd.legacy {
			text = fmt.Sprintf("⏰ The server computer is already waking up: %s asked %s.", discord.Escape(cur.by), ago(time.Since(cur.since)))
		}
		b.reply(ctx, in.ID, in.Token, text)
		return
	}
	text := wakingText(cmd)
	if cmd.kind == kindWake {
		text = wakeText
	}
	if cmd.legacy {
		text = fmt.Sprintf("⏰ Waking up the server computer for %s… This message changes once Valheim is ready, usually within a few minutes.", discord.Escape(who))
	}
	b.reply(ctx, in.ID, in.Token, text)
	b.wake(ctx, cmd, in.ApplicationID, in.Token, name, who)
}

func playing(info Info) string {
	switch info.Players {
	case 0:
		return ". Nobody’s playing yet"
	case 1:
		return ", with 1 playing"
	}
	return fmt.Sprintf(", with %d playing", info.Players)
}

func ago(d time.Duration) string {
	if d < time.Minute {
		return "just now"
	}
	if d < 2*time.Minute {
		return "a minute ago"
	}
	return fmt.Sprintf("%d minutes ago", int(d.Minutes()))
}

// minutes says how long d is, to the minute: "10 minutes", "a minute".
func minutes(d time.Duration) string {
	if n := int(d.Round(time.Minute) / time.Minute); n > 1 {
		return fmt.Sprintf("%d minutes", n)
	}
	return "a minute"
}

// up reports whether the game server at addr (its A2S address) answers.
// A game without one never says.
func (b *Bot) up(ctx context.Context, addr string) (Info, bool) {
	if addr == "" {
		return Info{}, false
	}
	qctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	info, err := b.query(qctx, addr)
	if err != nil {
		return Info{}, false
	}
	b.mu.Lock()
	b.queryWorks = true
	b.mu.Unlock()
	return info, true
}

// wake sends Wake-on-LAN packets for a few minutes (the computer may be
// asleep, or awake with the game stopped: the app starts it either way).
// For a game that answers queries (Valheim) it then updates the reply once
// the game answers, or says so when it doesn't; for any other game the app
// posts in the channel itself, so the bot claims nothing more.
func (b *Bot) wake(ctx context.Context, cmd slash, appID, token, name, who string) {
	defer func() {
		b.mu.Lock()
		delete(b.waking, cmd.Command)
		b.mu.Unlock()
	}()
	now := time.Now()
	b.setStatus(func(s *Status) { s.LastWake, s.WokenBy = &now, who })
	if cmd.legacy {
		b.log.Printf("waking the server computer for %s", who)
	} else {
		b.log.Printf("waking the server computer for %s, who asked for /%s", who, cmd.Command)
	}
	mac, _ := wol.ParseMAC(b.Config.MAC)
	targets := b.Config.Targets
	if len(targets) == 0 {
		targets = wol.Broadcasts()
	}
	// The same tag on every packet of this wake: the app starts the game
	// once for it, however many it hears. A game's packets name it after
	// the tag (cmd.ID); the legacy /valheim's name none, as always.
	tag := make([]byte, 6)
	cryptorand.Read(tag)
	send := func() {
		if err := b.send(mac, tag, cmd.ID, targets); err != nil {
			b.log.Print(err)
		}
	}
	send()
	tick := time.NewTicker(b.wakeEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		elapsed := time.Since(now)
		if elapsed < b.wakeFor {
			send()
		}
		if info, ok := b.up(ctx, cmd.Query); ok {
			b.edit(ctx, appID, token, fmt.Sprintf("✅ %s is online%s. Have fun!", name, playing(info)))
			return
		}
		if !cmd.legacy && cmd.Query == "" && elapsed >= b.wakeFor {
			return // the app says in the channel how it went
		}
		if !cmd.legacy && elapsed >= b.waitFor {
			b.edit(ctx, appID, token, timeoutText(cmd, minutes(b.waitFor)))
			return
		}
		if elapsed >= b.waitFor {
			b.mu.Lock()
			works := b.queryWorks
			b.mu.Unlock()
			msg := "⏰ The server computer was woken up and should start Valheim. If nobody can join in a few minutes, someone may need to look at it through the KVM."
			if works {
				msg = fmt.Sprintf("⚠️ The server computer was woken up, but Valheim didn’t answer within %d minutes. Someone may need to look at it through the KVM.", int(b.waitFor.Minutes()))
			}
			b.edit(ctx, appID, token, msg)
			return
		}
	}
}

// sleep asks the app on the server computer to put it to sleep. The request
// carries no Wake-on-LAN magic, so a computer that is asleep already stays
// asleep, and it is signed, so only this bot can ask. UDP can lose packets,
// so it goes out a few times with one nonce, which the app answers once.
// The app (from this version on) sends a signed answer back, and the reply
// in Discord then says how it went; with none within sleepWait it says
// there was no answer, and what may be wrong.
func (b *Bot) sleep(ctx context.Context, id, token, appID, who string) {
	b.mu.Lock()
	cur := b.sleepAsked
	busy := !cur.since.IsZero() && time.Since(cur.since) < 2*time.Minute
	if !busy {
		b.sleepAsked = waking{since: time.Now(), by: who}
	}
	b.mu.Unlock()
	if busy {
		b.reply(ctx, id, token, stillAskedSleepText(cur.by, ago(time.Since(cur.since))))
		return
	}
	mac, _ := wol.ParseMAC(b.Config.MAC)
	targets := b.Config.Targets
	if len(targets) == 0 {
		targets = wol.Broadcasts()
	}
	nonce := make([]byte, 6)
	cryptorand.Read(nonce)
	b.log.Printf("asking the server computer to sleep for %s, who asked for /%s", who, appCommand+" "+sleepSub)
	b.reply(ctx, id, token, noSleepAsk) // first: Discord wants an answer within 3 seconds
	start := time.Now()
	b.setStatus(func(s *Status) { s.LastSleep, s.SleepAnswer = &start, "" })
	conn, err := b.sleepConn()
	if err != nil {
		b.log.Printf("can't send the sleep request: %v", err)
		return
	}
	defer conn.Close()
	for i := range 3 {
		if i > 0 {
			select {
			case <-time.After(b.sleepEvery):
			case <-ctx.Done():
				return
			}
		}
		if err := wol.SendSleep(conn, wol.SleepPacket(mac, b.Config.Secret, time.Now(), nonce), targets); err != nil {
			b.log.Print(err)
		}
	}
	// The answer may have come during the repeats: the socket kept it.
	answer := byte(0)
	buf := make([]byte, 512)
	deadline := start.Add(b.sleepWait)
	for answer == 0 && ctx.Err() == nil && time.Now().Before(deadline) {
		next := time.Now().Add(time.Second)
		if next.After(deadline) {
			next = deadline
		}
		conn.SetReadDeadline(next)
		n, _, err := conn.ReadFrom(buf)
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				continue
			}
			b.log.Printf("waiting for the sleep request's answer: %v", err)
			break
		}
		if a, ok := wol.ParseSleepAnswer(buf[:n], b.Config.Secret, nonce); ok {
			answer = a
		}
	}
	if ctx.Err() != nil {
		return
	}
	word, text := "none", noSleepAnswer
	switch answer {
	case wol.SleepGoing:
		word, text = "going", sleepGoingText
	case wol.SleepBusy:
		word, text = "busy", sleepBusyText
	}
	b.log.Printf("the sleep request's answer: %s", word)
	b.setStatus(func(s *Status) { s.SleepAnswer = word })
	b.edit(ctx, appID, token, text)
}

// noMentions keeps replies from pinging anyone.
var noMentions = map[string]any{"parse": []string{}}

func (b *Bot) reply(ctx context.Context, id, token, text string) {
	b.answer(ctx, id, token, map[string]any{"content": text, "allowed_mentions": noMentions})
}

// replyOnly answers so only the person who asked sees it.
func (b *Bot) replyOnly(ctx context.Context, id, token, text string) {
	b.answer(ctx, id, token, map[string]any{"content": text, "allowed_mentions": noMentions, "flags": 64})
}

func (b *Bot) answer(ctx context.Context, id, token string, data map[string]any) {
	err := b.rest(ctx, http.MethodPost, "/interactions/"+id+"/"+token+"/callback", false,
		map[string]any{"type": 4, "data": data}, nil)
	if err != nil {
		b.log.Printf("answering a command: %v", err)
	}
}

func (b *Bot) edit(ctx context.Context, appID, token, text string) {
	if appID == "" {
		b.mu.Lock()
		appID = b.appID
		b.mu.Unlock()
	}
	err := b.rest(ctx, http.MethodPatch, "/webhooks/"+appID+"/"+token+"/messages/@original", false,
		map[string]any{"content": text, "allowed_mentions": noMentions}, nil)
	if err != nil {
		b.log.Printf("updating a command's answer: %v", err)
	}
}

// setStatus changes the status and saves it for the app. change runs with
// b.mu held. Changes are saved one at a time, in the order they're made:
// two at once would write the same temporary file and mix their bytes, or
// an older status could land after a newer one.
func (b *Bot) setStatus(change func(*Status)) {
	b.fileMu.Lock()
	defer b.fileMu.Unlock()
	b.mu.Lock()
	change(&b.status)
	b.status.Version, b.status.Updated = b.Version, time.Now().UTC()
	b.status.Key = wol.SleepKeyID(b.Config.Secret)
	data, err := json.Marshal(b.status)
	b.mu.Unlock()
	if err != nil || b.StatusFile == "" {
		return
	}
	tmp := b.StatusFile + ".tmp"
	if os.WriteFile(tmp, data, 0o644) == nil {
		os.Rename(tmp, filepath.Clean(b.StatusFile))
	}
}
