// Package web serves a local web UI on top of the commands.
package web

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strconv"
	"syscall"
	"time"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

func init() {
	cli.Register("web", cli.Cmd{
		Name: "web", Help: "Open a web UI on a random localhost port (also: --web)",
		Flags: []cli.Flag{
			cli.Int("port", "Listen on this port (default: random)"),
			cli.Bool("no-browser", "Do not open a browser, only print the URL"),
		},
		Run: run,
	})
}

func run(c *cli.Ctx) error {
	r, err := c.Runner()
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(c.Int("port"))))
	if err != nil {
		return err
	}
	s := New(r, ln.Addr().(*net.TCPAddr).Port)
	url := s.URL()
	fmt.Fprintf(c.Out, "openstacg web UI: %s\nPress Ctrl+C to stop.\n", url)
	if !c.Bool("no-browser") {
		if err := openBrowser(url); err != nil {
			c.Warn("cannot open a browser: %v", err)
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv := &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		srv.Shutdown(sctx)
	}()
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func newToken() string {
	b := make([]byte, 32)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func openBrowser(url string) error {
	opener := "xdg-open"
	if runtime.GOOS == "darwin" {
		opener = "open"
	}
	cmd := exec.Command(opener, url)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}
