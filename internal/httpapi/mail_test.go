package httpapi_test

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
)

// fakeResend accepts one key and passes on the messages it gets.
func fakeResend(t *testing.T, key string) (addr string, received <-chan string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	messages := make(chan string, 10)
	login := "AUTH PLAIN " + base64.StdEncoding.EncodeToString([]byte("\x00resend\x00"+key))
	serve := func(conn net.Conn) {
		defer conn.Close()
		fmt.Fprint(conn, "220 hi\r\n")
		lines := bufio.NewScanner(conn)
		for lines.Scan() {
			switch line := lines.Text(); {
			case strings.HasPrefix(line, "EHLO"):
				fmt.Fprint(conn, "250-hi\r\n250 AUTH PLAIN\r\n")
			case strings.HasPrefix(line, "AUTH") && line != login:
				fmt.Fprint(conn, "535 wrong key\r\n")
			case strings.HasPrefix(line, "AUTH"):
				fmt.Fprint(conn, "235 ok\r\n")
			case strings.HasPrefix(line, "MAIL FROM:<unverified@"):
				fmt.Fprint(conn, "550 the domain is not verified\r\n")
			case line == "DATA":
				fmt.Fprint(conn, "354 go on\r\n")
				var b strings.Builder
				for lines.Scan() && lines.Text() != "." {
					b.WriteString(lines.Text() + "\n")
				}
				messages <- b.String()
				fmt.Fprint(conn, "250 ok\r\n")
			default:
				fmt.Fprint(conn, "250 ok\r\n")
			}
		}
	}
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go serve(conn)
		}
	}()
	return l.Addr().String(), messages
}

type mailStatus struct {
	Ready    bool
	KeySaved bool `json:"key_saved"`
	From, To string
}

func TestMailSettings(t *testing.T) {
	const key = "re_secret_123"
	c := newClient(t)
	settings := m{"api_key": " " + key + "\n", "from": "register@example.se", "to": "firma@example.se"}
	c.wantStatus(c.anyone("GET", "/api/mail", nil), 401)
	c.wantStatus(c.anyone("PUT", "/api/mail", settings), 401)
	c.wantStatus(c.anyone("POST", "/api/mail/test", nil), 401)
	c.fails("POST", "/api/mail/test", nil, 409, "mail_not_set_up")
	c.fails("PUT", "/api/mail", settings, 503, "mail_unreachable")

	addr, received := fakeResend(t, key)
	c.mailer.Addrs = append(c.mailer.Addrs, addr) // the first one still doesn't answer
	c.fails("PUT", "/api/mail", m{"api_key": "", "from": "a@example.se", "to": "b@example.se"}, 422, "mail_key_refused")
	c.fails("PUT", "/api/mail", m{"api_key": "re_wrong", "from": "a@example.se", "to": "b@example.se"}, 422, "mail_key_refused")
	c.fails("PUT", "/api/mail", m{"api_key": key, "from": "nobody", "to": "b@example.se"}, 422, "mail_address")
	var status mailStatus
	c.do("GET", "/api/mail", nil, 200, &status)
	if status != (mailStatus{}) {
		t.Fatalf("something refused was saved: %+v", status)
	}

	c.do("PUT", "/api/mail", settings, 200, &status)
	if status != (mailStatus{true, true, "register@example.se", "firma@example.se"}) {
		t.Fatalf("got %+v", status)
	}
	if b := c.download("/api/mail"); bytes.Contains(b, []byte(key)) {
		t.Fatalf("the key can be read back: %s", b)
	}
	if len(received) != 0 {
		t.Fatal("a mail was sent before anyone asked for it")
	}
	// An empty key keeps the saved one.
	c.do("PUT", "/api/mail", m{"api_key": "", "from": "register@example.se", "to": "ny@example.se"}, 200, &status)
	c.do("POST", "/api/mail/test", nil, 204, nil)
	if message := <-received; !strings.Contains(message, "To: <ny@example.se>") {
		t.Fatalf("got %s", message)
	}
	c.do("PUT", "/api/mail", m{"api_key": "", "from": "unverified@example.se", "to": "ny@example.se"}, 200, nil)
	c.fails("POST", "/api/mail/test", nil, 422, "mail_refused")

	// Neither a backup nor a restore touches the settings.
	b := c.download("/api/backup")
	archive, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range archive.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(r)
		if err != nil || bytes.Contains(content, []byte(key)) {
			t.Fatalf("%s: the key is in the backup, or %v", f.Name, err)
		}
	}
	if err := c.store.Replace(t.Context(), archive); err != nil {
		t.Fatal(err)
	}
	if saved, err := c.store.MailSettings(t.Context()); err != nil || saved.APIKey != key {
		t.Fatalf("the restore changed the settings: %v", err)
	}
}
