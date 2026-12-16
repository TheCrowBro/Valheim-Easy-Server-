package manager

// Wake signals: after someone types a game's command (/valheim,
// /minecraft…) in Discord, the waker on the JetKVM sends Wake-on-LAN
// packets for a few minutes, each naming that game after the request's tag
// (spec 6.4). If this computer is asleep, its network adapter wakes it up;
// once it's awake, the app hears them here and starts that game, and only
// that one. A packet that names no game comes from an older waker (the
// legacy game, as always) or, without a tag, from the KVM's own
// Wake-on-LAN button (what ran before the computer slept, 4.7).

import (
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"valheim-easy-server/internal/discord"
	"valheim-easy-server/internal/wol"
)

// syncWakeListener listens for wake signals while wake is on and the app
// runs, and stops listening otherwise.
func (m *Manager) syncWakeListener() {
	m.mu.Lock()
	defer m.mu.Unlock()
	want := m.settings.DiscordWake && m.ctx != nil && m.ctx.Err() == nil
	if want == (m.wakeConn != nil) {
		return
	}
	if !want {
		m.wakeConn.Close()
		m.wakeConn = nil
		return
	}
	port := m.opt.WakePort
	if port == 0 {
		port = wol.Port
	}
	conn, err := net.ListenPacket("udp4", fmt.Sprintf(":%d", port))
	if err != nil {
		m.log.Printf("can't listen for wake signals: %v", err)
		return
	}
	m.wakeConn = conn
	go m.hearWakeSignals(conn)
}

func (m *Manager) hearWakeSignals(conn net.PacketConn) {
	defer m.recoverPanic()
	// Room for any packet: Windows fails a read that doesn't fit rather than
	// cutting it short. A wake signal is in the first 108 bytes, and the
	// game it names follows them.
	buf := make([]byte, 64<<10)
	var complained time.Time
	for {
		n, from, err := conn.ReadFrom(buf)
		if errors.Is(err, net.ErrClosed) {
			return // stopped listening
		}
		if err != nil {
			// Something odd arrived, or the network changed: keep listening,
			// or no wake signal would be heard until the app restarts.
			if time.Since(complained) > time.Hour {
				complained = time.Now()
				m.log.Printf("listening for wake signals: %v", err)
			}
			time.Sleep(100 * time.Millisecond) // don't spin if it keeps failing
			continue
		}
		if mac, nonce, ok := m.sleepRequest(buf[:n]); ok {
			if wol.Mine(mac) {
				m.answerSleep(conn, from, nonce, m.sleepFromDiscord(nonce))
			} else {
				m.sleepIgnored("it is for another computer's network adapter (" + mac.String() + ")")
			}
			continue
		}
		if why := m.sleepProblem(buf[:n]); why != "" {
			m.sleepIgnored(why)
			continue
		}
		if mac, tag, ok := wol.Target(buf[:n]); ok && wol.Mine(mac) {
			// A newer waker names the game it's for (spec 6.4); a packet
			// without one is for the legacy game, as always.
			if id := wakePacketGame(buf[:n]); id == wol.LastGame && len(tag) > 0 {
				m.wakeLast(string(tag))
			} else if id != "" && len(tag) > 0 {
				m.wakeGame(id, string(tag))
			} else {
				m.wakeSignal(string(tag))
			}
		}
	}
}

// wakePacketGame is the game a wake packet asks for: the instance id a
// newer waker puts after the tag, or "" for a packet without one (an older
// waker, or the KVM's own Wake-on-LAN button). It is the one place the
// app reads it; a packet for a game this copy doesn't run (or one this
// version can't read) is left for a copy of the app that runs it. Tests
// replace it.
var wakePacketGame = wol.GameOf

