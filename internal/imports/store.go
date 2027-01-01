package imports

import (
	"context"
	"encoding/json"
	"errors"
	"time"
	"uuid"

	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/imports/q"
)

// Store reads and writes the saved mapping of each account.
type Store struct {
	DB  *db.DB
	now func() time.Time
}

// NewStore returns the import mapping store of d, with now as its clock.
func NewStore(d *db.DB, now func() time.Time) *Store {
	if now == nil {
		now = time.Now
	}
	return &Store{DB: d, now: now}
}

// Get returns the saved mapping of account, and nil when it has none.
func (s *Store) Get(ctx context.Context, account uuid.UUID) (*Mapping, error) {
	row, err := q.New().ImportMapping(ctx, s.DB, account)
	if errors.Is(err, db.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var m Mapping
	if err := json.Unmarshal([]byte(row.Mapping), &m); err != nil {
		return nil, err
	}
	if m.Types == nil {
		m.Types = map[string]string{}
	}
	if m.Instruments == nil {
		m.Instruments = map[string]string{}
	}
	return &m, nil
}

// Put saves m as the mapping of account, replacing any it had.
func (s *Store) Put(ctx context.Context, account uuid.UUID, m Mapping) error {
	if m.Types == nil {
		m.Types = map[string]string{}
	}
	if m.Instruments == nil {
		m.Instruments = map[string]string{}
	}
	encoded, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return q.New().PutImportMapping(ctx, s.DB, q.PutImportMappingParams{
		AccountID: account, Mapping: string(encoded), UpdatedAt: db.Time{Time: s.now()},
	})
}
