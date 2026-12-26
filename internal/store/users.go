package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

const (
	sessionLifetime   = 30 * 24 * time.Hour
	minPasswordLength = 10
)

var ErrBadCredentials = errors.New("wrong username or password")

type User struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Name     string `json:"name"`
}

func normalizeUsername(username string) string {
	return strings.ToLower(strings.TrimSpace(username))
}

func (s *Store) CreateUser(ctx context.Context, username, name, password string) (User, error) {
	if len([]rune(password)) < minPasswordLength {
		return User{}, fmt.Errorf("%w: password needs at least %d characters", ErrInvalid, minPasswordLength)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if errors.Is(err, bcrypt.ErrPasswordTooLong) {
		return User{}, fmt.Errorf("%w: password is too long", ErrInvalid)
	} else if err != nil {
		return User{}, err
	}
	u := User{Username: normalizeUsername(username), Name: strings.TrimSpace(name)}
	err = s.pool.QueryRow(ctx, `insert into users (username, name, password_hash) values ($1, $2, $3) returning id`,
		u.Username, u.Name, string(hash)).Scan(&u.ID)
	return u, translate(err)
}

// Compared against when the username is unknown, so that response time doesn't reveal which usernames exist.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("no such user"), bcrypt.DefaultCost)

// Login checks the password and starts a session. The token is only ever
// returned here; the database keeps its hash.
func (s *Store) Login(ctx context.Context, username, password string) (token string, u User, err error) {
	var hash string
	err = s.pool.QueryRow(ctx, `select id, username, name, password_hash from users where username = $1`,
		normalizeUsername(username)).Scan(&u.ID, &u.Username, &u.Name, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
		return "", User{}, ErrBadCredentials
	} else if err != nil {
		return "", User{}, translate(err)
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return "", User{}, ErrBadCredentials
	}
	token = rand.Text()
	if _, err := s.pool.Exec(ctx, `delete from sessions where expires_at < now()`); err != nil {
		return "", User{}, err
	}
	_, err = s.pool.Exec(ctx, `insert into sessions (token_hash, user_id, expires_at) values ($1, $2, $3)`,
		hashToken(token), u.ID, time.Now().Add(sessionLifetime))
	if err != nil {
		return "", User{}, err
	}
	return token, u, nil
}

func (s *Store) Logout(ctx context.Context, token string) error {
	_, err := s.pool.Exec(ctx, `delete from sessions where token_hash = $1`, hashToken(token))
	return err
}

// UserByToken returns ErrNotFound when the session is unknown or has expired.
func (s *Store) UserByToken(ctx context.Context, token string) (User, error) {
	var u User
	err := s.pool.QueryRow(ctx, `
		select u.id, u.username, u.name from sessions s join users u on u.id = s.user_id
		where s.token_hash = $1 and s.expires_at > now()`, hashToken(token)).Scan(&u.ID, &u.Username, &u.Name)
	return u, translate(err)
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