// wakeLast handles /cmnd wake: the packet asks for whichever game was played
// last. That is every game owed from before the computer slept (the ones
// that were running), or, when none is owed, the game that was last
// online. Each starts as for its own command (wakeGame), once per
// request. With no game to start (this app has never run one), it only
// keeps the computer awake.
func (m *Manager) wakeLast(tag string) {
	m.mu.Lock()
	ids := append([]string(nil), m.resumeSet...)
	if len(ids) == 0 && m.wk.file.Last != "" {
		ids = []string{m.wk.file.Last}
	}
	if len(ids) == 0 {
		// This copy hasn't seen a game come online yet (it began to remember
		// that in build 71): the one that ran most recently, by its saved
		// history, or else the starred game.
		if id := m.lastRanGameLocked(); id != "" {
			ids = []string{id}
		}
	}
	m.mu.Unlock()
	started := 0
	for _, id := range ids {
		if inst, err := m.instanceByID(id); err == nil && inst.srv != nil && inst.foreign == "" {
			m.wakeGame(id, tag)
			started++
		}
	}
	if started == 0 {
		m.log.Printf("a /cmnd wake asked for the game played last, and there is none to start")
		m.mu.Lock()
		m.machineIdleSince = time.Now()
		m.mu.Unlock()
		m.holdAwake()
	}
}

// lastRanGameLocked is the game that ran most recently, by the history each
// game keeps (games/<id>/history.json, and the legacy game's), when none is
// remembered as the last one online. With no history at all, it is the
// first starred game. "" when there is neither.
func (m *Manager) lastRanGameLocked() string {
	best, bestAt := "", time.Time{}
	m.eachInstance(func(inst *instance) {
		if inst.srv == nil || inst.foreign != "" || m.isHiddenLocked(inst) || m.isDisabledLocked(inst) {
			return
		}
		h := inst.history
		if inst.legacy || h == nil {
			h = m.history
		}
		if h == nil {
			return
		}
		samples := h.Since(time.Now().AddDate(0, -3, 0))
		for i := len(samples) - 1; i >= 0; i-- {
			if samples[i].Running {
				if at := time.UnixMilli(samples[i].T); at.After(bestAt) {
					best, bestAt = inst.id, at
				}
				break
			}
		}
	})
	if best != "" {
		return best
	}
	for _, p := range m.wakerPicksLocked() {
		return p.inst.id
	}
	return ""
}

// sleepRequest reads a /cmnd sleep request from the waker: signed with the
// secret the app gave it, recent, and not one already answered.
func (m *Manager) sleepRequest(b []byte) (mac net.HardwareAddr, nonce string, ok bool) {
	m.mu.Lock()
	secret := m.wk.file.Secret
	m.mu.Unlock()
	if mac, nonce, ok = wol.ParseSleep(b, secret, time.Now()); !ok {
		return nil, "", false
	}
	return mac, nonce, true
}

// sleepProblem says why a sleep request wasn't accepted ("" when the packet
// isn't one).
func (m *Manager) sleepProblem(b []byte) string {
	m.mu.Lock()
	secret := m.wk.file.Secret
	m.mu.Unlock()
	return wol.SleepProblem(b, secret, time.Now())
}

// sleepSeen is a /cmnd sleep request answered lately, and its answer
// (wol.SleepGoing or wol.SleepBusy), which each of its repeats gets too.
type sleepSeen struct {
	at     time.Time
	answer byte
}

// answerSleep tells the waker that sent a /cmnd sleep request what the
// app did (wol.SleepAnswer), so the person who asked sees it in Discord. It
// goes back to where the request came from; an older waker ignores it.
func (m *Manager) answerSleep(conn net.PacketConn, to net.Addr, nonce string, answer byte) {
	if to == nil || answer == 0 {
		return
	}
	m.mu.Lock()
	secret := m.wk.file.Secret
	m.mu.Unlock()
	if _, err := conn.WriteTo(wol.SleepAnswer(secret, nonce, answer), to); err != nil {
		m.log.Printf("answering a /cmnd sleep request: %v", err)
	}
}

