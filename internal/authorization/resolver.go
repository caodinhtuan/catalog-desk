package authorization

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"sync/atomic"
	"time"

	"catalog-desk/internal/config"
	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"

	"golang.org/x/sync/singleflight"
)

var ErrBusy = errors.New("authorization snapshot capacity exceeded")

const schemaVersion = 2

// Bump registryVersion when executable action semantics or snapshot shape change.
const registryVersion = "permission-2"

type Source interface {
	SessionState(context.Context, string) (repository.SessionState, error)
	AuthorizationSnapshot(context.Context, int64) (*model.User, repository.AuthorizationVersion, error)
}
type Resolver struct {
	lifetime context.Context
	stop     context.CancelFunc
	source   Source
	store    Store
	cfg      config.RedisConfig
	group    singleflight.Group
	loads    chan struct{}
	stats    counters
}
type counters struct{ hits, misses, errors, corrupt, loads, shared, rejected, bytes, oversized, redisNanos atomic.Uint64 }
type Stats struct{ Hits, Misses, Errors, Corrupt, Loads, Shared, Rejected, Bytes, Oversized, RedisNanos uint64 }

func (r *Resolver) Stats() Stats {
	s := &r.stats
	return Stats{
		s.hits.Load(),
		s.misses.Load(),
		s.errors.Load(),
		s.corrupt.Load(),
		s.loads.Load(),
		s.shared.Load(),
		s.rejected.Load(),
		s.bytes.Load(),
		s.oversized.Load(),
		s.redisNanos.Load(),
	}
}
func New(source Source, store Store, cfg config.RedisConfig) (*Resolver, error) {
	if source == nil || store == nil {
		return nil, errors.New("authorization source and cache are required")
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	lifetime, stop := context.WithCancel(context.Background())
	return &Resolver{
		source:   source,
		store:    store,
		cfg:      cfg,
		loads:    make(chan struct{}, cfg.MaxLoads),
		lifetime: lifetime,
		stop:     stop,
	}, nil
}
func (r *Resolver) key(id int64, v repository.AuthorizationVersion) string {
	return fmt.Sprintf(
		"%s:%s:%s:user:%d:%s:uv:%d:rv:%d",
		r.cfg.Prefix,
		registryVersion,
		v.Epoch,
		id,
		v.UserEpoch,
		v.UserVersion,
		v.RBACVersion,
	)
}

type projection struct {
	Mode     string
	Roles    []model.Role
	Bindings map[string]model.ResourcePermission
}
type envelope struct {
	Schema  int
	UserID  int64
	Version repository.AuthorizationVersion
	Digest  string
	Data    json.RawMessage
}

func encode(u *model.User, v repository.AuthorizationVersion) ([]byte, error) {
	data, err := json.Marshal(projection{u.AuthorizationMode, u.Roles, u.Bindings})
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	return json.Marshal(envelope{schemaVersion, u.ID, v, hex.EncodeToString(sum[:]), data})
}
func decode(data []byte, id int64, v repository.AuthorizationVersion) (projection, error) {
	var e envelope
	var p projection
	if err := json.Unmarshal(data, &e); err != nil {
		return p, err
	}
	sum := sha256.Sum256(e.Data)
	if e.Schema != schemaVersion || e.UserID != id || e.Version != v || e.Digest != hex.EncodeToString(sum[:]) {
		return p, errors.New("invalid authorization cache envelope")
	}
	if err := json.Unmarshal(e.Data, &p); err != nil {
		return p, err
	}
	if (p.Mode != "granular" && p.Mode != "compatibility") || p.Bindings == nil || p.Roles == nil {
		return p, errors.New("invalid authorization projection")
	}
	if err := validateProjection(p); err != nil {
		return p, err
	}
	return p, nil
}
func apply(u model.User, p projection) *model.User {
	u.AuthorizationMode = p.Mode
	u.Roles = p.Roles
	u.Bindings = p.Bindings
	u.RebuildAuthorization()
	return &u
}

type loaded struct {
	data    []byte
	version repository.AuthorizationVersion
}

func (r *Resolver) Session(ctx context.Context, raw string) (*model.User, error) {
	state, err := r.source.SessionState(ctx, raw)
	if err != nil {
		return nil, err
	}
	key := r.key(state.User.ID, state.Version)
	start := time.Now()
	cacheCtx, cancel := context.WithTimeout(ctx, r.cfg.Timeout)
	data, cacheErr := r.store.Get(cacheCtx, key)
	cancel()
	r.stats.redisNanos.Add(uint64(time.Since(start)))
	if cacheErr == nil && len(data) > 0 && len(data) <= r.cfg.MaxSnapshotBytes {
		if p, e := decode(data, state.User.ID, state.Version); e == nil {
			r.stats.hits.Add(1)
			return apply(state.User, p), nil
		}
		r.stats.corrupt.Add(1)
	} else if cacheErr != nil {
		r.stats.errors.Add(1)
	} else if len(data) > r.cfg.MaxSnapshotBytes {
		r.stats.corrupt.Add(1)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r.stats.misses.Add(1)
	// Shared work outlives an individual waiter, but is independently deadline bounded.
	result := r.group.DoChan(
		key, func() (any, error) {
			return r.loadSnapshot(state)
		},
	)
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case result := <-result:
		if result.Shared {
			r.stats.shared.Add(1)
		}
		if result.Err != nil {
			return nil, result.Err
		}
		value := result.Val.(loaded)
		p, e := decode(value.data, state.User.ID, value.version)
		if e != nil {
			return nil, e
		}
		return apply(state.User, p), nil
	}
}

// Close cancels bounded background fills after HTTP requests have drained.
func (r *Resolver) Close() { r.stop() }

func validateProjection(p projection) error {
	seen := map[string]bool{}
	for _, role := range p.Roles {
		if role.Code == "" || seen[role.Code] {
			return errors.New("invalid cached role")
		}
		seen[role.Code] = true
		for _, code := range role.Permissions {
			if code == "" {
				return errors.New("invalid cached grant")
			}
		}
	}
	for key, b := range p.Bindings {
		if key != b.Intent() || b.Permission == "" || strings.Contains(b.Permission, "*") {
			return errors.New("invalid cached binding")
		}
	}
	return nil
}

func (r *Resolver) loadSnapshot(state repository.SessionState) (any, error) {
	select {
	case r.loads <- struct{}{}:
		defer func() { <-r.loads }()
	default:
		r.stats.rejected.Add(1)
		return nil, ErrBusy
	}
	loadCtx, stop := context.WithTimeout(r.lifetime, r.cfg.LoadTimeout)
	defer stop()
	r.stats.loads.Add(1)
	user, version, e := r.source.AuthorizationSnapshot(loadCtx, state.User.ID)
	if e != nil {
		return nil, e
	}
	if version.Epoch != state.Version.Epoch || version.UserEpoch != state.Version.UserEpoch {
		return nil, sql.ErrNoRows
	}
	b, e := encode(user, version)
	if e != nil {
		return nil, e
	}
	if len(b) <= r.cfg.MaxSnapshotBytes {
		// Cache under the version read WITH the snapshot, never under the earlier gate.
		setCtx, stopSet := context.WithTimeout(loadCtx, r.cfg.Timeout)
		start := time.Now()
		e = r.store.Set(
			setCtx,
			r.key(user.ID, version),
			b,
			r.cfg.TTL+time.Duration(rand.Int64N(int64(r.cfg.TTL/10)+1)),
		)
		stopSet()
		r.stats.redisNanos.Add(uint64(time.Since(start)))
		if e != nil {
			r.stats.errors.Add(1)
		} else {
			r.stats.bytes.Add(uint64(len(b)))
		}
	} else {
		r.stats.oversized.Add(1)
	}
	return loaded{b, version}, nil
}
