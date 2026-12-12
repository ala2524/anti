package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// Build-time version variables (overridable via -ldflags -X main.*=...).
var (
	Version   = "dev"
	Commit    = "none"
	BuildDate = "unknown"
)

//go:embed all:ui
var embeddedUI embed.FS

func main() {
	var (
		port        int
		noOpen      bool
		antiPath    string
		portable    bool
		dataDir     string
		showVersion bool
	)

	flag.IntVar(&port, "port", 0, "TCP port to listen on 127.0.0.1 (0 picks a free port)")
	flag.BoolVar(&noOpen, "no-open", false, "Do not automatically open the desktop browser window")
	flag.StringVar(&antiPath, "anti-path", "", "Explicit path to anti executable")
	flag.BoolVar(&portable, "portable", false, "Force portable data directory next to executable")
	flag.StringVar(&dataDir, "data-dir", "", "Explicit data directory path")
	flag.BoolVar(&showVersion, "version", false, "Print version information and exit")
	flag.Parse()

	if showVersion {
		fmt.Printf("anti-gui %s (commit %s, built %s)\n", Version, Commit, BuildDate)
		return
	}

	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: listen on 127.0.0.1:%d: %v\n", port, err)
		os.Exit(1)
	}
	defer ln.Close()

	addr := ln.Addr().String()
	url := "http://" + addr
	boundPort := 0
	if tcpAddr, ok := ln.Addr().(*net.TCPAddr); ok {
		boundPort = tcpAddr.Port
	}

	sessionToken, err := generateSessionToken()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: generate session token: %v\n", err)
		os.Exit(1)
	}

	rootCtx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()

	app := NewApp(AppConfig{
		AntiPath:                 antiPath,
		ForcePort:                portable,
		ForceDataDir:             dataDir,
		ShutdownFn:               stopSignals,
		AutoShutdownOnDisconnect: !noOpen,
		SessionToken:             sessionToken,
	})

	uiSub, err := fs.Sub(embeddedUI, "ui")
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: embedded UI unavailable: %v\n", err)
		os.Exit(1)
	}

	mux := http.NewServeMux()
	app.registerRoutes(mux)

	srv := &http.Server{
		Handler:           app.wrapSecurityHandler(mux, uiSub, boundPort),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		if serveErr := srv.Serve(ln); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errCh <- serveErr
			return
		}
		errCh <- nil
	}()

	fmt.Printf("anti-gui listening at %s\n", url)

	if !noOpen {
		if openErr := openAppWindow(url); openErr != nil {
			fmt.Fprintf(os.Stderr, "warning: could not launch browser window: %v\n", openErr)
		}
	}

	select {
	case <-rootCtx.Done():
	case serveErr := <-errCh:
		if serveErr != nil {
			fmt.Fprintf(os.Stderr, "error: server failed: %v\n", serveErr)
			os.Exit(1)
		}
		return
	}

	app.stopAllJobs()
	shutCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if shutErr := srv.Shutdown(shutCtx); shutErr != nil {
		_ = srv.Close()
	}
	<-errCh
}
