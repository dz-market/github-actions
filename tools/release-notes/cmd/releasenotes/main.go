package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/dz-market/github-actions/tools/release-notes/internal/releasenotes"
)

func main() {
	options := releasenotes.Options{
		Repository:  os.Getenv("GITHUB_REPOSITORY"),
		ServerURL:   os.Getenv("GITHUB_SERVER_URL"),
		SummaryPath: os.Getenv("GITHUB_STEP_SUMMARY"),
	}

	flag.StringVar(&options.Root, "root", ".", "repository checkout")
	flag.StringVar(&options.Tag, "tag", "", "current release tag")
	flag.StringVar(&options.PreviousTag, "previous-tag", "", "previous release tag override")
	flag.StringVar(&options.Mode, "mode", releasenotes.ModeSingle, "release notes generation mode")
	flag.Parse()

	if options.Tag == "" || flag.NArg() != 0 {
		flag.Usage()

		os.Exit(2)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := releasenotes.Run(ctx, options)

	stop()

	if err != nil {
		fmt.Fprintln(os.Stderr, err)

		os.Exit(1)
	}
}
