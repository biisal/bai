package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"

	"github.com/biisal/bai/internal/config"
	"github.com/biisal/bai/internal/consts"
	"github.com/biisal/bai/internal/git"
)

func main() {
	os.Exit(run())
}

func run() int {
	configFilePath := flag.String("config", config.DefaultConfigPath(), "path to config file")
	dev := flag.Bool("dev", false, "enable development mode")

	version := flag.Bool("version", false, "print version")
	flag.BoolVar(version, "v", false, "print version")

	help := flag.Bool("help", false, "print help")
	flag.BoolVar(help, "h", false, "print help")

	flag.Parse()

	if *version {
		fmt.Println(consts.Version)
		return 0
	}

	cfg, err := config.Load(*configFilePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load config: %v\n", err)
		return 1
	}

	firstArg := ""
	args := flag.Args()
	if len(args) > 0 {
		firstArg = args[0]
	}

	type command struct {
		handler     func() int
		description string
	}

	commands := map[string]command{
		"git": {
			handler: func() int {
				ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
				defer stop()

				err := git.New(cfg.GitDirName).Passthrough(ctx, args[1:]...)

				var exitErr *exec.ExitError
				switch {
				case err == nil:
					return 0
				case errors.As(err, &exitErr):
					return exitErr.ExitCode()
				default:
					fmt.Fprintln(os.Stderr, "error:", err)
					return 1
				}
			},
			description: "this is git command description",
		},
		"web": {
			handler: func() int {
				return runWeb(cfg, *configFilePath, *dev, args[1:])
			},
			description: "this is web command description",
		},
	}
	if cmd, ok := commands[firstArg]; ok {
		if cmd.handler != nil {
			return cmd.handler()
		}
	}

	if err := start(cfg, *configFilePath, *dev); err != nil {
		fmt.Fprintf(os.Stderr, "Oof: %v\n", err)
		return 1
	}

	return 0
}
