package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"time"
)

var (
	version          = "v0.0.0"
	commit           = "dev"
	defaultRepoOwner = "Pycnocline"
	defaultRepoName  = "on-the-go"
)

func main() {
	var (
		addr      string
		noBrowser bool
		showVer   bool
	)

	flag.StringVar(&addr, "addr", "0.0.0.0:47990", "HTTP listen address")
	flag.BoolVar(&noBrowser, "no-browser", false, "do not open the browser automatically")
	flag.BoolVar(&showVer, "version", false, "print version and exit")
	flag.Parse()

	if showVer {
		fmt.Printf("on-the-go %s (%s)\n", version, commit)
		return
	}

	cfg, err := loadConfig()
	if err != nil {
		log.Printf("config warning: %v", err)
	}
	if cfg.RepoOwner == "" {
		cfg.RepoOwner = defaultRepoOwner
	}
	if cfg.RepoName == "" {
		cfg.RepoName = defaultRepoName
	}

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		log.Printf("listen %s failed: %v; falling back to an ephemeral port", addr, err)
		listener, err = net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			log.Fatalf("start server: %v", err)
		}
	}

	app := newApp(cfg, listener.Addr())
	server := &http.Server{
		Handler:           app.routes(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("server error: %v", err)
			stop()
		}
	}()

	url := browserURL(listener.Addr())
	fmt.Printf("on-the-go %s is running at %s\n", version, url)
	for _, transferURL := range transferURLs(listener.Addr()) {
		fmt.Printf("text transfer: %s\n", transferURL)
	}
	if !noBrowser {
		if err := openBrowser(url); err != nil {
			log.Printf("open browser warning: %v", err)
		}
	}

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = server.Shutdown(shutdownCtx)
}

func openBrowser(url string) error {
	var candidates [][]string
	switch runtime.GOOS {
	case "windows":
		candidates = [][]string{{"rundll32", "url.dll,FileProtocolHandler", url}}
	case "darwin":
		candidates = [][]string{{"open", url}}
	default:
		candidates = [][]string{
			{"xdg-open", url},
			{"gio", "open", url},
		}
	}

	var errs []string
	for _, candidate := range candidates {
		if _, err := exec.LookPath(candidate[0]); err != nil {
			errs = append(errs, err.Error())
			continue
		}
		cmd := exec.Command(candidate[0], candidate[1:]...)
		if err := cmd.Start(); err != nil {
			errs = append(errs, err.Error())
			continue
		}
		return nil
	}
	return errors.New(strings.Join(errs, "; "))
}
