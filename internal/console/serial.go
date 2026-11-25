package console

import (
	"fmt"
	"os"

	"github.com/gorilla/websocket"
	"golang.org/x/term"
)

// Serial attaches the terminal to a nova serial console (ws:// or wss:// URL).
// "Ctrl+[ d" disconnects.
func Serial(wsURL string) error {
	con, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		if resp != nil {
			return fmt.Errorf("%v (%s)", err, resp.Status)
		}
		return err
	}
	defer con.Close()

	state, err := term.MakeRaw(int(os.Stdin.Fd()))
	if err != nil {
		return fmt.Errorf("the serial console needs a terminal: %v", err)
	}
	defer term.Restore(int(os.Stdin.Fd()), state)
	t := term.NewTerminal(os.Stdin, "")
	fmt.Fprint(os.Stderr, "\x1b[7m Connected. Type \"Ctrl+[ d\" to disconnect. \x1b[0m\r\n\r\n")

	done := make(chan error, 2)
	go func() {
		for {
			_, msg, err := con.ReadMessage()
			if err != nil {
				done <- err
				return
			}
			t.Write(msg)
		}
	}()
	go func() {
		buf := make([]byte, 256)
		var prev byte
		for {
			n, err := os.Stdin.Read(buf)
			if err != nil {
				done <- err
				return
			}
			if n == 0 {
				continue
			}
			b := buf[:n]
			if (prev == 0x1b && b[0] == 'd') || (n >= 2 && b[n-2] == 0x1b && b[n-1] == 'd') {
				done <- nil
				return
			}
			prev = b[n-1]
			if err := con.WriteMessage(websocket.BinaryMessage, b); err != nil {
				done <- err
				return
			}
		}
	}()
	return <-done
}
