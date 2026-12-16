package waker

// One slash command per game (spec 6.4). An R3 app writes the commands it
// wants in Config.Games; a waker that finds Games there registers exactly
// those and ignores Query and Name. An app from R2 or before never writes
// Games, and a waker then registers /valheim from Query and Name as it
// always did, so either side's older version keeps working.

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"valheim-easy-server/internal/discord"
	"valheim-easy-server/internal/wol"
)

// GameCommand is one game's slash command.
type GameCommand struct {
	ID          string `json:"id"`              // the instance id, sent in the wake packet after the tag (wol.PacketFor)
	Command     string `json:"command"`         // "minecraft": the command's name, lowercase [a-z0-9_-]{1,32}
	Description string `json:"description"`     // "Wake the server computer and start Minecraft"
	Name        string `json:"name"`            // the server's name, for replies
	Channel     string `json:"channel"`         // the only Discord channel it works in; never empty
	Query       string `json:"query,omitempty"` // its A2S address, when the game answers A2S queries (Valheim)
}

// slash is a command the bot registers and answers.
type slash struct {
	GameCommand
	// kind is what the command does: start a game (the zero value), or one
	// of the two commands that belong to no game.
	kind kind
	// sleep is whether /cmnd has its sleep subcommand (the app gave the bot
	// the secret to sign the request with).
	sleep bool
	// legacy is the /valheim of a settings file from an app of R2 or
	// before, which has no Games: it keeps today's texts, works in any
	// channel, and its wake packets name no game (today's packet), which
	// every app reads as a request for Valheim.
	legacy bool
}

// kind is what a slash command does.
type kind int

const (
	kindGame  kind = iota // starts its game
	kindApp               // /cmnd: the commands of the server app itself (below)
	kindWake              // /cmnd wake: starts whichever game was played last
	kindSleep             // /cmnd sleep: puts the server computer to sleep
)

// appCommand is the one command that belongs to the server app and no game,
// with a subcommand for each thing it does. A game can't use its name.
const appCommand = "cmnd"

// The subcommands of /cmnd.
const (
	wakeSub  = "wake"
	sleepSub = "sleep"
)

// reCommand is what Discord takes as the name of a command (lower case
// only: Discord refuses capitals in a slash command's name).
var reCommand = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)

// maxDescription is the longest description Discord takes for a command.
const maxDescription = 100

// commands are the slash commands to register, from the settings file:
// the Games an R3 app wrote, or /valheim from Query and Name when an older
// app wrote it. A command Discord wouldn't take, a second one with the
// same name, or one without its game or its channel is left out (skipped
// says why), so one bad entry never costs the others theirs.
func (c Config) commands() (cmds []slash, skipped []string) {
	if c.Games == nil {
		return []slash{{GameCommand: GameCommand{Command: commandName, Description: command["description"].(string),
			Name: c.Name, Query: c.Query}, legacy: true}}, nil
	}
	seen := map[string]bool{appCommand: true}
	for _, g := range *c.Games {
		why := ""
		switch {
		case g.Command == appCommand:
			why = "is a name the bot keeps for its own command"
		case !reCommand.MatchString(g.Command):
			why = "isn't a name Discord takes for a command"
		case seen[g.Command]:
			why = "is there twice"
		case strings.TrimSpace(g.ID) == "":
			why = "doesn't say which game it starts"
		case strings.TrimSpace(g.Channel) == "":
			why = "doesn't say which channel it works in"
		}
		if why != "" {
			skipped = append(skipped, fmt.Sprintf("/%s %s", g.Command, why))
			continue
		}
		seen[g.Command] = true
		g.Description = describe(g)
		cmds = append(cmds, slash{GameCommand: g})
	}
	if len(cmds) > 0 {
		// /cmnd wake and /cmnd sleep work in the channels of the games
		// above, which is where people already talk to the bot. /cmnd sleep
		// needs the secret the app signs its request with: without one the
		// app would ignore it, so the subcommand isn't offered.
		cmds = append(cmds, slash{GameCommand: GameCommand{Command: appCommand, Name: "the server computer",
			Description: "Wake or sleep the server computer"}, kind: kindApp, sleep: strings.TrimSpace(c.Secret) != ""})
	}
	return cmds, skipped
}

// channelOf reports whether channel is one of the game channels, where
// /cmnd wake and /cmnd sleep work.
func (c Config) channelOf(channel string) bool {
	if c.Games == nil {
		return false
	}
	for _, g := range *c.Games {
		if g.Channel != "" && g.Channel == channel {
			return true
		}
	}
	return false
}

