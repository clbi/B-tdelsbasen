package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// SessionLifetime counts from when the session was last used.
const SessionLifetime = 30 * 24 * time.Hour

// sessionRenewal is how much of the lifetime passes before use renews it, so
// that not every request has to write.
const sessionRenewal = 24 * time.Hour

type User struct {
	ID       int64    `json:"id"`
	Username string   `json:"username"`
	Name     string   `json:"name"`
	Handle   [16]byte `json:"-"`
	Passkeys int      `json:"passkeys"`
}

const selectUser = `
	select u.id, u.username, u.name, u.passkey_handle,
	       (select count(*) from passkeys where user_id = u.id)
	from users u `

func scanUser(row pgx.CollectableRow) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Username, &u.Name, &u.Handle, &u.Passkeys)
	return u, err
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func oneUser(ctx context.Context, q querier, where string, args ...any) (User, error) {
	rows, err := q.Query(ctx, selectUser+where, args...)
	if err != nil {
		return User{}, translate(err)
	}
	u, err := pgx.CollectExactlyOneRow(rows, scanUser)
	return u, translate(err)
}

func normalizeUsername(username string) string {
	return strings.ToLower(strings.TrimSpace(username))
}

func (s *Store) CreateUser(ctx context.Context, username, name string) (User, error) {
	username = normalizeUsername(username)
	_, err := s.pool.Exec(ctx, `insert into users (username, name) values ($1, $2)`, username, strings.TrimSpace(name))
	if err != nil {
		return User{}, translate(err)
	}
	return s.UserByUsername(ctx, username)
}

