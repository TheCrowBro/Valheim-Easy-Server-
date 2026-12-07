package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"valheim-easy-server/internal/config"
	"valheim-easy-server/internal/game"
	"valheim-easy-server/internal/manager"
	"valheim-easy-server/internal/platform"
	"valheim-easy-server/internal/stats"
	"valheim-easy-server/internal/worlds"
)

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.index)
	mux.Handle("GET /assets/", s.static())
	for _, rt := range s.apiRoutes() {
		mux.HandleFunc(rt.pattern, rt.handler)
	}
	return Protect(mux)
}

// Protect wraps the panel's routes in what keeps other websites out
// (guard) and the security headers every answer carries. The app's own
// routes go through it, and so does internal/web/devfixtures, the
// development stand-in that answers the panel from recorded answers, so a
// panel page that the app would refuse (a change without the X-VES
// header, say) is refused there too.
func Protect(h http.Handler) http.Handler { return securityHeaders(guard(h)) }

// apiRoutes are every route under /api/: the old panel's, then the new
// panel's (gameroutes.go and approutes.go). They are all under /api/, so
// guard checks each of them the same way.
func (s *Server) apiRoutes() []route {
	return append(s.oldRoutes(), s.newRoutes()...)
}

// Patterns are the ServeMux patterns of every API route ("GET
// /api/status", "POST /api/games/{id}/start", ...). internal/web/devfixtures
// answers exactly these, so a panel page that asks for a route the app
// doesn't have fails there as it would in the app, and its tests check
// that it has a recorded answer for every one the panel reads.
func Patterns() []string {
	// The handlers are only listed, never called, so no manager is needed.
	var s Server
	var out []string
	for _, rt := range s.apiRoutes() {
		out = append(out, rt.pattern)
	}
	return out
}

// oldRoutes are the routes of the old panel (bed004b's api.go, which an
// open page keeps calling across an update), each for the legacy game.
// They answer exactly as they always have (TestLegacyRoutes).
func (s *Server) oldRoutes() []route {
	return []route{
		{"GET /api/status", s.status},
		{"POST /api/server/start", s.act(func(r *http.Request) error { return s.m.StartServer() })},
		{"POST /api/server/stop", s.act(func(r *http.Request) error { return s.m.StopServer() })},
		{"POST /api/server/restart", s.act(func(r *http.Request) error { return s.m.RestartServer() })},
		{"POST /api/server/force-stop", s.act(func(r *http.Request) error { return s.m.ForceStop() })},
		{"POST /api/server/install", s.install},
		{"POST /api/job/cancel", s.act(func(r *http.Request) error { return s.m.CancelJob() })},
		{"POST /api/power/hibernate", s.act(func(r *http.Request) error { return s.m.Hibernate("") })},
		{"POST /api/power/keep-awake", s.act(func(r *http.Request) error { s.m.KeepAwake(); return nil })},
		{"POST /api/power/enable-hibernate", s.act(func(r *http.Request) error { return s.m.EnableHibernation() })},
		{"POST /api/power/enable-wake-on-lan", s.act(func(r *http.Request) error { return s.m.EnableWakeOnLAN() })},

		{"GET /api/worlds", s.worlds},
		{"POST /api/worlds/select", s.selectWorld},
		{"POST /api/worlds/create", s.createWorld},
		{"POST /api/worlds/options", s.worldOptions},
		{"POST /api/worlds/mods", s.worldMods},
		{"POST /api/worlds/rename", s.renameWorld},
		{"POST /api/worlds/delete", s.worldAction(func(name, _ string) error { return s.m.DeleteWorld(name) })},
		{"POST /api/worlds/backup", s.worldAction(func(name, _ string) error { return s.m.BackupWorld(name) })},
		{"POST /api/worlds/restore", s.worldAction(func(name, id string) error { return s.m.RestoreWorld(name, id) })},
		{"GET /api/worlds/download", s.downloadWorld},
		{"GET /api/worlds/backup-download", s.downloadBackup},
		{"POST /api/uploads", s.newUpload},
		{"POST /api/uploads/{id}/files", s.uploadFiles},
		{"POST /api/uploads/{id}/scan", s.scanUpload},
		{"POST /api/uploads/{id}/import", s.importUpload},
		{"DELETE /api/uploads/{id}", s.discardUpload},
		{"GET /api/local-worlds", s.localWorlds},
		{"POST /api/local-worlds/import", s.importLocal},

		{"GET /api/settings", s.getSettings},
		{"POST /api/settings", s.saveSettings},
		{"POST /api/discord/test", s.testDiscord},
		{"GET /api/jetkvm", s.jetkvm},
		{"POST /api/jetkvm/install", s.installWaker},
		{"POST /api/jetkvm/remove", s.removeWaker},
		{"POST /api/jetkvm/post", s.postWakerLink},
		{"POST /api/app/update", s.updateApp},
		{"GET /api/lists", s.getLists},
		{"POST /api/lists", s.saveList},
		{"GET /api/players", s.players},
		{"GET /api/records", s.records},

		{"GET /api/stats", s.stats},
		{"POST /api/stats/reset", s.act(func(r *http.Request) error { s.m.ResetStats(); return nil })},
		{"GET /api/logs", s.logs},
		{"GET /api/logs/download", s.downloadLog},

		{"POST /api/system/firewall", s.act(func(r *http.Request) error { return s.m.FixFirewall() })},
		{"POST /api/system/open-folder", s.openFolder},
		{"POST /api/system/launch-on-login", s.launchOnLogin},
		{"POST /api/system/quit", s.quitApp},
	}
}

