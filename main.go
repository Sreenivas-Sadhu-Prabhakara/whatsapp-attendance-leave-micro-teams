// Command whatsapp-attendance-leave-micro-teams keeps the attendance and leave
// record of a five-to-thirty-person team — field staff, hybrid staff, a shop
// and a van — in one append-only register, and prepares the WhatsApp messages
// the owner sends to run it.
//
// It prepares messages. It does not send them, and it cannot: there is no
// WhatsApp API client in this repository, no token, no webhook and no outbound
// network call of any kind. The tool produces the text and a wa.me address; the
// owner clicks it, reads what WhatsApp has put in the box, and presses send.
//
// Attendance and leave are employment records. The ledger is append-only — a
// mistake is corrected by appending a correction that says what was wrong, and
// an entry written up after the day it is for carries the day it was written
// and a reason. Nothing is back-dated quietly. Every entry is hashed together
// with the one before it, so an edit made to the data file outside this tool
// shows up as a broken chain rather than as a clean record.
//
// It is one binary with no dependencies outside the Go standard library, and
// it stores everything in one plain JSON file on the machine it runs on.
package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"time"
)

//go:embed web
var webFiles embed.FS

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "address to listen on; loopback only unless you deliberately change it")
	data := flag.String("data", "./whatsapp-attendance-leave-micro-teams-data.json", "path to the local data file")
	flag.Parse()

	if err := run(*addr, *data); err != nil {
		log.Fatalf("whatsapp-attendance-leave-micro-teams: %v", err)
	}
}

func run(addr, data string) error {
	store, err := OpenStore(data)
	if err != nil {
		return err
	}

	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		return fmt.Errorf("could not open the embedded interface: %w", err)
	}

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("could not listen on %s: %w", addr, err)
	}

	server := &http.Server{
		Handler:           NewServer(store, ui),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	out := log.New(os.Stdout, "", 0)
	out.Printf("Attendance and leave register for micro-teams")
	out.Printf("  open      http://%s", listener.Addr().String())
	out.Printf("  data file %s", store.Path())
	out.Printf("  messages  prepared for you to send; nothing is sent from here")
	out.Printf("  offline   no outbound call of any kind; stop with Ctrl-C")

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
