//go:build !windows

// On other systems the client is served to an ordinary browser, for development only.
package main

import (
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/clbi/B-tdelsbasen/client/desktop"
)

// memory forgets everything when the program ends.
type memory struct{ server string }

func (m memory) Load() (server, token string, err error) { return m.server, "", nil }
func (memory) SaveServer(string) error                   { return nil }
func (memory) SaveToken(string) error                    { return nil }

// drives lets the folder in USB_DIR stand in for a USB drive.
func drives() ([]desktop.Drive, error) {
	dir := os.Getenv("USB_DIR")
	if _, err := os.Stat(dir); err != nil {
		return nil, nil // not plugged in
	}
	return []desktop.Drive{{Path: dir, Name: "USB-minne", Free: 1 << 30}}, nil
}

func main() {
	addr := os.Getenv("CLIENT_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8090"
	}
	ui, err := desktop.New(memory{os.Getenv("API_URL")}, assets(), func(url string) error {
		fmt.Println("Log in here:", url)
		return nil
	}, drives)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Client on http://" + addr)
	log.Fatal(http.ListenAndServe(addr, ui))
}
