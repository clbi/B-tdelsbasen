package mail

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/mail"
	"net/textproto"
	"strings"
	"time"

	"github.com/clbi/B-tdelsbasen/internal/store"
)

var (
	ErrNotSetUp    = errors.New("mail is not set up")
	ErrBadAddress  = errors.New("not a mail address")
	ErrKeyRefused  = errors.New("the mail service does not accept the key")
	ErrMailRefused = errors.New("the mail service does not accept the message")
	ErrUnreachable = errors.New("the mail service can't be reached")
)

// Two ports, since some networks close the usual one.
var resendAddrs = []string{"smtp.resend.com:465", "smtp.resend.com:2465"}

// Mailer sends with the settings that were saved last in the register, or
// otherwise with those the server was started with.
type Mailer struct {
	Store *store.Store
	// Server is nil if the server was started without mail settings.
	Server *Sender
	// Addrs is where to reach Resend. Only tests need to set it.
	Addrs []string
}

// Status says how mail is set up, without the key.
type Status struct {
	Ready    bool   `json:"ready"`
	KeySaved bool   `json:"key_saved"` // in the register
	From     string `json:"from"`
	To       string `json:"to"`
}

// Input is what staff enter. An empty key keeps the saved one.
type Input struct {
	APIKey string `json:"api_key"`
	From   string `json:"from"`
	To     string `json:"to"`
}

func (m *Mailer) Status(ctx context.Context) (Status, error) {
	saved, err := m.Store.MailSettings(ctx)
	switch {
	case err == nil:
		return Status{Ready: true, KeySaved: true, From: saved.From, To: saved.To}, nil
	case !errors.Is(err, store.ErrNotFound):
		return Status{}, err
	case m.Server != nil:
		return Status{Ready: true, From: m.Server.from.String(), To: m.Server.to.String()}, nil
	}
	return Status{}, nil
}

// Sender returns ErrNotSetUp if there are no settings.
func (m *Mailer) Sender(ctx context.Context) (*Sender, error) {
	saved, err := m.Store.MailSettings(ctx)
	switch {
	case err == nil:
		return m.resend(saved)
	case !errors.Is(err, store.ErrNotFound):
		return nil, err
	case m.Server != nil:
		return m.Server, nil
	}
	return nil, ErrNotSetUp
}

// Save logs in to Resend with the settings and keeps them only if that works.
func (m *Mailer) Save(ctx context.Context, in Input) error {
	next := store.MailSettings{APIKey: strings.TrimSpace(in.APIKey), From: strings.TrimSpace(in.From), To: strings.TrimSpace(in.To)}
	if next.APIKey == "" {
		saved, err := m.Store.MailSettings(ctx)
		if errors.Is(err, store.ErrNotFound) {
			return ErrKeyRefused
		}
		if err != nil {
			return err
		}
		next.APIKey = saved.APIKey
	}
	// Something else than a key was pasted.
	if len(next.APIKey) > 200 || strings.ContainsFunc(next.APIKey, func(r rune) bool { return r <= ' ' || r > '~' }) {
		return ErrKeyRefused
	}
	s, err := m.resend(next)
	if err != nil {
		return err
	}
	if err := s.check(ctx); err != nil {
		return explain(err, ErrKeyRefused)
	}
	return m.Store.SaveMailSettings(ctx, next)
}

// SendTest mails the firm.
func (m *Mailer) SendTest(ctx context.Context) error {
	s, err := m.Sender(ctx)
	if err != nil {
		return err
	}
	id := "test-" + rand.Text()
	b := s.message("Provmejl från Båtdelsbasen", "", id, time.Now(),
		"Det här är ett provmejl från registret. Mejlen om förfrågningar från kunder kommer fram hit.\n")
	return explain(s.deliver(ctx, b), ErrMailRefused)
}

func (m *Mailer) resend(settings store.MailSettings) (*Sender, error) {
	s := &Sender{addrs: m.Addrs, username: "resend", password: settings.APIKey}
	if s.addrs == nil {
		s.addrs = resendAddrs
	}
	var err error
	if s.from, err = mail.ParseAddress(settings.From); err != nil {
		return nil, fmt.Errorf("from: %w", ErrBadAddress)
	}
	if s.to, err = mail.ParseAddress(settings.To); err != nil {
		return nil, fmt.Errorf("to: %w", ErrBadAddress)
	}
	return s, nil
}

// explain tells a definite no (5xx), which is reported as refused, from trouble that may pass.
func explain(err, refused error) error {
	if err == nil {
		return nil
	}
	var answer *textproto.Error
	if errors.As(err, &answer) && answer.Code >= 500 {
		return fmt.Errorf("%w: %w", refused, err)
	}
	return fmt.Errorf("%w: %w", ErrUnreachable, err)
}
