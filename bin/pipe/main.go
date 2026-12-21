// juicemud-pipe connects to a JuiceMUD server over SSH and bridges the session
// to the filesystem: everything the game prints is appended to a file, and
// every line written to a fifo is typed into the game.
//
// It exists so that scripts and AI agents, which can't drive an interactive
// terminal, can play the game with tail, grep, and echo.
package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"syscall"
	"time"

	"golang.org/x/crypto/ssh"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:15000", "Address of the game's SSH server.")
	inPath := flag.String("in", "juicemud.in", "Fifo to read input lines from. Created if missing.")
	outPath := flag.String("out", "juicemud.out", "File to append game output to.")
	flag.Parse()

	if err := run(*addr, *inPath, *outPath); err != nil {
		log.Fatal(err)
	}
}

// crStripper drops carriage returns, so the terminal's CRLF line endings
// become plain newlines that grep and tail handle well.
type crStripper struct {
	w io.Writer
}

func (c crStripper) Write(p []byte) (int, error) {
	if _, err := c.w.Write(bytes.ReplaceAll(p, []byte{'\r'}, nil)); err != nil {
		return 0, err
	}
	return len(p), nil
}

func run(addr, inPath, outPath string) error {
	out, err := os.OpenFile(outPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return fmt.Errorf("opening output file: %w", err)
	}
	defer out.Close()

	if err := syscall.Mkfifo(inPath, 0600); err != nil && !os.IsExist(err) {
		return fmt.Errorf("creating fifo: %w", err)
	}
	// Read-write, so that the fifo always has a writer (us). Opened read-only,
	// the open would block until a writer appears, and reads would hit EOF
	// every time a writer such as `echo` closes it.
	in, err := os.OpenFile(inPath, os.O_RDWR, 0)
	if err != nil {
		return fmt.Errorf("opening fifo: %w", err)
	}
	defer in.Close()

	conn, err := ssh.Dial("tcp", addr, &ssh.ClientConfig{
		// The game ignores SSH-level credentials and asks for its own login,
		// and this tool is for local test servers, so the host key isn't checked.
		User:            "pipe",
		Auth:            []ssh.AuthMethod{ssh.Password("ignored")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         5 * time.Second,
	})
	if err != nil {
		return fmt.Errorf("connecting to %s: %w", addr, err)
	}
	defer conn.Close()

	session, err := conn.NewSession()
	if err != nil {
		return fmt.Errorf("creating session: %w", err)
	}
	defer session.Close()

	session.Stdout = crStripper{out}
	stdin, err := session.StdinPipe()
	if err != nil {
		return fmt.Errorf("getting stdin: %w", err)
	}
	// The game reads input through a line editor that needs a terminal.
	if err := session.RequestPty("dumb", 24, 200, ssh.TerminalModes{}); err != nil {
		return fmt.Errorf("requesting pty: %w", err)
	}
	if err := session.Shell(); err != nil {
		return fmt.Errorf("starting shell: %w", err)
	}

	go func() {
		scanner := bufio.NewScanner(in)
		for scanner.Scan() {
			// A terminal sends carriage return for the enter key.
			if _, err := fmt.Fprintf(stdin, "%s\r", scanner.Text()); err != nil {
				return
			}
		}
	}()

	// Returns when the server closes the session.
	return session.Wait()
}