// --- helpers ------------------------------------------------------------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

// fail turns an error into a response the panel can show:
// {error, fields?, action?, data?} (spec 6.2), with 409 when another job
// is in the way and 400 otherwise.
func fail(w http.ResponseWriter, err error) {
	var fe config.FieldErrors
	var gfe game.FieldErrors
	var ae *manager.ActionError
	var be *manager.BusyError
	switch {
	case errors.As(err, &fe):
		// The messages themselves, not just "check the highlighted
		// settings": most pages that get these (Worlds, Start on Home)
		// have no settings to highlight, and some fields, such as the
		// world name, have no box on the Settings page either.
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": fe.Error(), "fields": fe})
	case errors.As(err, &gfe):
		// The same for the new routes, whose keys also say the scope
		// ("server.password", "newWorld.seed"), so one form can hold the
		// fields of several scopes.
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": gfe.Error(), "fields": gfe})
	case errors.As(err, &ae):
		body := map[string]any{"error": ae.Msg, "action": ae.Action}
		if ae.Data != nil {
			// What the next step needs, such as the running games a
			// memory warning offers to stop (manager.MemoryShort). It is
			// only written when there is some, so the old routes' answers
			// keep exactly the keys they had.
			body["data"] = ae.Data
		}
		writeJSON(w, http.StatusBadRequest, body)
	case errors.As(err, &be):
		writeErr(w, http.StatusConflict, be.Error())
	default:
		writeErr(w, http.StatusBadRequest, err.Error())
	}
}

func readJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("the request couldn't be read: %v", err)
	}
	return nil
}

func ok(w http.ResponseWriter) { writeJSON(w, http.StatusOK, map[string]any{"ok": true}) }

// act wraps a simple action with no input.
func (s *Server) act(fn func(r *http.Request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := fn(r); err != nil {
			fail(w, err)
			return
		}
		ok(w)
	}
}

// --- status & server ---------------------------------------------------

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.m.Status())
}

func (s *Server) install(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Repair bool `json:"repair"`
	}
	if err := readJSON(r, &body); err != nil {
		fail(w, err)
		return
	}
	if err := s.m.InstallServer(body.Repair); err != nil {
		fail(w, err)
		return
	}
	ok(w)
}

// --- worlds -----------------------------------------------------------------

func (s *Server) worlds(w http.ResponseWriter, r *http.Request) {
	v, err := s.m.Worlds()
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) selectWorld(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name    string `json:"name"`
		Restart bool   `json:"restart"`
	}
	if err := readJSON(r, &body); err != nil {
		fail(w, err)
		return
	}
	if err := s.m.SelectWorld(body.Name, body.Restart); err != nil {
		fail(w, err)
		return
	}
	ok(w)
}

