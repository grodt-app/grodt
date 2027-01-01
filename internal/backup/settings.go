package backup

import (
	"context"
	"errors"
	"fmt"
	"time"

	backupq "github.com/grodt-app/grodt/internal/backup/q"
	"github.com/grodt-app/grodt/internal/db"
)

// Querier is a pool or a transaction.
type Querier = db.Querier

// Settings are the installation's backup settings, one row of backup_settings: whether the backup job
// runs on its schedule, daily or weekly on Weekday (1 Monday to 7 Sunday, 0 for daily), at Hour:Minute in TimeZone,
// an IANA name, "" until a user saves the settings (then the first user's, else UTC: see Zone).
type Settings struct {
	Enabled      bool
	Weekly       bool
	Weekday      int
	Hour, Minute int
	TimeZone     string
}

// Location is a backup location as it is stored: one place of a backup destination, with its own name,
// whether it takes backups, and how many it keeps. Destination is "local" or "<plugin>.<destination>"; a nil Name means
// the destination's own name.
type Location struct {
	ID          string
	Destination string
	Name        *string
	On          bool
	Keep        int
}

// LocationSetting is a location setting's stored Value, and whether it is a Secret.
type LocationSetting struct {
	Value  string
	Secret bool
}

// DefaultKeep is how many backups a destination keeps until a user says otherwise.
const DefaultKeep = 7

// LoadSettings reads the backup settings.
func LoadSettings(ctx context.Context, q Querier) (Settings, error) {
	row, err := backupq.New().LoadSettings(ctx, q)
	if err != nil {
		return Settings{}, err
	}
	s := Settings{
		Enabled: row.Enabled,
		Weekly:  row.Frequency == "weekly",
		Hour:    int(row.Hour),
		Minute:  int(row.Minute),
	}
	if row.Weekday != nil {
		s.Weekday = int(*row.Weekday)
	}
	if row.TimeZone != nil {
		s.TimeZone = *row.TimeZone
	}
	return s, nil
}

// SaveSettings writes the backup settings, checked by the caller, with their time zone.
func SaveSettings(ctx context.Context, q Querier, s Settings) error {
	frequency := "daily"
	var weekday *int64
	if s.Weekly {
		frequency = "weekly"
		d := int64(s.Weekday)
		weekday = &d
	}
	return backupq.New().SaveSettings(ctx, q, backupq.SaveSettingsParams{
		Enabled:   s.Enabled,
		Frequency: frequency,
		Weekday:   weekday,
		Hour:      int64(s.Hour),
		Minute:    int64(s.Minute),
		TimeZone:  &s.TimeZone, // "" is stored, not NULL: an unsaved zone, which Zone falls back from
	})
}

// Zone is the settings' time zone: their own once saved, else the first user's, else UTC.
func (s Settings) Zone(ctx context.Context, q Querier) (string, error) {
	if s.TimeZone != "" {
		return s.TimeZone, nil
	}
	zone, err := backupq.New().FirstUserTimeZone(ctx, q)
	if errors.Is(err, db.ErrNoRows) || err == nil && zone == nil {
		return "UTC", nil
	} else if err != nil {
		return "", err
	}
	return *zone, nil
}

// Cron is the backup job's schedule for the settings, as a five-field cron expression: "M H * * *" daily, "M H * * W"
// weekly (W 0 for Sunday), and "" when off.
func (s Settings) Cron() string {
	if !s.Enabled {
		return ""
	}
	if s.Weekly {
		return fmt.Sprintf("%d %d * * %d", s.Minute, s.Hour, s.Weekday%7)
	}
	return fmt.Sprintf("%d %d * * *", s.Minute, s.Hour)
}

// Describe writes the schedule as text, with its time zone zone: "Daily at 03:30, UTC" or "Every Wednesday at 02:15,
// Europe/Budapest".
func (s Settings) Describe(zone string) string {
	at := fmt.Sprintf("%02d:%02d, %s", s.Hour, s.Minute, zone)
	if s.Weekly {
		return "Every " + time.Weekday(s.Weekday%7).String() + " at " + at
	}
	return "Daily at " + at
}

// LoadLocations reads every backup location that is stored.
func LoadLocations(ctx context.Context, q Querier) ([]Location, error) {
	rows, err := backupq.New().LoadLocations(ctx, q)
	all := make([]Location, len(rows))
	for i, row := range rows {
		all[i] = Location{ID: row.ID, Destination: row.Destination, Name: row.Name, On: row.Enabled, Keep: int(row.Keep)}
	}
	return all, err
}

// SaveLocation writes the location l.
func SaveLocation(ctx context.Context, q Querier, l Location) error {
	return backupq.New().SaveLocation(ctx, q, backupq.SaveLocationParams{ID: l.ID, Destination: l.Destination,
		Name: l.Name, Enabled: l.On, Keep: int64(l.Keep)})
}

// DeleteLocation deletes the location id, and its settings with it.
func DeleteLocation(ctx context.Context, q Querier, id string) error {
	return backupq.New().DeleteLocation(ctx, q, id)
}

// LoadLocationSettings reads every location's settings that are stored, by location id and then by key.
func LoadLocationSettings(ctx context.Context, q Querier) (map[string]map[string]LocationSetting, error) {
	rows, err := backupq.New().LoadLocationSettings(ctx, q)
	all := map[string]map[string]LocationSetting{}
	for _, row := range rows {
		if all[row.LocationID] == nil {
			all[row.LocationID] = map[string]LocationSetting{}
		}
		all[row.LocationID][row.Key] = LocationSetting{Value: row.Value, Secret: row.Secret != 0}
	}
	return all, err
}

// SaveLocationSetting writes the setting key of the location locationID to value, a secret when secret is true.
func SaveLocationSetting(ctx context.Context, q Querier, locationID, key, value string, secret bool) error {
	s := int64(0)
	if secret {
		s = 1
	}
	return backupq.New().SaveLocationSetting(ctx, q, backupq.SaveLocationSettingParams{LocationID: locationID,
		Key: key, Value: value, Secret: s})
}

// DeleteLocationSetting deletes the setting key of the location locationID, which is then unset.
func DeleteLocationSetting(ctx context.Context, q Querier, locationID, key string) error {
	return backupq.New().DeleteLocationSetting(ctx, q, backupq.DeleteLocationSettingParams{LocationID: locationID, Key: key})
}
