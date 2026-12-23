// Package cli is the command line of fotosort.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"slices"
	"syscall"
	"time"

	"github.com/benascode/fotosort/go/internal/desktop"
	"github.com/benascode/fotosort/go/internal/web"
)

// Version is set at build time.
var Version = "dev"

// errUsage means that the arguments are wrong.
var errUsage = errors.New("see \"fotosort help\"")

// backgroundVar marks the process that "start -background" leaves behind.
const backgroundVar = "FOTOSORT_BACKGROUND"

// unusedFor is the time without an open page after which it ends.
const unusedFor = time.Minute

// Run executes a command and returns the exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	err := run(args, stdout)
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errUsage):
		fmt.Fprintln(stderr, "fotosort:", err)
		return 2
	}
	fmt.Fprintln(stderr, "fotosort:", err)
	return 1
}

func run(args []string, out io.Writer) error {
	command := "start"
	if len(args) > 0 && slices.Contains([]string{"start", "stop", "install", "uninstall", "language", "version", "help"}, args[0]) {
		command, args = args[0], args[1:]
	}
	if command == "start" {
		return start(args, out)
	}
	if slices.ContainsFunc(args, isHelp) {
		command, args = "help", nil
	}
	if len(args) > 0 && command != "help" && (command != "language" || len(args) > 1) {
		return fmt.Errorf("%s does not take these arguments, %w", command, errUsage)
	}
	switch command {
	case "stop":
		running, err := web.Running()
		if err != nil {
			return err
		}
		if len(running) == 0 {
			say(out, "fotosort is not running.\n")
			return nil
		}
		for _, i := range running {
			err = errors.Join(err, i.Quit())
		}
		if err != nil {
			return err
		}
		say(out, "fotosort has ended. Your input is saved.\n")
	case "install":
		p, err := desktop.Install(Version)
		if err != nil {
			return err
		}
		say(out, "Created %s\nYou can now start fotosort like any other application.\n", p)
	case "uninstall":
		removed, err := desktop.Uninstall()
		if err != nil {
			return err
		}
		if removed {
			say(out, "fotosort is no longer one of the applications. Your photos and your input stay.\n")
		} else {
			say(out, "fotosort is not one of the applications.\n")
		}
	case "language":
		if len(args) > 0 {
			if err := web.SetLanguage(args[0]); err != nil {
				return err
			}
		}
		say(out, "The language is %s.\n", web.Language())
	case "version":
		fmt.Fprintln(out, "fotosort", Version)
	case "help":
		say(out, usage)
	}
	return nil
}

func isHelp(arg string) bool { return arg == "-h" || arg == "-help" || arg == "--help" }

func start(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("start", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	port := flags.Int("port", 0, "")
	noBrowser := flags.Bool("no-browser", false, "")
	background := flags.Bool("background", desktop.Clicked() && len(args) == 0, "")
	version := flags.Bool("version", false, "")
	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		say(out, usage)
		return nil
	} else if err != nil {
		return fmt.Errorf("%w, %w", err, errUsage)
	}
	if *version {
		fmt.Fprintln(out, "fotosort", Version)
		return nil
	}
	if flags.NArg() > 2 {
		return fmt.Errorf("too many folders, %w", errUsage)
	}
	left := os.Getenv(backgroundVar) != ""
	if flags.NArg() == 0 && *port == 0 && !*noBrowser && !left {
		if running, err := web.Running(); err == nil && len(running) > 0 {
			url, err := running[0].Ticket()
			if err != nil {
				return err
			}
			say(out, "fotosort is already running and opens in the browser.\n")
			return openBrowser(url)
		}
	}
	if *background && !left {
		return leave(args, out)
	}
	if !left {
		return serve(*port, !*noBrowser, false, flags.Args(), func(address string) {
			fmt.Fprintln(out, "fotosort", Version)
			say(out, "\nOpen %s\nPress Ctrl+C to quit. Your input is saved, you can continue at any time.\n", address)
		})
	}
	reported := false
	report := func(o outcome) {
		if !reported {
			reported = true
			_ = json.NewEncoder(out).Encode(o)
		}
	}
	err := serve(*port, !*noBrowser, true, flags.Args(), func(address string) { report(outcome{Address: address}) })
	if err != nil {
		report(outcome{Error: err.Error()})
	}
	return err
}

// outcome is what the process in the background reports about its start.
type outcome struct {
	Address string
	Error   string
}

// leave starts the same command again without a terminal and waits until it
// is ready.
func leave(args []string, out io.Writer) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(self, append([]string{"start"}, args...)...) //nolint:gosec // the same program with the same arguments
	cmd.Env = append(os.Environ(), backgroundVar+"=1")
	cmd.SysProcAttr = detached()
	report, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	defer report.Close()
	if err := cmd.Start(); err != nil {
		return err
	}
	var o outcome
	if err := json.NewDecoder(report).Decode(&o); err != nil {
		return fmt.Errorf("fotosort did not start: %w", err)
	}
	if o.Error != "" {
		return errors.New(o.Error)
	}
	say(out, "fotosort runs in the background: %s\nIt ends when you close the page, or with \"fotosort stop\".\n", o.Address)
	return cmd.Process.Release()
}

func serve(port int, browser, background bool, folders []string, ready func(address string)) error {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return err
	}
	defer ln.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	s, err := web.New(ctx, stop, Version)
	if err != nil {
		return err
	}
	retract := func() {}
	defer func() { retract() }() // after Close: "stop" waits for it
	defer s.Close()
	if len(folders) > 0 {
		if err := s.Open(folders[0], append(folders, "")[1]); err != nil {
			return err
		}
	}
	host := ln.Addr().String()
	if r, err := s.Announce(host); err == nil {
		retract = r
	} else if background { // nobody could stop it
		return err
	}
	ready(s.Address(host))
	if browser {
		_ = openBrowser(s.Ticket(host)) // the address is printed as well
	}
	if background {
		go s.QuitWhenClosed(unusedFor)
	}
	srv := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		<-ctx.Done()
		wait, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if srv.Shutdown(wait) != nil { // it lets running requests finish
			_ = srv.Close()
		}
	}()
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	<-finished
	return nil
}

func openBrowser(url string) error {
	name, args := "xdg-open", []string{url}
	switch runtime.GOOS {
	case "darwin":
		name = "/usr/bin/open"
	case "windows":
		name, args = "rundll32", []string{"url.dll,FileProtocolHandler", url}
	}
	return exec.Command(name, args...).Start()
}