func (s *Server) createWorld(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name    string              `json:"name"`
		Options config.WorldOptions `json:"options"`
		Restart bool                `json:"restart"`
	}
	if err := readJSON(r, &body); err != nil {
		fail(w, err)
		return
	}
	if err := s.m.CreateWorld(body.Name, body.Options, body.Restart); err != nil {
		fail(w, err)
		return
	}
	ok(w)
}

func (s *Server) worldOptions(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name    string              `json:"name"`
		Options config.WorldOptions `json:"options"`
	}
	if err := readJSON(r, &body); err != nil {
		fail(w, err)
		return
	}
	if msg := config.WorldNameProblem(body.Name); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	if err := s.m.SetWorldOptions(body.Name, body.Options); err != nil {
		fail(w, err)
		return
	}
	ok(w)
}

func (s *Server) worldMods(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string   `json:"name"`
		Mods []string `json:"mods"`
	}
	if err := readJSON(r, &body); err != nil {
		fail(w, err)
		return
	}
	if msg := config.WorldNameProblem(body.Name); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	if err := s.m.SetWorldMods(body.Name, body.Mods); err != nil {
		fail(w, err)
		return
	}
	ok(w)
}

func (s *Server) renameWorld(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name    string `json:"name"`
		NewName string `json:"newName"`
	}
	if err := readJSON(r, &body); err != nil {
		fail(w, err)
		return
	}
	if err := s.m.RenameWorld(body.Name, body.NewName); err != nil {
		fail(w, err)
		return
	}
	ok(w)
}

func (s *Server) worldAction(fn func(name, id string) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name     string `json:"name"`
			BackupID string `json:"backupId"`
		}
		if err := readJSON(r, &body); err != nil {
			fail(w, err)
			return
		}
		if msg := config.WorldNameProblem(body.Name); msg != "" {
			writeErr(w, http.StatusBadRequest, msg)
			return
		}
		if err := fn(body.Name, body.BackupID); err != nil {
			fail(w, err)
			return
		}
		ok(w)
	}
}

func attachment(w http.ResponseWriter, name string) {
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("Cache-Control", "no-store")
}

// downloadWorld packs a world into a zip first, so problems are reported
// properly and the browser knows the size (for its progress bar).
func (s *Server) downloadWorld(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if msg := config.WorldNameProblem(name); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	path, filename, err := s.m.PrepareDownload(name)
	sendWorldZip(w, r, path, filename, err)
}

// sendWorldZip sends the zip a world download was packed into (or the
// error that stopped it), then deletes it: it was made only for this.
func sendWorldZip(w http.ResponseWriter, r *http.Request, path, filename string, err error) {
	if err != nil {
		fail(w, err)
		return
	}
	defer os.Remove(path)
	f, err := os.Open(path)
	if err != nil {
		fail(w, err)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		fail(w, err)
		return
	}
	attachment(w, filename)
	http.ServeContent(w, r, filename, st.ModTime(), f)
}

func (s *Server) downloadBackup(w http.ResponseWriter, r *http.Request) {
	name, id := r.URL.Query().Get("name"), r.URL.Query().Get("id")
	if msg := config.WorldNameProblem(name); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	s.sendBackup(w, name, id, func(out io.Writer) error { return s.m.ExportBackup(out, name, id) })
}

// sendBackup sends one of a world's backups as a zip, written by export as
// it is read.
func (s *Server) sendBackup(w http.ResponseWriter, name, id string, export func(io.Writer) error) {
	out := &lazyAttachment{w: w, name: name + " backup.zip"}
	if err := export(out); err != nil {
		if !out.started {
			fail(w, err) // e.g. the backup was deleted: say so, not an empty zip
			return
		}
		s.log.Printf("download backup %s/%s: %v", name, id, err)
		// Part of the zip has been sent, so it's too late to report an
		// error. Cut the connection instead of ending the response
		// normally, so the browser sees a failed download rather than
		// saving a broken zip. net/http doesn't log this panic.
		panic(http.ErrAbortHandler)
	}
}

