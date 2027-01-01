package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/grodt-app/grodt/internal/plugins"
	"github.com/grodt-app/grodt/internal/storage"
	"github.com/grodt-app/grodt/sdk/wire"
)

// storageMethods are the SDK calls of plugin storage, by name.
func (s *Server) storageMethods() map[string]plugins.Method {
	return map[string]plugins.Method{
		"storage.put": s.storageMethod(true, func(ctx context.Context, sc storage.Scope, c storage.Collection, req wire.StoragePut) (any, error) {
			return struct{}{}, storage.Put(ctx, s.db, sc, c, req.Key, req.Document)
		}),
		"storage.get": s.storageMethod(false, func(ctx context.Context, sc storage.Scope, c storage.Collection, req wire.StorageKey) (any, error) {
			doc, found, err := storage.Get(ctx, s.db, sc, c, req.Key)
			return wire.StorageGot{Found: found, Document: doc}, err
		}),
		"storage.delete": s.storageMethod(true, func(ctx context.Context, sc storage.Scope, c storage.Collection, req wire.StorageKey) (any, error) {
			deleted, err := storage.Delete(ctx, s.db, sc, c, req.Key)
			return wire.StorageDeleted{Deleted: deleted}, err
		}),
		"storage.query": s.storageMethod(false, func(ctx context.Context, sc storage.Scope, c storage.Collection, req wire.StorageQuery) (any, error) {
			return storage.Query(ctx, s.db, sc, c, req)
		}),
		"storage.count": s.storageMethod(false, func(ctx context.Context, sc storage.Scope, c storage.Collection, req wire.StorageQuery) (any, error) {
			n, err := storage.Count(ctx, s.db, sc, c, req.Where)
			return wire.StorageCount{Count: n}, err
		}),
	}
}

// storageMethod answers a storage SDK call of the caller's plugin with do, which writes when writes, in the collection
// the body names, which the plugin's manifest must declare. The scope is the manifest's and the call's, never one the
// plugin names: a shared collection's is the plugin's shared scope, which every call reads and only a system job's
// call writes; any other collection's is the plugin and the owner the call is bound to, and a
// call for the whole installation has no owner, so it has no owner's documents. A database error is logged, and the
// plugin told only that the core failed.
func (s *Server) storageMethod[T any](writes bool,
	do func(ctx context.Context, sc storage.Scope, c storage.Collection, req T) (any, error)) plugins.Method {
	return func(ctx context.Context, call plugins.Caller, body []byte) (any, error) {
		var named struct {
			Collection string `json:"collection"`
		}
		if err := json.Unmarshal(body, &named); err != nil {
			return nil, err
		}
		sc, c, err := s.storageScope(call, named.Collection, writes)
		if err != nil {
			return nil, err
		}
		out, err := typed(func(ctx context.Context, _ plugins.Caller, req T) (any, error) {
			return do(ctx, sc, c, req)
		})(ctx, call, body)
		if se := (*storage.Error)(nil); err != nil && !errors.As(err, &se) {
			slog.Error("a plugin's storage call failed", "plugin", call.Plugin, "collection", named.Collection, "err", err)
			return nil, errors.New("storage: the core could not read or write the documents")
		}
		return out, err
	}
}

// storageScope is the scope and the collection of the call's plugin, for the call's owner, that a storage call
// reaches, which writes when writes, or why it may not, an error for the plugin: the manifest's collection, in the
// plugin's shared scope, which only a system job's call writes, or in the owner's. The batch's document writes are
// bound by it too.
func (s *Server) storageScope(call plugins.Caller, name string, writes bool) (storage.Scope, storage.Collection, error) {
	m := s.manifest(call.Plugin)
	if m == nil || !plugins.HasKey(m.Collections, name) {
		return storage.Scope{}, storage.Collection{}, fmt.Errorf("the manifest declares no collection %q", name)
	}
	declared := m.Collections[name]
	c := storage.Collection{Name: name, Indexed: declared.Indexed}
	switch {
	case declared.Shared != nil && *declared.Shared:
		if writes && !call.SystemJob {
			return storage.Scope{}, c, fmt.Errorf("storage: %s is a shared collection, and shared data is written only by system jobs: "+
				"this call is not a system job's", name)
		}
		return storage.SharedScope(call.Plugin), c, nil
	case call.Owner == nil:
		return storage.Scope{}, c, errors.New("storage: this call is for the whole installation, not for an owner, so it has no owner's documents")
	}
	return storage.OwnerScope(call.Plugin, *call.Owner), c, nil
}
