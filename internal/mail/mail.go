// Package mail tells the firm about new inquiries.
package mail

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"

	"github.com/clbi/B-tdelsbasen/internal/store"
)

type Sender struct {
	addrs    []string // host:port, tried in order
	username string
	password string
	from, to *mail.Address
}

// FromEnv reads SMTP_ADDR, SMTP_USERNAME, SMTP_PASSWORD, MAIL_FROM and MAIL_TO.
// It returns nil if SMTP_ADDR is not set.
func FromEnv(getenv func(string) string) (*Sender, error) {
	addr := getenv("SMTP_ADDR")
	s := &Sender{addrs: []string{addr}, username: getenv("SMTP_USERNAME"), password: getenv("SMTP_PASSWORD")}
	if addr == "" {
		return nil, nil
	}
	var err error
	if _, _, err = net.SplitHostPort(addr); err != nil {
		return nil, fmt.Errorf("SMTP_ADDR: %w", err)
	}
	if s.from, err = mail.ParseAddress(getenv("MAIL_FROM")); err != nil {
		return nil, fmt.Errorf("MAIL_FROM: %w", err)
	}
	if s.to, err = mail.ParseAddress(getenv("MAIL_TO")); err != nil {
		return nil, fmt.Errorf("MAIL_TO: %w", err)
	}
	return s, nil
}

// Send mails the firm about one inquiry. link leads to the inquiries in the register.
func (s *Sender) Send(ctx context.Context, i store.Inquiry, link string) error {
	replyTo := ""
	if a, err := mail.ParseAddress(i.Contact); err == nil {
		replyTo = a.Address
	}
	body := fmt.Sprintf("%s (%s)\n\nNamn: %s\nKontakt: %s\n\n%s\n\nMarkera den som besvarad i registret:\n%s\n",
		i.ArticleName, i.ArticleNumber, i.Name, i.Contact, i.Message, link)
	id := fmt.Sprintf("inquiry-%d-%d", i.ID, i.CreatedAt.UnixMicro())
	return s.deliver(ctx, s.message(fmt.Sprintf("Förfrågan om %s (%s)", i.ArticleName, i.ArticleNumber), replyTo, id, i.CreatedAt, body))
}

func (s *Sender) deliver(ctx context.Context, message []byte) error {
	return s.session(ctx, func(c *smtp.Client) error {
		if err := c.Mail(s.from.Address); err != nil {
			return err
		}
		if err := c.Rcpt(s.to.Address); err != nil {
			return err
		}
		w, err := c.Data()
		if err != nil {
			return err
		}
		if _, err := w.Write(message); err != nil {
			return err
		}
		return w.Close()
	})
}

// check logs in without sending anything.
func (s *Sender) check(ctx context.Context) error {
	return s.session(ctx, func(*smtp.Client) error { return nil })
}

// session does something while logged in to the server.
func (s *Sender) session(ctx context.Context, do func(*smtp.Client) error) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	conn, host, err := s.dial(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	if ok, _ := c.Extension("STARTTLS"); ok {
		if err := c.StartTLS(&tls.Config{ServerName: host}); err != nil {
			return err
		}
	}
	if s.username != "" {
		// Refuses to send the password unencrypted.
		if err := c.Auth(smtp.PlainAuth("", s.username, s.password, host)); err != nil {
			return err
		}
	}
	if err := do(c); err != nil {
		return err
	}
	_ = c.Quit() // what was asked for is done already
	return nil
}

// dial connects to the first address that answers.
func (s *Sender) dial(ctx context.Context) (conn net.Conn, host string, err error) {
	dialer := &net.Dialer{Timeout: 8 * time.Second}
	var failed error
	for _, addr := range s.addrs {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, "", err
		}
		if port == "465" || port == "2465" { // encrypted from the start
			conn, err = (&tls.Dialer{NetDialer: dialer}).DialContext(ctx, "tcp", addr)
		} else {
			conn, err = dialer.DialContext(ctx, "tcp", addr)
		}
		if err == nil {
			return conn, host, nil
		}
		failed = errors.Join(failed, err)
	}
	return nil, "", failed
}

// message builds a mail. id is the same if the same mail is sent again.
func (s *Sender) message(subject, replyTo, id string, date time.Time, body string) []byte {
	var b bytes.Buffer
	header := func(name, value string) { fmt.Fprintf(&b, "%s: %s\r\n", name, value) }
	header("From", s.from.String())
	header("To", s.to.String())
	if replyTo != "" {
		header("Reply-To", (&mail.Address{Address: replyTo}).String())
	}
	// Encoding also takes care of line breaks, which could otherwise add headers.
	header("Subject", mime.QEncoding.Encode("utf-8", subject))
	header("Date", date.Format(time.RFC1123Z))
	_, domain, _ := strings.Cut(s.from.Address, "@")
	header("Message-ID", fmt.Sprintf("<%s@%s>", id, domain))
	// Resend sends only once per key, also if this program could not note that the mail went away.
	header("Resend-Idempotency-Key", id)
	header("MIME-Version", "1.0")
	header("Content-Type", "text/plain; charset=utf-8")
	header("Content-Transfer-Encoding", "quoted-printable")
	b.WriteString("\r\n")
	w := quotedprintable.NewWriter(&b)
	fmt.Fprint(w, body)
	w.Close() // writes to memory
	return b.Bytes()
}