// describe is the command's description as Discord takes it: never empty,
// at most 100 characters.
func describe(g GameCommand) string {
	d := strings.TrimSpace(g.Description)
	if d == "" {
		d = "Wake the server computer and start " + strings.TrimSpace(g.Name)
		d = strings.TrimSpace(d)
	}
	if utf8.RuneCountInString(d) > maxDescription {
		d = string([]rune(d)[:maxDescription-1]) + "…"
	}
	return d
}

// discord is the command as Discord's API takes it.
func (s slash) discord() map[string]any {
	if s.legacy {
		return command
	}
	d := map[string]any{"name": s.Command, "description": s.Description, "type": 1}
	if s.kind == kindApp {
		subs := []any{map[string]any{"name": wakeSub, "type": 1,
			"description": "Wake the server computer and start the game that was played last"}}
		if s.sleep {
			subs = append(subs, map[string]any{"name": sleepSub, "type": 1,
				"description": "Put the server computer to sleep (its games save and stop first)"})
		}
		d["options"] = subs
	}
	return d
}

// sub is the command /cmnd's subcommand someone typed, as a command of its
// own to answer; false for one the bot doesn't have.
func (s slash) sub(name string) (slash, bool) {
	switch {
	case name == wakeSub:
		return slash{GameCommand: GameCommand{ID: wol.LastGame, Command: appCommand + " " + wakeSub, Name: "the last game"}, kind: kindWake}, true
	case name == sleepSub && s.sleep:
		return slash{GameCommand: GameCommand{Command: appCommand + " " + sleepSub, Name: "the server computer"}, kind: kindSleep}, true
	}
	return slash{}, false
}

// title is how replies name the game: its server's name in bold, or the
// command's name when the app didn't give one.
func (s slash) title() string {
	name := strings.TrimSpace(s.Name)
	if name == "" {
		if s.legacy {
			return "The server" // as always
		}
		name = strings.ToUpper(s.Command[:1]) + s.Command[1:]
	}
	return "**" + discord.Escape(name) + "**"
}

// label names the commands in log lines and errors: "/valheim",
// "/valheim and /minecraft", or "its commands" when there are none.
func label(cmds []slash) string {
	names := make([]string, len(cmds))
	for i, c := range cmds {
		names[i] = "/" + c.Command
	}
	switch len(names) {
	case 0:
		return "its commands"
	case 1:
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// Texts of a game's command (not the legacy /valheim, whose texts are in
// bot.go and stay as they were). They name the game's server.

func wakingText(s slash) string {
	return fmt.Sprintf("⏰ Waking the server computer and starting %s. It posts here when it's online.", s.title())
}

func stillWakingText(s slash, by, ago string) string {
	return fmt.Sprintf("⏰ %s is already being started: %s asked %s.", s.title(), discord.Escape(by), ago)
}

func wrongChannelText(s slash) string {
	return fmt.Sprintf("🔒 /%s works in <#%s>.", s.Command, s.Channel)
}

// Texts of /cmnd wake and /cmnd sleep.

const (
	wakeText   = "⏰ Waking the server computer and starting the game that was played last. It posts in its own channel when it's online."
	noSleepAsk = "😴 Asking the server computer to go to sleep. The games on it save and stop first. If someone is still playing, the app says so in that game's channel and stays awake."
)

// What a /cmnd sleep reply becomes once the server computer answers, or
// doesn't.
const (
	sleepGoingText = "💤 The server computer heard you and is going to sleep. The games save and stop first. /cmnd wake brings it back."
	sleepBusyText  = "🙅 The server computer heard you, but someone is still playing, so it stays awake. The game's channel says who."
	noSleepAnswer  = "⚠️ No answer from the server computer. It may be asleep or off already. If it's on, its firewall may be blocking the app: on a Mac, open System Settings → Network → Firewall → Options and allow the app; on Windows, use Allow through Windows Firewall in the app."
)

func wrongChannelWakeText(c slash) string {
	return fmt.Sprintf("🔒 /%s works in the channels the game servers post in.", c.Command)
}

func stillAskedSleepText(by, ago string) string {
	return fmt.Sprintf("😴 The server computer was already asked to go to sleep: %s asked %s.", discord.Escape(by), ago)
}

const wrongServerText = "🔒 This only works in the Discord server the game servers belong to."

// timeoutText is the answer's last change when a game that answers
// queries (Valheim) still doesn't after waitFor. The app posts in the same
// channel when it can't start a game, so this points there.
func timeoutText(s slash, waited string) string {
	return fmt.Sprintf("⚠️ %s didn't answer within %s. If the app couldn't start it, it says why above; otherwise someone may need to look at it through the KVM.", s.title(), waited)
}