// lazyAttachment makes a response a download when the first bytes are
// written, so an error before then can still be reported as one.
type lazyAttachment struct {
	w       http.ResponseWriter
	name    string
	started bool
}

func (a *lazyAttachment) Write(p []byte) (int, error) {
	if !a.started {
		a.started = true
		attachment(a.w, a.name)
	}
	return a.w.Write(p)
}

func (s *Server) newUpload(w http.ResponseWriter, r *http.Request) {
	u, err := s.m.NewUpload()
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": u.ID})
}

// uploadFiles receives files as multipart form data, streaming each one to
// disk so even large worlds don't need much memory. The file name may
// include folders (when a whole world folder was chosen).
func (s *Server) uploadFiles(w http.ResponseWriter, r *http.Request) {
	receiveFiles(w, r, func() (*worlds.Upload, error) { return s.m.Upload(r.PathValue("id")) })
}

// receiveFiles streams the request's files into the upload that find
// returns (the legacy game's, or one game's on the new routes).
func receiveFiles(w http.ResponseWriter, r *http.Request, find func() (*worlds.Upload, error)) {
	u, err := find()
	if err != nil {
		fail(w, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, worlds.MaxUploadBytes)
	mr, err := r.MultipartReader()
	if err != nil {
		writeErr(w, http.StatusBadRequest, "The upload couldn't be read.")
		return
	}
	count := 0
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			writeErr(w, http.StatusBadRequest, "The upload was interrupted. Please try again.")
			return
		}
		name := rawFileName(part.Header.Get("Content-Disposition"))
		if name == "" {
			part.Close()
			continue
		}
		if err := u.AddFile(name, part); err != nil {
			part.Close()
			fail(w, err)
			return
		}
		part.Close()
		count++
	}
	writeJSON(w, http.StatusOK, map[string]any{"files": count})
}

// rawFileName reads the file name from a part header, keeping any folder
// part (Go's Part.FileName would drop it).
func rawFileName(cd string) string {
	_, params, err := mime.ParseMediaType(cd)
	if err != nil {
		return ""
	}
	if v := params["filename"]; v != "" {
		if dec, err := url.PathUnescape(v); err == nil && strings.Contains(v, "%") {
			return dec
		}
		return v
	}
	return ""
}

func (s *Server) scanUpload(w http.ResponseWriter, r *http.Request) {
	cands, err := s.m.FinishUpload(r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"candidates": cands})
}

func (s *Server) importUpload(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Choices []worlds.Choice `json:"choices"`
	}
	if err := readJSON(r, &body); err != nil {
		fail(w, err)
		return
	}
	job, err := s.m.ImportUpload(r.PathValue("id"), body.Choices)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "job": job})
}

func (s *Server) discardUpload(w http.ResponseWriter, r *http.Request) {
	s.m.DiscardUpload(r.PathValue("id"))
	ok(w)
}

func (s *Server) localWorlds(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"candidates": s.m.LocalWorlds()})
}

func (s *Server) importLocal(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Choices []worlds.Choice `json:"choices"`
	}
	if err := readJSON(r, &body); err != nil {
		fail(w, err)
		return
	}
	job, err := s.m.ImportLocal(body.Choices)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "job": job})
}

// --- settings ---------------------------------------------------------------

type settingsView struct {
	Settings      config.Settings     `json:"settings"`
	Presets       []string            `json:"presets"`
	Modifiers     map[string][]string `json:"modifiers"`
	ModifierOrder []string            `json:"modifierOrder"`
	Keys          []string            `json:"keys"`
	Paths         config.Paths        `json:"paths"`
	LaunchOnLogin bool                `json:"launchOnLogin"`
	Version       string              `json:"version"` // this app's
}

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) {
	v := settingsView{
		Settings:      s.m.Settings(),
		Presets:       config.Presets,
		Modifiers:     config.Modifiers,
		ModifierOrder: config.ModifierOrder,
		Keys:          config.Keys,
		Paths:         s.m.Paths(),
		Version:       s.version,
	}
	v.LaunchOnLogin, _ = platform.LaunchOnLogin()
	v.Settings.DiscordBotToken = "" // it stays in the app; the Discord start setup says whether there is one
	writeJSON(w, http.StatusOK, v)
}

