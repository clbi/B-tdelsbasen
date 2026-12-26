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
	"time"

	"github.com/clbi/B-tdelsbasen/internal/store"
)

type Sender struct {
	addr     string // host:port
	host     string
	username string
	password string
	from, to *mail.Address
}

// FromEnv reads SMTP_ADDR, SMTP_USERNAME, SMTP_PASSWORD, MAIL_FROM and MAIL_TO.
// It returns nil if SMTP_ADDR is not set.
func FromEnv(getenv func(string) string) (*Sender, error) {
	s := &Sender{addr: getenv("SMTP_ADDR"), username: getenv("SMTP_USERNAME"), password: getenv("SMTP_PASSWORD")}
	if s.addr == "" {
		return nil, nil
	}
	var err error
	if s.host, _, err = net.SplitHostPort(s.addr); err != nil {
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
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	conn, err := s.dial(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}
	c, err := smtp.NewClient(conn, s.host)
	if err != nil {
		return err
	}
	if ok, _ := c.Extension("STARTTLS"); ok {
		if err := c.StartTLS(&tls.Config{ServerName: s.host}); err != nil {
			return err
		}
	}
	if s.username != "" {
		// Refuses to send the password unencrypted.
		if err := c.Auth(smtp.PlainAuth("", s.username, s.password, s.host)); err != nil {
			return err
		}
	}
	if err := errors.Join(c.Mail(s.from.Address), c.Rcpt(s.to.Address)); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(s.message(i, link)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	_ = c.Quit() // the message is accepted already
	return nil
}

func (s *Sender) dial(ctx context.Context) (net.Conn, error) {
	if _, port, _ := net.SplitHostPort(s.addr); port == "465" || port == "2465" { // encrypted from the start
		return (&tls.Dialer{}).DialContext(ctx, "tcp", s.addr)
	}
	return (&net.Dialer{}).DialContext(ctx, "tcp", s.addr)
}

func (s *Sender) message(i store.Inquiry, link string) []byte {
	var b bytes.Buffer
	header := func(name, value string) { fmt.Fprintf(&b, "%s: %s\r\n", name, value) }
	header("From", s.from.String())
	header("To", s.to.String())
	if a, err := mail.ParseAddress(i.Contact); err == nil {
		header("Reply-To", (&mail.Address{Address: a.Address}).String())
	}
	// Encoding also takes care of line breaks, which could otherwise add headers.
	header("Subject", mime.QEncoding.Encode("utf-8", fmt.Sprintf("Förfrågan om %s (%s)", i.ArticleName, i.ArticleNumber)))
	header("Date", i.CreatedAt.Format(time.RFC1123Z))
	header("Message-ID", fmt.Sprintf("<inquiry-%d-%d@%s>", i.ID, i.CreatedAt.Unix(), s.host))
	// Resend sends only once per key, also if this program could not note that the mail went away.
	header("Resend-Idempotency-Key", fmt.Sprintf("inquiry-%d-%d", i.ID, i.CreatedAt.UnixMicro()))
	header("MIME-Version", "1.0")
	header("Content-Type", "text/plain; charset=utf-8")
	header("Content-Transfer-Encoding", "quoted-printable")
	b.WriteString("\r\n")
	w := quotedprintable.NewWriter(&b)
	fmt.Fprintf(w, "%s (%s)\n\nNamn: %s\nKontakt: %s\n\n%s\n\nMarkera den som besvarad i registret:\n%s\n",
		i.ArticleName, i.ArticleNumber, i.Name, i.Contact, i.Message, link)
	w.Close() // writes to memory
	return b.Bytes()
}
