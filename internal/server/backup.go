package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/backup"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/jobs"
	"github.com/grodt-app/grodt/internal/plugins"
)

// The backup settings, the passphrase, the Backups screen and plugin destinations, for users.

// backupDestinations returns the installation's backup locations and the rows stored for them: the local folder first,
// then those of the plugins a user enabled, as their manifests are now, by plugin and destination id.
func (s *Server) backupDestinations(ctx context.Context) ([]backup.DestinationEntry, []backup.Location, error) {
	locations, err := backup.LoadLocations(ctx, s.db)
	if err != nil {
		return nil, nil, err
	}
	settings, err := backup.LoadLocationSettings(ctx, s.db)
	if err != nil {
		return nil, nil, err
	}
	snap := s.snapshot()
	state := func(plugin string) (needsSetup, running bool, reason *string) {
		needsSetup = snap.NeedsSetup(plugin)
		running = s.host.Running(plugin)
		if !running {
			_, reason = s.host.Status(plugin)
		}
		return
	}
	all := backup.Destinations(backup.Local{Dir: s.backupDir, Now: s.now}, snap.Enabled(), locations, settings, state, s.callInstallation)
	return all, locations, nil
}

// enabledBackupDestinations are the backup destinations that are on, each with its keep count, for the backup job.
func (s *Server) enabledBackupDestinations(ctx context.Context) ([]backup.EnabledDestination, error) {
	all, _, err := s.backupDestinations(ctx)
	if err != nil {
		return nil, err
	}
	return backup.EnabledDestinations(all), nil
}

// syncBackupSchedule writes the backup job's schedule and time zone from the backup settings, in q.
func (s *Server) syncBackupSchedule(ctx context.Context, q backup.Querier) error {
	return backup.SyncSchedule(ctx, q, s.jobs)
}

// syncBackupScheduleLater is syncBackupSchedule after a write that has succeeded, which a failure here does not undo:
// it is only logged, and the next start writes the schedule again.
func (s *Server) syncBackupScheduleLater(ctx context.Context) {
	if err := s.syncBackupSchedule(ctx, s.db); err != nil {
		slog.Warn("backup: writing the backup job's schedule failed", "err", err)
	}
}