// updateApp checks GitHub for a newer build of the app, and installs it
// when asked to.
func (s *Server) updateApp(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Install bool `json:"install"`
	}
	if err := readJSON(r, &body); err != nil {
		fail(w, err)
		return
	}
	if err := s.m.CheckForUpdate(body.Install); err != nil {
		fail(w, err)
		return
	}
	ok(w)
}

// testDiscord posts a test message with the webhook link from the form.
// The old panel sends only {webhook}, which is tested as today's main
// channel; the new one may add the instance whose channel it is, so the
// message is worded for that game.
func (s *Server) testDiscord(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Webhook string `json:"webhook"`
		Game    string `json:"game"`
	}
	if err := readJSON(r, &body); err != nil {
		fail(w, err)
		return
	}
	if err := s.m.TestGameDiscord(body.Webhook, body.Game); err != nil {
		fail(w, err)
		return
	}
	ok(w)
}

// --- starting the server from Discord -----------------------------------------

// jetkvm is how starting the server from Discord is set up; ?live=1 asks
// the JetKVM how the waker is doing first.
func (s *Server) jetkvm(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.m.WakerView(r.URL.Query().Get("live") == "1"))
}

func (s *Server) installWaker(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Address string `json:"address"`
		Token   string `json:"token"`
		Trust   bool   `json:"trust"` // the JetKVM's identity changed, and that's expected
	}
	if err := readJSON(r, &body); err != nil {
		fail(w, err)
		return
	}
	if err := s.m.InstallWaker(body.Address, body.Token, body.Trust); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.m.WakerView(false))
}

func (s *Server) removeWaker(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Force bool `json:"force"` // turn it off here even if the JetKVM can't be reached
	}
	if err := readJSON(r, &body); err != nil {
		fail(w, err)
		return
	}
	if err := s.m.RemoveWaker(body.Force); err != nil {
		fail(w, err)
		return
	}
	ok(w)
}

func (s *Server) postWakerLink(w http.ResponseWriter, r *http.Request) {
	var body struct {
		What string `json:"what"` // "invite" or "key"
	}
	if err := readJSON(r, &body); err != nil {
		fail(w, err)
		return
	}
	if err := s.m.PostWakerLink(body.What); err != nil {
		fail(w, err)
		return
	}
	ok(w)
}

func (s *Server) saveSettings(w http.ResponseWriter, r *http.Request) {
	var in config.Settings
	if err := readJSON(r, &in); err != nil {
		fail(w, err)
		return
	}
	if err := s.m.UpdateSettings(in); err != nil {
		fail(w, err)
		return
	}
	ok(w)
}

func (s *Server) getLists(w http.ResponseWriter, r *http.Request) {
	lists, err := s.m.Lists()
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, lists)
}

func (s *Server) saveList(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Kind config.ListKind `json:"kind"`
		IDs  []string        `json:"ids"`
	}
	if err := readJSON(r, &body); err != nil {
		fail(w, err)
		return
	}
	if err := s.m.SetList(body.Kind, body.IDs); err != nil {
		fail(w, err)
		return
	}
	ok(w)
}

func (s *Server) players(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"players": s.m.KnownPlayers()})
}

// records are for "today", "week" or "all" (the default).
func (s *Server) records(w http.ResponseWriter, r *http.Request) {
	period := r.URL.Query().Get("period")
	if period == "" {
		period = "all"
	}
	sum, err := s.m.Records(period)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sum)
}

// --- stats & logs -------------------------------------------------------

var ranges = map[string]time.Duration{
	"15m": 15 * time.Minute, "1h": time.Hour, "6h": 6 * time.Hour, "24h": 24 * time.Hour,
}

func (s *Server) stats(w http.ResponseWriter, r *http.Request) {
	d := statsRange(r)
	now := time.Now()
	s.writeStats(w, now, d, s.m.History(now.Add(-d)), s.m.ByPlayers())
}