// How often an ignored /cmnd sleep request is told in Discord: the waker
// repeats each request, and a wrong setup ignores every one.
const sleepPostEvery = 10 * time.Minute

// sleepIgnored tells the activity feed, at most once a minute, and the
// main Discord channel, less often, that a /cmnd sleep request came in and
// was left alone, and why: otherwise a request that goes nowhere looks like
// the app didn't hear it.
func (m *Manager) sleepIgnored(why string) {
	m.mu.Lock()
	if time.Since(m.wk.sleepIgnoredAt) < time.Minute {
		m.mu.Unlock()
		return
	}
	now := time.Now()
	m.wk.sleepIgnoredAt = now
	m.wk.file.LastSleep = &SleepHeard{At: now, Result: "ignored", Why: why}
	link := ""
	if now.Sub(m.wk.sleepPostedAt) >= sleepPostEvery {
		link = m.sleepLinkLocked()
		if link != "" {
			m.wk.sleepPostedAt = now
		}
	}
	m.mu.Unlock()
	m.saveWaker()
	m.addActivity("hibernate", "", "A /cmnd sleep request came in but was ignored: "+why+".")
	if link != "" {
		m.postSleepNote(link, "⚠️ A /cmnd sleep request reached the server computer but was ignored: "+discord.Escape(why)+".")
	}
}

// sleepLinkLocked is the channel the app's own /cmnd sleep posts go to: the
// main one, else the first starred game's ("" when there is neither).
func (m *Manager) sleepLinkLocked() string {
	if main := strings.TrimSpace(m.settings.DiscordWebhook); discord.Problem(main) == "" {
		return main
	}
	for _, p := range m.wakerPicksLocked() {
		if p.link != "" {
			return p.link
		}
	}
	return ""
}

// postSleepNote posts text about /cmnd sleep in the channel link.
func (m *Manager) postSleepNote(link, text string) {
	m.queueDiscord(discordPost{link: link, text: func() string { return text }, done: func(err error) {
		if err != nil {
			m.log.Printf("posting about /cmnd sleep in Discord: %v", err)
		}
	}})
}

// sleepFromDiscord handles /cmnd sleep: the computer goes to rest, as with the
// Sleep button, unless someone is playing (then the channels of the games
// that have players say so, and it stays awake: the panel's Sleep button
// puts it to sleep anyway). The waker repeats its request, which is
// answered once; each repeat gets the same answer, for the waker
// (wol.SleepGoing or wol.SleepBusy).
func (m *Manager) sleepFromDiscord(nonce string) byte {
	now := time.Now()
	m.mu.Lock()
	if m.wk.sleepNonces == nil {
		m.wk.sleepNonces = map[string]sleepSeen{}
	}
	for n, seen := range m.wk.sleepNonces {
		if now.Sub(seen.at) > 2*wol.SleepWindow {
			delete(m.wk.sleepNonces, n)
		}
	}
	if seen, done := m.wk.sleepNonces[nonce]; done {
		m.mu.Unlock()
		return seen.answer
	}
	type busy struct {
		name, link string
		players    int
	}
	var playing []busy
	m.eachInstance(func(inst *instance) {
		if r := inst.run; r != nil && !r.stopping {
			if n := len(r.state().Players); n > 0 {
				playing = append(playing, busy{inst.short(), m.wakerLinkLocked(inst), n})
			}
		}
	})
	answer, result := wol.SleepGoing, "sleep"
	if len(playing) > 0 {
		answer, result = wol.SleepBusy, "playing"
	}
	m.wk.sleepNonces[nonce] = sleepSeen{at: now, answer: answer}
	m.wk.file.LastSleep = &SleepHeard{At: now, Result: result}
	link := m.sleepLinkLocked()
	m.mu.Unlock()
	m.saveWaker()
	if len(playing) > 0 {
		names := make([]string, len(playing))
		total := 0
		for i, p := range playing {
			names[i] = p.name
			total += p.players
		}
		m.addActivity("hibernate", "", fmt.Sprintf("Someone asked from Discord (/cmnd sleep) to put the computer to sleep, but %d are playing (%s), so it stays awake.", total, strings.Join(names, ", ")))
		for _, p := range playing {
			if p.link == "" {
				continue
			}
			text := fmt.Sprintf("🙅 Not going to sleep: %s %s playing on **%s**. Ask again once they've left.",
				countPeople(p.players), map[bool]string{true: "is", false: "are"}[p.players == 1], discord.Escape(p.name))
			m.queueDiscord(discordPost{link: p.link, text: func() string { return text }, done: func(err error) {
				if err != nil {
					m.log.Printf("posting why the computer didn't sleep in Discord: %v", err)
				}
			}})
		}
		return answer
	}
	m.log.Printf("going to rest: asked from Discord (/cmnd sleep)")
	// Said first, so it's in the channel before the games' stopped posts
	// and the day's recap; the rest waits for them all to go out.
	if link != "" {
		m.postSleepNote(link, sleepingText)
	}
	m.go_(func() {
		if err := m.Hibernate("Someone asked from Discord (/cmnd sleep)."); err != nil {
			m.log.Printf("resting for /cmnd sleep: %v", err)
			m.addActivity("hibernate", "", "Someone asked from Discord (/cmnd sleep) to put the computer to sleep, but it couldn't: "+sentence(err.Error()))
			if link != "" {
				m.postSleepNote(link, "😕 The server computer couldn't go to sleep: "+discord.Escape(sentence(err.Error())))
			}
		}
	})
	return answer
}