// postBackupRun is "Back up now" on the Backups screen, as POST /backup/run: a manual backup, stored in the locations
// the body names, or in every location that is on when it names none.
func (s *Server) postBackupRun(w http.ResponseWriter, r *http.Request) error {
	var req api.BackupRunStart
	if err := decodeOptionalBody(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	var ids []string
	if len(req.Locations) > 0 {
		on, err := s.enabledBackupDestinations(ctx)
		if err != nil {
			return err
		}
		for _, id := range req.Locations {
			if slices.Contains(ids, id) {
				continue
			}
			if !slices.ContainsFunc(on, func(d backup.EnabledDestination) bool { return d.ID == id }) {
				return invalid(map[string]string{"locations": "Choose locations that are on."})
			}
			ids = append(ids, id)
		}
	}
	args, err := json.Marshal(backup.RunArgs{Manual: true, Destinations: ids})
	if err != nil {
		return err
	}
	u := currentUser(r)
	run, created, err := s.jobs.Start(ctx, "backup", u.ID, args)
	return writeJobRun(w, run, created, err)
}

// getBackupsScreen answers the Backups screen.
func (s *Server) getBackupsScreen(w http.ResponseWriter, r *http.Request) error {
	out, err := s.backupsScreen(r.Context(), currentUser(r))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// passphraseReplaced is the answer to confirming an id that a newer passphrase replaced.
const passphraseReplaced = "This passphrase was replaced: generate a new one."

// errPassphraseChanged is a write refused under the settings' lock: the passphrase it relied on is gone, or one that
// must stay would be removed.
var errPassphraseChanged = errors.New("the passphrase is needed")

// putBackupSettings saves the backup settings and the backup job's schedule from them, and answers the screen.
func (s *Server) putBackupSettings(w http.ResponseWriter, r *http.Request) error {
	var req api.BackupSettingsUpdate
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	all, stored, err := s.backupDestinations(ctx)
	if err != nil {
		return err
	}
	set, err := backup.PassphraseSet(ctx, s.db)
	if err != nil {
		return err
	}
	known := make([]string, len(all))
	for i, d := range all {
		known[i] = d.ID
	}
	if fields := backup.CheckSettings(req, known, stored, set); len(fields) > 0 {
		return invalid(fields)
	}
	settings := backup.SettingsFrom(req)
	if err := db.BeginFunc(ctx, s.db, func(tx *db.Tx) error {
		// Under the settings' lock, which a change of the passphrase takes too: it was not removed meanwhile.
		if set, err := backup.PassphraseSet(ctx, tx); err != nil {
			return err
		} else if len(backup.CheckSettings(req, known, stored, set)) > 0 {
			return errPassphraseChanged
		}
		if err := backup.SaveSettings(ctx, tx, settings); err != nil {
			return err
		}
		byID := make(map[string]backup.Location, len(stored))
		for _, l := range stored {
			byID[l.ID] = l
		}
		for id, d := range req.Locations {
			l, ok := byID[id]
			if !ok {
				l = backup.Location{ID: id, Destination: id}
			}
			l.On, l.Keep = d.On, d.Keep
			if err := backup.SaveLocation(ctx, tx, l); err != nil {
				return err
			}
		}
		return s.syncBackupSchedule(ctx, tx)
	}); errors.Is(err, errPassphraseChanged) {
		return invalid(backup.CheckSettings(req, known, stored, false))
	} else if err != nil {
		return err
	}
	return s.getBackupsScreen(w, r)
}

// postBackupLocation adds a location of a destination that takes several, and answers the screen.
func (s *Server) postBackupLocation(w http.ResponseWriter, r *http.Request) error {
	var req api.BackupLocationCreate
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	_, locations, err := s.backupDestinations(ctx)
	if err != nil {
		return err
	}
	addable := backup.AddableDestinations(s.snapshot().Enabled())
	if fields := backup.CheckNewLocation(req, addable, locations, s.backupDestinationNames()); len(fields) > 0 {
		return invalid(fields)
	}
	i := slices.IndexFunc(addable, func(a api.BackupAddable) bool { return a.ID == req.Destination })
	if i < 0 { // CheckNewLocation refused a destination that is not addable above
		return invalid(map[string]string{"destination": "Choose a destination that takes several locations."})
	}
	secret := make(map[string]bool, len(addable[i].Settings))
	for _, setting := range addable[i].Settings {
		secret[setting.Key] = setting.Secret
	}
	id := uuid.NewV7().String()
	location := backup.Location{ID: id, Destination: req.Destination, Name: backup.LocationName(req.Name), Keep: req.Keep}
	if err := db.BeginFunc(ctx, s.db, func(tx *db.Tx) error {
		// Under the settings' lock, which a change of the passphrase takes too: it decides whether it is on.
		set, err := backup.PassphraseSet(ctx, tx)
		if err != nil {
			return err
		}
		location.On = set
		if err := backup.SaveLocation(ctx, tx, location); err != nil {
			return err
		}
		for key, value := range req.Settings {
			if value == "" {
				continue // never stored: a key without a row is unset
			}
			if err := backup.SaveLocationSetting(ctx, tx, id, key, value, secret[key]); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	out, err := s.backupsScreen(ctx, currentUser(r))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, out)
	return nil
}

// putBackupLocation changes a location's name, on or off and keep count, and its settings, and answers the screen.
func (s *Server) putBackupLocation(w http.ResponseWriter, r *http.Request) error {
	var req api.BackupLocationChange
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	id := r.PathValue("id")
	all, locations, err := s.backupDestinations(ctx)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(all, func(d backup.DestinationEntry) bool { return d.ID == id })
	if i < 0 {
		// A location of a destination whose plugin is disabled or not installed: it can be turned off, and its keep
		// count changed, but nothing that needs its plugin.
		location, ok := backup.LocationByID(locations, id)
		if !ok {
			return errNotFound
		}
		needsPlugin, fields := backup.CheckUnavailableLocationChange(req, location, s.backupDestinationNames())
		switch {
		case needsPlugin:
			return conflict("", backup.UnavailableLocation)
		case len(fields) > 0:
			return invalid(fields)
		}
		if req.Keep != nil {
			location.Keep = *req.Keep
		}
		if req.On != nil {
			location.On = false
		}
		if err := db.BeginFunc(ctx, s.db, func(tx *db.Tx) error {
			return backup.SaveLocation(ctx, tx, location)
		}); err != nil {
			return err
		}
		return s.getBackupsScreen(w, r)
	}
	entry := all[i]
	location, ok := backup.LocationByID(locations, id)
	if !ok { // a listed location without a row, such as a destination never saved: its listed defaults
		location = backup.Location{ID: entry.ID, Destination: entry.DestinationID, On: entry.On, Keep: entry.Keep}
	}
	names := s.backupDestinationNames()
	set, err := backup.PassphraseSet(ctx, s.db)
	if err != nil {
		return err
	}
	if fields := backup.CheckLocationChange(req, location, entry.Removable, entry.Declared, locations, names, set); len(fields) > 0 {
		return invalid(fields)
	}
	err = db.BeginFunc(ctx, s.db, func(tx *db.Tx) error {
		// Under the settings' lock, which a change of the passphrase takes too: it was not removed meanwhile.
		if set, err := backup.PassphraseSet(ctx, tx); err != nil {
			return err
		} else if len(backup.CheckLocationChange(req, location, entry.Removable, entry.Declared, locations, names, set)) > 0 {
			return errPassphraseChanged
		}
		if req.Name != nil {
			location.Name = backup.LocationName(*req.Name)
		}
		if req.On != nil {
			location.On = *req.On
		}
		if req.Keep != nil {
			location.Keep = *req.Keep
		}
		if err := backup.SaveLocation(ctx, tx, location); err != nil {
			return err
		}
		if !entry.Removable || req.Settings == nil {
			return nil
		}
		for key, value := range req.Settings {
			if value == "" {
				if err := backup.DeleteLocationSetting(ctx, tx, id, key); err != nil {
					return err
				}
				continue
			}
			if err := backup.SaveLocationSetting(ctx, tx, id, key, value, plugins.IsSecret(entry.Declared[key])); err != nil {
				return err
			}
		}
		return nil
	})
	if errors.Is(err, errPassphraseChanged) {
		return invalid(backup.CheckLocationChange(req, location, entry.Removable, entry.Declared, locations, names, false))
	} else if err != nil {
		return err
	}
	return s.getBackupsScreen(w, r)
}

// deleteBackupLocation removes a location a user added, and answers the screen. Its files and run results
// stay.
func (s *Server) deleteBackupLocation(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	id := r.PathValue("id")
	all, locations, err := s.backupDestinations(ctx)
	if err != nil {
		return err
	}
	removable := false
	if i := slices.IndexFunc(all, func(d backup.DestinationEntry) bool { return d.ID == id }); i >= 0 {
		removable = all[i].Removable
	} else if location, ok := backup.LocationByID(locations, id); ok {
		// A location of a destination whose plugin is disabled or not installed: a manifest found still says whether
		// its destination takes several locations, and with none a location whose id is its own is one a user added.
		removable = backup.Removable(s.snapshot().Found(), location)
	} else {
		return errNotFound
	}
	if !removable {
		return conflict("", "Only a location you added can be removed.")
	}
	if err := db.BeginFunc(ctx, s.db, func(tx *db.Tx) error {
		return backup.DeleteLocation(ctx, tx, id)
	}); err != nil {
		return err
	}
	return s.getBackupsScreen(w, r)
}

// backupDestinationNames are the names of every destination a plugin found declares, by id, and the local folder's.
func (s *Server) backupDestinationNames() map[string]string {
	names := map[string]string{backup.LocalID: backup.LocalName}
	for _, f := range s.snapshot().Found() {
		if f.Err != nil || f.Manifest == nil {
			continue
		}
		for id, dest := range f.Manifest.BackupDestinations {
			names[f.Folder+"."+id] = dest.Name
		}
	}
	return names
}

// postBackupPassphrase generates the passphrase backups are sealed with, 10 words of the BIP39 English list, with the
// user's own password, and answers it once with its id. The passphrase is answered here only, never logged, and is
// pending until the user confirms that they saved it: backups are unchanged until then. A newer one replaces an older
// pending one.
func (s *Server) postBackupPassphrase(w http.ResponseWriter, r *http.Request) error {
	var req api.BackupPassphraseGenerate
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	if err := s.confirm(w, r, &req.Password, map[string]string{}); err != nil {
		return err
	}
	ctx := r.Context()
	passphrase, err := backup.GeneratePassphrase()
	if err != nil {
		return err
	}
	id := uuid.New()
	if err := backup.SavePending(ctx, s.db, id, passphrase); err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, api.BackupPassphraseGenerated{ID: id, Passphrase: passphrase,
		GeneratedAt: s.now().UTC().Truncate(time.Second)})
	return nil
}

// postBackupPassphraseConfirm makes the pending passphrase the one backups are sealed with and starts a backup, and
// answers the screen and whether a backup was already running, which keeps the previous passphrase. An id that is not
// the pending one is refused: a newer one replaced it.
func (s *Server) postBackupPassphraseConfirm(w http.ResponseWriter, r *http.Request) error {
	var req api.BackupPassphraseConfirm
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	id, err := uuid.Parse(req.ID)
	if err != nil {
		return invalid(map[string]string{"id": passphraseReplaced})
	}
	confirmed, err := backup.ConfirmPending(ctx, s.db, id, s.now())
	if err != nil {
		return err
	}
	if !confirmed {
		return invalid(map[string]string{"id": passphraseReplaced})
	}
	u := currentUser(r)
	run, created, err := s.jobs.Start(ctx, "backup", u.ID, nil)
	if err != nil {
		return err
	}
	screen, err := s.backupsScreen(ctx, u)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, api.BackupPassphraseConfirmed{Screen: screen, EarlierRunBusy: !created && run.State == jobs.StateRunning})
	return nil
}

// postBackupPassphraseReveal answers the confirmed passphrase again, with the user's own password. A pending
// one is never answered, only one that was confirmed.
func (s *Server) postBackupPassphraseReveal(w http.ResponseWriter, r *http.Request) error {
	var req api.BackupPassphraseReveal
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	if err := s.confirm(w, r, &req.Password, map[string]string{}); err != nil {
		return err
	}
	passphrase, confirmedAt, err := backup.LoadConfirmed(r.Context(), s.db)
	if err != nil {
		return err
	}
	if passphrase == "" {
		return newError(http.StatusConflict, "conflict", "No passphrase is set.", nil)
	}
	if confirmedAt != nil {
		at := confirmedAt.UTC().Truncate(time.Second)
		confirmedAt = &at
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, api.BackupPassphraseRevealed{Passphrase: passphrase, ConfirmedAt: confirmedAt})
	return nil
}

// postBackupDownload answers a file of the local folder, with the user's own password: a backup
// copied off the server where no destination plugin is set up. Only a Grodt backup's name is let through, so that no
// other file of the folder leaves it.
func (s *Server) postBackupDownload(w http.ResponseWriter, r *http.Request) error {
	var req api.BackupDownload
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	if err := s.confirm(w, r, &req.Password, map[string]string{}); err != nil {
		return err
	}
	if !backup.IsName(req.Name) {
		return downloadError(backup.ErrNoBackup)
	}
	f, err := os.Open(filepath.Join(s.backupDir, req.Name))
	if os.IsNotExist(err) {
		return downloadError(backup.ErrNoBackup)
	} else if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	// Once a passphrase is set, only a backup sealed with it may leave: a plain one holds password hashes and plugins'
	// secrets unprotected. Without a passphrase a plain backup still downloads, as the first install needs.
	reader := bufio.NewReader(f)
	set, err := backup.PassphraseSet(r.Context(), s.db)
	if err != nil {
		return err
	}
	if err := backup.Downloadable(req.Name, set, backup.IsSealed(reader)); err != nil {
		return downloadError(err)
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", req.Name))
	w.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
	w.Header().Set("Cache-Control", "no-store")
	if _, err := io.Copy(w, reader); err != nil {
		slog.Warn("a backup download stopped", "name", req.Name, "err", err)
	}
	return nil
}

// noSuchBackup and noPassphrase are the answers of a download that backup.Downloadable refuses.
const (
	noSuchBackup = "No such backup in the local folder."
	noPassphrase = "This backup has no passphrase. Once a passphrase is set, only backups sealed with it can be downloaded."
)

// downloadError is the answer to a download backup.Downloadable refuses: 404 for no such backup, 409 for a plain one
// once a passphrase is set.
func downloadError(err error) error {
	switch {
	case errors.Is(err, backup.ErrNoBackup):
		return newError(http.StatusNotFound, "not_found", noSuchBackup, nil)
	case errors.Is(err, backup.ErrNotSealed):
		return newError(http.StatusConflict, "conflict", noPassphrase, nil)
	}
	return err
}

// postBackupTest tests a destination (backup.Test), on or off.
func (s *Server) postBackupTest(w http.ResponseWriter, r *http.Request) error {
	if err := decodeOptionalBody(w, r, &struct{}{}); err != nil {
		return err
	}
	all, _, err := s.backupDestinations(r.Context())
	if err != nil {
		return err
	}
	i := slices.IndexFunc(all, func(d backup.DestinationEntry) bool { return d.ID == r.PathValue("id") })
	if i < 0 {
		return errNotFound
	}
	err = backup.Test(r.Context(), all[i].Destination)
	var te *backup.TestError
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, api.BackupTest{OK: true})
	case errors.As(err, &te):
		writeJSON(w, http.StatusOK, api.BackupTest{Step: &te.Step, Message: new(te.Err.Error())})
	default:
		return err
	}
	return nil
}

// backupsScreen reads the Backups screen for the user u, and answers it in their locale and time zone (UTC while
// they have none).
func (s *Server) backupsScreen(ctx context.Context, u user) (api.BackupsScreen, error) {
	all, locations, err := s.backupDestinations(ctx)
	if err != nil {
		return api.BackupsScreen{}, err
	}
	in, err := backup.LoadScreen(ctx, s.db, s.jobs, s.snapshot().Found(), all, locations,
		backup.AddableDestinations(s.snapshot().Enabled()), u.ID, u.Locale, u.TimeZone, s.now())
	if err != nil {
		return api.BackupsScreen{}, err
	}
	in.LocalDir = s.backupDir
	return backup.Screen(in), nil
}
