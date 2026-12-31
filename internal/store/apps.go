package store

import (
	"context"
	"crypto/rand"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	// AppAccessLifetime is short, since an app renews its access by itself.
	AppAccessLifetime = time.Hour
	// appLifetime counts from when the app last renewed its access.
	appLifetime = 30 * 24 * time.Hour
	// renewalGrace is how long an app may repeat a renewal, for example after a
	// lost answer, before that is taken for a copied token.
	renewalGrace = time.Minute
)

// AppTokens let an AI assistant use the register as a member of staff. They are
// not sessions: they work for the assistants' tools only.
type AppTokens struct{ Access, Refresh string }

// AppConnection is an assistant that a member of staff has let in.
type AppConnection struct {
	ID        int64     `json:"id" db:"id"`
	App       string    `json:"app" db:"app"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
	RenewedAt time.Time `json:"renewed_at" db:"renewed_at"` // at most AppAccessLifetime before it was last used
}

// StartApp uses up a code of the kind app_code, the way StartSession does.
func (s *Store) StartApp(ctx context.Context, code, app string, codeData any, check func() bool) (AppTokens, error) {
	t := AppTokens{rand.Text(), rand.Text()}
	err := s.useCode(ctx, "app_code", code, codeData, check, func(tx pgx.Tx, userID int64) error {
		if _, err := tx.Exec(ctx, `delete from app_connections where expires_at < now()`); err != nil {
			return err
		}
		now := time.Now()
		_, err := tx.Exec(ctx, `
			insert into app_connections (user_id, app, access_hash, access_expires_at, refresh_hash, expires_at)
			values ($1, $2, $3, $4, $5, $6)`,
			userID, app, hashToken(t.Access), now.Add(AppAccessLifetime), hashToken(t.Refresh), now.Add(appLifetime))
		return err
	})
	if err != nil {
		return AppTokens{}, err
	}
	return t, nil
}

// RenewApp trades a refresh token for new tokens. If the token was traded long
// ago, someone has a copy of it, and the connection ends.
func (s *Store) RenewApp(ctx context.Context, app, refresh string) (AppTokens, error) {
	t := AppTokens{rand.Text(), rand.Text()}
	now := time.Now()
	tag, err := s.pool.Exec(ctx, `
		update app_connections set access_hash = $3, access_expires_at = $4, old_refresh_hash = refresh_hash,
		       refresh_hash = $5, renewed_at = now(), expires_at = $6
		where refresh_hash = $1 and app = $2 and expires_at > now()`,
		hashToken(refresh), app, hashToken(t.Access), now.Add(AppAccessLifetime), hashToken(t.Refresh), now.Add(appLifetime))
	if err != nil {
		return AppTokens{}, err
	}
	if tag.RowsAffected() > 0 {
		return t, nil
	}
	if _, err := s.pool.Exec(ctx, `delete from app_connections where old_refresh_hash = $1 and renewed_at < $2`,
		hashToken(refresh), now.Add(-renewalGrace)); err != nil {
		return AppTokens{}, err
	}
	return AppTokens{}, ErrNotFound
}

// UserByApp returns who let the app in, or ErrNotFound when its access is over.
func (s *Store) UserByApp(ctx context.Context, access string) (User, error) {
	return oneUser(ctx, s.pool, `
		join app_connections c on c.user_id = u.id
		where c.access_hash = $1 and c.access_expires_at > now()`, hashToken(access))
}

func (s *Store) AppConnections(ctx context.Context, userID int64) ([]AppConnection, error) {
	rows, err := s.pool.Query(ctx, `
		select id, app, created_at, renewed_at from app_connections
		where user_id = $1 and expires_at > now() order by id`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByName[AppConnection])
}

// DisconnectApp ends one of the user's own connections.
func (s *Store) DisconnectApp(ctx context.Context, userID, id int64) error {
	_, err := s.pool.Exec(ctx, `delete from app_connections where id = $1 and user_id = $2`, id, userID)
	return err
}
