// Package app wires the command-line flags to the GitHub or demo client.
package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/wallentx/gh-rulesets-tui/internal/demo"
	"github.com/wallentx/gh-rulesets-tui/internal/github"
	"github.com/wallentx/gh-rulesets-tui/internal/rules"
	"github.com/wallentx/gh-rulesets-tui/internal/tui"
)

var version = "dev"

func Run(args []string) int {
	if err := run(args[1:], os.Stdout); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, "gh rulesets-tui:", err)
		return 1
	}
	return 0
}

func run(args []string, output io.Writer) error {
	flags := flag.NewFlagSet("gh rulesets-tui", flag.ContinueOnError)
	flags.SetOutput(output)
	var repo, org, enterprise string
	flags.StringVar(&repo, "repo", "", "repository OWNER/REPO (defaults to the current checkout)")
	flags.StringVar(&repo, "R", "", "alias for --repo")
	flags.StringVar(&org, "org", "", "organization login")
	flags.StringVar(&enterprise, "enterprise", "", "enterprise slug")
	showVersion := flags.Bool("version", false, "show the build version")
	offline := flags.Bool("demo", false, "try sample rulesets offline, changes stay in memory")
	flags.Usage = func() {
		_, _ = fmt.Fprintln(output, "Usage: gh rulesets-tui [--repo OWNER/REPO | --org NAME | --enterprise SLUG] [--demo]")
		_, _ = fmt.Fprintln(output, "\nBrowse, compare and edit GitHub rulesets. Press ? for shortcuts.")
		_, _ = fmt.Fprintln(output, "Live mode uses gh authentication and respects GH_HOST.")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *showVersion {
		_, err := fmt.Fprintln(output, "gh-rulesets-tui", version)
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q, see --help", flags.Arg(0))
	}

	var scope rules.Scope
	var err error
	for kind, name := range map[string]string{"repo": repo, "org": org, "enterprise": enterprise} {
		if name == "" {
			continue
		}
		if scope.Kind != "" {
			return errors.New("choose one of --repo, --org or --enterprise")
		}
		scope, err = rules.ParseScope(kind + ":" + name)
		if err != nil {
			return err
		}
	}

	var client tui.Client = &github.Client{}
	host := os.Getenv("GH_HOST")
	if host == "" {
		host = "github.com"
	}
	if *offline {
		client = demo.New()
		if scope.Kind == "" {
			scope = demo.Repository
		}
	} else if scope.Kind == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		name, lookupErr := github.CurrentRepo(ctx)
		cancel()
		if lookupErr == nil {
			scope, lookupErr = rules.ParseScope("repo:" + name)
		}
		if lookupErr != nil {
			_, _ = fmt.Fprintln(output, "Could not select the current repository:", lookupErr)
		}
	}
	model := tui.New(client, scope, host, *offline)
	defer model.Close()
	_, err = tea.NewProgram(model).Run()
	return err
}