// sleepingText is the app's post when /cmnd sleep puts the computer to sleep.
const sleepingText = "💤 Going to sleep now: someone asked with /cmnd sleep. /cmnd wake brings it back."

// countPeople says how many: "1 person", "3 people".
func countPeople(n int) string {
	if n == 1 {
		return "1 person"
	}
	return fmt.Sprintf("%d people", n)
}

// startFromRequest starts a game for a Discord request: stream A's
// startFromWake (resume.go), which starts only that game through the one
// start path (startGameWith, with its memory check) and cancels a resume
// still to come. Tests replace it.
var startFromRequest = func(m *Manager, id, tag string) error {
	return m.startFromWake(id, tag)
}

// wakeRepeats is how long after a request's first packet its repeats may
// still come: the waker sends one every 10 s for 3 minutes. A request kept
// while its game was busy gets one last try after it. Tests shorten it.
var wakeRepeats = 3*time.Minute + 15*time.Second

// errStillStopping is why a request that came while its game was stopping
// didn't start it, when the game still hadn't stopped after the repeats.
var errStillStopping = errors.New("It was still saving and shutting down. Ask again in a minute.")

// wakeSignal handles a wake packet that names no game. With a tag, it is a
// Discord request from an older waker, which only knew the legacy game:
// that game starts, as always. Without one it is the KVM's own Wake-on-LAN
// button (or another device): the games that ran before the computer slept
// start again, if they haven't yet (stream A's resumeNow); otherwise it
// only keeps the computer awake (decided: the button starts what ran
// before; if nothing did, it just wakes).
func (m *Manager) wakeSignal(tag string) {
	if tag != "" {
		m.wakeGame(m.legacyID, tag)
		return
	}
	m.mu.Lock()
	// Someone wants to play. The observers (hooks.go) hear of it too.
	m.machineIdleSince = time.Now()
	m.observeLocked(func(o observer) { o.onWake(wakeUntagged) })
	m.mu.Unlock()
	m.holdAwake()
	m.resumeNow()
}