func (s *Store) Users(ctx context.Context) ([]User, error) {
	rows, err := s.pool.Query(ctx, selectUser+`order by u.name, u.id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanUser)
}

func (s *Store) User(ctx context.Context, id int64) (User, error) {
	return oneUser(ctx, s.pool, `where u.id = $1`, id)
}

func (s *Store) UserByUsername(ctx context.Context, username string) (User, error) {
	return oneUser(ctx, s.pool, `where u.username = $1`, normalizeUsername(username))
}

func (s *Store) UserByHandle(ctx context.Context, handle [16]byte) (User, error) {
	return oneUser(ctx, s.pool, `where u.passkey_handle = $1`, handle)
}

// ResetUser shuts out everything the user has: passkeys, sessions, AI assistants and unused links.
func (s *Store) ResetUser(ctx context.Context, id int64) error {
	return translate(s.tx(ctx, func(tx pgx.Tx) error {
		// Waits for a registration or login in progress, which locks the user too.
		if err := lockUser(ctx, tx, id); err != nil {
			return err
		}
		for _, table := range []string{"passkeys", "sessions", "app_connections", "one_time_tokens"} {
			if _, err := tx.Exec(ctx, `delete from `+table+` where user_id = $1`, id); err != nil {
				return err
			}
		}
		return nil
	}))
}

func lockUser(ctx context.Context, tx pgx.Tx, id int64) error {
	var locked int64
	return tx.QueryRow(ctx, `select id from users where id = $1 for update`, id).Scan(&locked)
}

// Passkeys returns the user's credentials for the domain, as they were saved.
func (s *Store) Passkeys(ctx context.Context, userID int64, domain string) ([]json.RawMessage, error) {
	rows, err := s.pool.Query(ctx, `select credential from passkeys where user_id = $1 and domain = $2`, userID, domain)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[json.RawMessage])
}

// AddPasskey uses up the invite and saves the passkey, or does neither.
func (s *Store) AddPasskey(ctx context.Context, invite string, userID int64, domain string, credentialID []byte, credential any) error {
	return translate(s.tx(ctx, func(tx pgx.Tx) error {
		if err := lockUser(ctx, tx, userID); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `
			delete from one_time_tokens where token_hash = $1 and kind = 'invite' and user_id = $2 and expires_at > now()`,
			hashToken(invite), userID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		_, err = tx.Exec(ctx, `insert into passkeys (credential_id, user_id, domain, credential) values ($1, $2, $3, $4)`,
			credentialID, userID, domain, credential)
		return err
	}))
}

// UsePasskey saves the passkey's new state after a login and returns a code of
// the given kind: "code" for StartSession or "app_code" for StartApp. It fails if the passkey has been
// removed in the meantime.
func (s *Store) UsePasskey(ctx context.Context, userID int64, credentialID []byte, credential any, codeKind string, codeData any, codeLifetime time.Duration) (code string, err error) {
	err = translate(s.tx(ctx, func(tx pgx.Tx) error {
		if err := lockUser(ctx, tx, userID); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `update passkeys set credential = $3 where credential_id = $1 and user_id = $2`,
			credentialID, userID, credential)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		code, err = createToken(ctx, tx, codeKind, &userID, codeData, codeLifetime)
		return err
	}))
	return code, err
}

// CreateToken makes a secret that TakeToken accepts once within its lifetime.
func (s *Store) CreateToken(ctx context.Context, kind string, userID *int64, data any, lifetime time.Duration) (string, error) {
	if _, err := s.pool.Exec(ctx, `delete from one_time_tokens where expires_at < now()`); err != nil {
		return "", err
	}
	token, err := createToken(ctx, s.pool, kind, userID, data, lifetime)
	return token, translate(err)
}

func createToken(ctx context.Context, q querier, kind string, userID *int64, data any, lifetime time.Duration) (string, error) {
	token := rand.Text()
	_, err := q.Exec(ctx, `insert into one_time_tokens (token_hash, kind, user_id, data, expires_at) values ($1, $2, $3, $4, $5)`,
		hashToken(token), kind, userID, data, time.Now().Add(lifetime))
	return token, err
}

// TakeToken uses up the token and reads its data into data.
func (s *Store) TakeToken(ctx context.Context, kind, token string, data any) error {
	var raw json.RawMessage
	err := s.pool.QueryRow(ctx, `
		delete from one_time_tokens where token_hash = $1 and kind = $2 and expires_at > now() returning data`,
		hashToken(token), kind).Scan(&raw)
	if err != nil {
		return translate(err)
	}
	return json.Unmarshal(raw, data)
}

// UserByInvite does not use up the invite.
func (s *Store) UserByInvite(ctx context.Context, token string) (User, error) {
	return oneUser(ctx, s.pool, `
		join one_time_tokens t on t.user_id = u.id
		where t.token_hash = $1 and t.kind = 'invite' and t.expires_at > now()`, hashToken(token))
}

// StartSession uses up a code from UsePasskey. codeData receives what was saved
// with the code, and check decides whether the caller may use it.
func (s *Store) StartSession(ctx context.Context, code string, codeData any, check func() bool) (token string, u User, err error) {
	err = s.useCode(ctx, "code", code, codeData, check, func(tx pgx.Tx, userID int64) error {
		if _, err := tx.Exec(ctx, `delete from sessions where expires_at < now()`); err != nil {
			return err
		}
		token = rand.Text()
		if _, err := tx.Exec(ctx, `insert into sessions (token_hash, user_id, expires_at) values ($1, $2, $3)`,
			hashToken(token), userID, time.Now().Add(SessionLifetime)); err != nil {
			return err
		}
		u, err = oneUser(ctx, tx, `where u.id = $1`, userID)
		return err
	})
	if err != nil {
		return "", User{}, err
	}
	return token, u, nil
}

// useCode uses up a code and runs fn for its user, or does neither.
func (s *Store) useCode(ctx context.Context, kind, code string, codeData any, check func() bool, fn func(tx pgx.Tx, userID int64) error) error {
	return translate(s.tx(ctx, func(tx pgx.Tx) error {
		var userID int64
		var raw json.RawMessage
		err := tx.QueryRow(ctx, `
			select user_id, data from one_time_tokens where token_hash = $1 and kind = $2 and expires_at > now()`,
			hashToken(code), kind).Scan(&userID, &raw)
		if err != nil {
			return err
		}
		// The user is locked before the token, in the same order as ResetUser.
		if err := lockUser(ctx, tx, userID); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `delete from one_time_tokens where token_hash = $1`, hashToken(code))
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		if err := json.Unmarshal(raw, codeData); err != nil {
			return err
		}
		if !check() {
			return ErrNotFound
		}
		return fn(tx, userID)
	}))
}

func (s *Store) Logout(ctx context.Context, token string) error {
	_, err := s.pool.Exec(ctx, `delete from sessions where token_hash = $1`, hashToken(token))
	return err
}

// UseSession returns the session's user, or ErrNotFound when the session is
// unknown or has expired. renewed tells that it got its whole lifetime back.
func (s *Store) UseSession(ctx context.Context, token string) (u User, renewed bool, err error) {
	now := time.Now()
	tag, err := s.pool.Exec(ctx, `
		update sessions set expires_at = $2
		where token_hash = $1 and expires_at > now() and expires_at < $3`,
		hashToken(token), now.Add(SessionLifetime), now.Add(SessionLifetime-sessionRenewal))
	if err != nil {
		return User{}, false, err
	}
	u, err = oneUser(ctx, s.pool, `
		join sessions s on s.user_id = u.id
		where s.token_hash = $1 and s.expires_at > now()`, hashToken(token))
	return u, err == nil && tag.RowsAffected() > 0, err
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
