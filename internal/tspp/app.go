package tspp

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

var Version = "0.2.0"

var ErrInterrupted = errors.New("interrupted")

func Main(args []string) int {
	usageName := filepath.Base(os.Args[0])

	fs := flag.NewFlagSet(usageName, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	versionFlag := fs.Bool("version", false, "print version and exit")
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s [args passed to tsp]\n\n", usageName)
		fmt.Fprintf(os.Stderr, "Without arguments, %s opens a TUI for task-spooler.\n", usageName)
		fmt.Fprintf(os.Stderr, "With any arguments, %s forwards them directly to tsp.\n\n", usageName)
		fmt.Fprintf(os.Stderr, "Options:\n")
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	if *versionFlag {
		fmt.Println(Version)
		return 0
	}

	if fs.NArg() > 0 {
		if err := ForwardToTSP(fs.Args()); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	}

	manager, err := NewManager()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}

	ui := NewTUI(manager)
	if err := ui.Run(); err != nil {
		if errors.Is(err, ErrInterrupted) {
			return 130
		}
		fmt.Fprintf(os.Stderr, "tspp: %v\n", err)
		return 1
	}
	return 0
}
