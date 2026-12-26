// Command api serves the register. "api adduser" creates a staff account,
// "api invite" makes a link for adding a passkey to an account that exists, and
// "api restore" fills an empty database from a backup.
package main

import (
	"archive/zip"
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/clbi/B-tdelsbasen/internal/auth"
	"github.com/clbi/B-tdelsbasen/internal/httpapi"
	"github.com/clbi/B-tdelsbasen/internal/mail"
	"github.com/clbi/B-tdelsbasen/internal/store"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return errors.New("DATABASE_URL is not set")
	}
	if len(args) > 0 && args[0] == "restore" {
		return restore(ctx, databaseURL, args[1:]) // before the tables are created
	}
	s, err := store.Open(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer s.Close()
	publicURL := os.Getenv("PUBLIC_URL")
	if publicURL == "" {
		publicURL = "http://localhost:8080"
	}
	au, err := auth.New(s, publicURL)
	if err != nil {
		return err
	}
	switch {
	case len(args) == 0:
		return serve(ctx, s, au, publicURL)
	case args[0] == "adduser":
		return addUser(ctx, s, au, args[1:])
	case args[0] == "invite":
		return invite(ctx, s, au, args[1:])
	}
	return fmt.Errorf("unknown command %q", args[0])
}

func serve(ctx context.Context, s *store.Store, au *auth.Auth, publicURL string) error {
	sender, err := mail.FromEnv(os.Getenv)
	if err != nil {
		return err
	}
	mailer := &mail.Mailer{Store: s, Server: sender}
	go tendInquiries(ctx, s, mailer, publicURL+auth.WebPath+"/#inquiries")
	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           httpapi.New(s, au, mailer),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	slog.Info("listening", "addr", addr)
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

// tendInquiries mails the firm about new inquiries and removes old ones, every minute.
func tendInquiries(ctx context.Context, s *store.Store, mailer *mail.Mailer, link string) {
	for {
		if err := s.DeleteOldInquiries(ctx); err != nil && ctx.Err() == nil {
			slog.Error("could not delete old inquiries", "error", err)
		}
		// Looked up every time, since staff can change the settings in the register.
		sender, err := mailer.Sender(ctx)
		if err == nil {
			err = mailInquiries(ctx, s, sender, link)
		}
		if err != nil && !errors.Is(err, mail.ErrNotSetUp) && ctx.Err() == nil {
			slog.Error("could not mail about inquiries, will try again", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
		}
	}
}

func mailInquiries(ctx context.Context, s *store.Store, sender *mail.Sender, link string) error {
	inquiries, err := s.UnmailedInquiries(ctx)
	if err != nil {
		return err
	}
	var failed error
	for _, i := range inquiries {
		err := sender.Send(ctx, i, link)
		if err == nil {
			err = s.InquiryMailed(ctx, i.ID)
		}
		failed = errors.Join(failed, err)
	}
	return failed
}

func addUser(ctx context.Context, s *store.Store, au *auth.Auth, args []string) error {
	flags := flag.NewFlagSet("adduser", flag.ContinueOnError)
	username := flags.String("username", "", "short name for the account")
	name := flags.String("name", "", "the name shown in the stock history")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *username == "" || *name == "" {
		return errors.New("-username and -name are required")
	}
	u, err := s.CreateUser(ctx, *username, *name)
	if err != nil {
		return err
	}
	return printInvite(ctx, au, u)
}

func invite(ctx context.Context, s *store.Store, au *auth.Auth, args []string) error {
	flags := flag.NewFlagSet("invite", flag.ContinueOnError)
	username := flags.String("username", "", "the account to add a passkey to")
	reset := flags.Bool("reset", false, "first remove the account's passkeys and log it out everywhere")
	if err := flags.Parse(args); err != nil {
		return err
	}
	u, err := s.UserByUsername(ctx, *username)
	if err != nil {
		return fmt.Errorf("user %q: %w", *username, err)
	}
	if *reset {
		if err := s.ResetUser(ctx, u.ID); err != nil {
			return err
		}
	}
	return printInvite(ctx, au, u)
}

func printInvite(ctx context.Context, au *auth.Auth, u store.User) error {
	link, err := au.Invite(ctx, u.ID)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "%s can create a passkey here. The link works once, within 24 hours:\n", u.Name)
	fmt.Println(link)
	return nil
}

func restore(ctx context.Context, databaseURL string, args []string) error {
	flags := flag.NewFlagSet("restore", flag.ContinueOnError)
	path := flags.String("file", "", "the backup to restore")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *path == "" {
		return errors.New("-file is required")
	}
	backup, err := zip.OpenReader(*path)
	if err != nil {
		return fmt.Errorf("open the backup: %w", err)
	}
	defer backup.Close()
	if err := store.Restore(ctx, databaseURL, &backup.Reader); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "The register is restored. Passkeys are not in the backup, so make a link for one of the staff with \"api invite\". They can invite the others.")
	return nil
}