// wakeGame handles a Discord request's wake packet for the instance id. It
// starts that game only, and only once per request: the waker repeats its
// packet with the same tag for a few minutes, so if someone stops the game
// on purpose meanwhile, it stays stopped. A request heard while the game
// can't start yet (a job of its own, or it's stopping) is kept, so a repeat
// starts it once it can; when the repeats are over the app tries once more
// and says in the game's channel why not, if it still can't. Any other
// refusal (memory short, turned off, not installed) is answered there at
// once (wakeReply).
func (m *Manager) wakeGame(id, tag string) {
	inst, err := m.instanceByID(id)
	if err != nil || inst.srv == nil || inst.foreign != "" {
		// A newer copy's game, or one removed since: the copy that runs it
		// starts it (after a rollback, this one reinstalls its own waker
		// within 90 s of starting).
		m.log.Printf("a wake signal asked for %q, which this copy of the app doesn't run", id)
		return
	}
	now := time.Now()
	m.mu.Lock()
	// Someone wants to play, and asked from Discord: the resume after a
	// wake leaves the games alone, as this request starts only its own
	// (4.7). The observers (hooks.go) hear of it too.
	m.machineIdleSince = now
	m.wakeAsked = now
	m.observeLocked(func(o observer) { o.onWake(wakeTagged) })
	m.cancelResumeLocked()
	if m.wakeTags == nil {
		m.wakeTags = map[string]string{}
	}
	done := m.wakeTags[id] == tag // met or answered already: its repeats do nothing
	if m.isHiddenLocked(inst) {
		// Removed from the panel (I1): nothing starts it, and it has no
		// command; an older waker's /valheim may still ask.
		m.mu.Unlock()
		m.log.Printf("a wake signal asked for %s, which is removed from the panel", inst.short())
		return
	}
	if !done && m.isDisabledLocked(inst) {
		// Turned off (8.3): it has no command either, but a request from
		// before that, or from an older waker, is told why.
		m.wakeTags[id] = tag
		m.mu.Unlock()
		m.holdAwake()
		m.wakeReply(inst, fmt.Errorf("%s is turned off on its Settings tab.", inst.short()))
		return
	}
	run := inst.run
	busy := m.busyJobLocked(inst) != nil
	steady := run != nil && !run.stopping && !busy // it's already up, or on its way up
	var post discordPost
	var online bool
	if !done && steady {
		m.wakeTags[id] = tag // met: it's up, or on its way up
		online = m.metLocked(inst, &post)
	}
	start := !done && run == nil && !busy
	keep := !done && !start && !steady
	m.mu.Unlock()
	m.holdAwake()
	switch {
	case online:
		m.queueDiscord(post)
	case keep:
		m.keepRequest(inst, tag)
	case start:
		m.startForRequest(inst, tag, false)
	}
}

// metLocked notes a request met by a game that is already running: when
// it's online, post says so in its channel (online reports that); while
// it's starting, its online post will tell the channel once it's ready.
func (m *Manager) metLocked(inst *instance, post *discordPost) (online bool) {
	if run := inst.run; run != nil && run.ready {
		if *post, online = m.alreadyOnlinePostLocked(inst, run); online {
			return true
		}
	}
	m.askedLocked(inst)
	return false
}

// askedLocked notes that a Discord request asked for the instance's
// current start or run.
func (m *Manager) askedLocked(inst *instance) {
	if m.wk.asked == nil {
		m.wk.asked = map[string]bool{}
	}
	m.wk.asked[inst.id] = true
	// A start quick enough to be ready before this mark was made posts its
	// online message now (announceLocked posts it once).
	if run := inst.run; run != nil && run.ready {
		if post, ok := m.announceLocked(run); ok {
			m.queueDiscord(post)
			go m.saveRunInfo(run)
		}
	}
}