// statsRange is the time a Stats page asks about: ?range= 15m, 1h, 6h or
// 24h; an hour when it says none of those.
func statsRange(r *http.Request) time.Duration {
	d, okRange := ranges[r.URL.Query().Get("range")]
	if !okRange {
		d = time.Hour
	}
	return d
}

// writeStats answers a Stats page: the readings of the last d before now
// (at most 360 of them, for the charts), how long the server ran in that
// time, its usage by the number of players on, and this computer.
func (s *Server) writeStats(w http.ResponseWriter, now time.Time, d time.Duration, raw []stats.Sample, byPlayers stats.Summary) {
	samples := stats.Downsample(raw, 360)
	if samples == nil {
		samples = []stats.Sample{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"samples":        samples,
		"runningSeconds": runningSeconds(raw, now),
		"rangeSeconds":   d.Seconds(),
		"byPlayers":      byPlayers,
		"machine":        s.m.Machine(),
	})
}

// maxReadingGap is the longest a reading stands for. Readings are taken
// every few seconds (every 30 seconds in the history kept from before the
// app last started), and none while the computer sleeps or the app is
// closed.
const maxReadingGap = time.Minute

// runningSeconds works out how long the server ran from the readings: each
// one taken while it ran counts until the next, up to maxReadingGap.
// Counting readings instead would leave out the time the computer slept
// (when the server is always stopped), and give the sparser older readings
// too little weight.
func runningSeconds(samples []stats.Sample, now time.Time) float64 {
	var total time.Duration
	for i, s := range samples {
		if !s.Running {
			continue
		}
		end := now.UnixMilli()
		if i+1 < len(samples) {
			end = samples[i+1].T
		}
		gap := time.Duration(end-s.T) * time.Millisecond
		total += max(0, min(gap, maxReadingGap))
	}
	return total.Seconds()
}

func (s *Server) logs(w http.ResponseWriter, r *http.Request) {
	after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	lines, last := s.m.Logs(after, 1000)
	writeLogs(w, lines, last)
}

// writeLogs answers a Log page: the lines after the one it last had, and
// the number of the last one, which it asks after next time.
func writeLogs(w http.ResponseWriter, lines []manager.LogLine, last int64) {
	if lines == nil {
		lines = []manager.LogLine{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"lines": lines, "last": last})
}

func (s *Server) downloadLog(w http.ResponseWriter, r *http.Request) {
	sendLog(w, s.m.CurrentLogPath())
}

// sendLog sends a server's log file as a download.
func sendLog(w http.ResponseWriter, path string) {
	f, err := os.Open(path)
	if path == "" || err != nil {
		writeErr(w, http.StatusNotFound, "There's no server log yet.")
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filepath.Base(path)}))
	io.Copy(w, f)
}

// --- this computer ---------------------------------------------------------

func (s *Server) openFolder(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Which string `json:"which"`
	}
	if err := readJSON(r, &body); err != nil {
		fail(w, err)
		return
	}
	p := s.m.Paths()
	dirs := map[string]string{"worlds": p.Worlds, "backups": p.Backups, "logs": p.Logs, "server": p.Server, "data": p.Data, "saves": p.Save}
	dir, okDir := dirs[body.Which]
	if !okDir {
		writeErr(w, http.StatusBadRequest, "That folder is not recognised.")
		return
	}
	if err := platform.OpenFolder(dir); err != nil {
		fail(w, err)
		return
	}
	ok(w)
}

func (s *Server) launchOnLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := readJSON(r, &body); err != nil {
		fail(w, err)
		return
	}
	if err := s.m.SetLaunchOnLogin(body.Enabled); err != nil {
		fail(w, err)
		return
	}
	ok(w)
}

func (s *Server) quitApp(w http.ResponseWriter, r *http.Request) {
	var body struct {
		StopServer bool `json:"stopServer"`
	}
	if err := readJSON(r, &body); err != nil {
		fail(w, err)
		return
	}
	ok(w)
	if s.quit != nil {
		go s.quit(body.StopServer)
	}
}
