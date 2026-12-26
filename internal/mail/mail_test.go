package mail

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"strings"
	"testing"
	"time"

	"github.com/clbi/B-tdelsbasen/internal/store"
)

// fakeServer accepts one message.
func fakeServer(t *testing.T) (addr string, received <-chan string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	messages := make(chan string, 1)
	go func() {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		fmt.Fprint(conn, "220 hi\r\n")
		lines := bufio.NewScanner(conn)
		for lines.Scan() {
			switch line := lines.Text(); {
			case line == "DATA":
				fmt.Fprint(conn, "354 go on\r\n")
				var b strings.Builder
				for lines.Scan() && lines.Text() != "." {
					b.WriteString(lines.Text() + "\r\n")
				}
				messages <- b.String()
				fmt.Fprint(conn, "250 ok\r\n")
			case line == "QUIT":
				fmt.Fprint(conn, "221 bye\r\n")
				return
			default:
				fmt.Fprint(conn, "250 ok\r\n")
			}
		}
	}()
	return l.Addr().String(), messages
}

func TestSend(t *testing.T) {
	addr, received := fakeServer(t)
	env := map[string]string{"SMTP_ADDR": addr, "MAIL_FROM": "Båtdelsbasen <register@example.se>", "MAIL_TO": "firma@example.se"}
	s, err := FromEnv(func(name string) string { return env[name] })
	if err != nil {
		t.Fatal(err)
	}
	i := store.Inquiry{
		InquiryInput: store.InquiryInput{Name: "Örjan", Contact: "orjan@example.se", Message: "Passar den?\n.\nHälsningar"},
		ArticleName:  "Impeller å\r\nBcc: alla@example.se", ArticleNumber: "IMP-1", CreatedAt: time.Now(),
	}
	if err := s.Send(context.Background(), i, "https://example.se/stmarin/#inquiries"); err != nil {
		t.Fatal(err)
	}
	m, err := mail.ReadMessage(strings.NewReader(<-received))
	if err != nil {
		t.Fatal(err)
	}
	if m.Header.Get("Bcc") != "" || m.Header.Get("Reply-To") != "<orjan@example.se>" {
		t.Errorf("got headers %v", m.Header)
	}
	if subject, err := new(mime.WordDecoder).DecodeHeader(m.Header.Get("Subject")); err != nil || !strings.HasPrefix(subject, "Förfrågan om Impeller å") {
		t.Errorf("got subject %q, %v", subject, err)
	}
	b, err := io.ReadAll(quotedprintable.NewReader(m.Body))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Namn: Örjan", "Kontakt: orjan@example.se", "Passar den?", "Hälsningar", "https://example.se/stmarin/#inquiries"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("%q is missing in %s", want, b)
		}
	}
}

func TestFromEnv(t *testing.T) {
	if s, err := FromEnv(func(string) string { return "" }); s != nil || err != nil {
		t.Fatal(s, err)
	}
	if _, err := FromEnv(func(name string) string { return map[string]string{"SMTP_ADDR": "localhost:25"}[name] }); err == nil {
		t.Fatal("accepted a missing address")
	}
}
