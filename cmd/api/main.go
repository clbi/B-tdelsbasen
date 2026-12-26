// Command api serves the register. "api adduser" creates a staff account.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/clbi/B-tdelsbasen/internal/httpapi"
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
	s, err := store.Open(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer s.Close()
	switch {
	case len(args) == 0:
		return serve(ctx, s)
	case args[0] == "adduser":
		return addUser(ctx, s, args[1:])
	}
	return fmt.Errorf("unknown command %q", args[0])
}

func serve(ctx context.Context, s *store.Store) error {
	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           httpapi.New(s),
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

func addUser(ctx context.Context, s *store.Store, args []string) error {
	flags := flag.NewFlagSet("adduser", flag.ContinueOnError)
	username := flags.String("username", "", "what the person logs in with")
	name := flags.String("name", "", "the name shown in the stock history")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *username == "" || *name == "" {
		return errors.New("-username and -name are required")
	}
	// Read from stdin, so that the password doesn't end up in the shell history.
	fmt.Fprint(os.Stderr, "Password: ")
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && line == "" {
		return fmt.Errorf("read password: %w", err)
	}
	u, err := s.CreateUser(ctx, *username, *name, strings.TrimRight(line, "\r\n"))
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "\nCreated %s\n", u.Username)
	return nil
}