// startForRequest starts inst for the request tag. last is the try after
// the waker's repeats are over: a game that is still busy is then answered
// rather than kept.
func (m *Manager) startForRequest(inst *instance, tag string, last bool) {
	m.mu.Lock()
	stopping := inst.run != nil && inst.run.stopping
	before := inst.job // to tell the start job this makes from an older one
	m.mu.Unlock()
	var err error
	if stopping {
		err = errStillStopping
	} else {
		err = startFromRequest(m, inst.id, tag)
	}
	var be *BusyError
	var post discordPost
	var failed error // the start this made has failed already
	online := false
	m.mu.Lock()
	if m.wakeTags == nil {
		m.wakeTags = map[string]string{}
	}
	switch {
	case err == nil && inst.job == before && inst.run != nil && !inst.run.stopping:
		// startFromWake found it up already and started nothing (it came
		// up while the request was kept): met, as a repeat would be.
		m.wakeTags[inst.id] = tag
		online = m.metLocked(inst, &post)
		m.mu.Unlock()
		if online {
			m.queueDiscord(post)
		}
		return
	case err == nil:
		m.wakeTags[inst.id] = tag
		if j := inst.job; j != before && j != nil && j.Kind == "start" && j.Finished != nil && inst.run == nil {
			// The start job this made ended before it could be marked as
			// asked for from Discord (it can fail within a moment, a port
			// in use, say), so onJob didn't answer it: answer it here.
			if j.Error != "" {
				failed = errors.New(j.Error)
			}
			break
		}
		m.askedLocked(inst)
	case !errors.Is(err, errStillStopping) && (inst.run != nil && !inst.run.stopping || running(inst.job) && inst.job.Kind == "start"):
		// It was started meanwhile (a repeat got there first, or someone
		// pressed Start): the request is met all the same.
		m.wakeTags[inst.id] = tag
		online = m.metLocked(inst, &post)
		m.mu.Unlock()
		if online {
			m.queueDiscord(post)
		}
		return
	case !last && (errors.As(err, &be) || errors.Is(err, errStillStopping)):
		m.mu.Unlock()
		m.keepRequest(inst, tag)
		return
	default:
		m.wakeTags[inst.id] = tag // answered: its repeats do nothing more
	}
	m.mu.Unlock()
	if err != nil {
		m.wakeReply(inst, err)
		return
	}
	text := fmt.Sprintf("Starting %s: someone asked for it from Discord (/%s).", inst.short(), commandOf(inst))
	if inst.legacy {
		text = "Starting the server: someone asked for it from Discord (/valheim) or with Wake-on-LAN." // as always
	}
	m.addGameActivity(activityGame(inst), "info", "", text)
	if failed != nil {
		m.wakeReply(inst, failed)
	}
}

// commandOf is the game's slash command: its own, or its id.
func commandOf(inst *instance) string {
	if inst.info.Command != "" {
		return inst.info.Command
	}
	return inst.info.ID
}

// keepRequest keeps a request that came while its game couldn't start yet.
// The waker's repeats may still start it; once they're over, if none has,
// the app tries once more and answers in the game's channel if it still
// can't start (startForRequest with last).
func (m *Manager) keepRequest(inst *instance, tag string) {
	m.mu.Lock()
	if m.wk.kept == nil {
		m.wk.kept = map[string]string{}
	}
	armed := m.wk.kept[inst.id] == tag
	m.wk.kept[inst.id] = tag
	ctx := m.ctx
	m.mu.Unlock()
	if armed || ctx == nil {
		return
	}
	last := time.After(wakeRepeats) // read here, by the caller, not in the goroutine (tests change it)
	go func() {
		defer m.recoverPanic()
		select {
		case <-ctx.Done():
			return
		case <-last:
		}
		m.mu.Lock()
		open := m.wk.kept[inst.id] == tag && m.wakeTags[inst.id] != tag
		if m.wk.kept[inst.id] == tag {
			delete(m.wk.kept, inst.id)
		}
		m.mu.Unlock()
		if open && ctx.Err() == nil {
			m.startForRequest(inst, tag, true)
		}
	}()
}
