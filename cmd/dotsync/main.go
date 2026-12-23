package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

var buildVersion = "dev"

const help = `Usage: dotsync install [options] [directory]
       dotsync status [options]
       dotsync diff [options]
       dotsync diff --source [options] [directory]
       dotsync uninstall [options]
       dotsync restore [--mode | --content] [options] path
       dotsync adopt [--force] [options] path
       dotsync forget [options] path
       dotsync override [options] path
       dotsync override --list
       dotsync override --clear path

  install    Apply dotsync.toml from directory (default: current directory)
  status     Check managed paths against the last deployment
  diff       Show local changes since the last deployment
  uninstall  Remove managed files from the selected home

  restore    Restore deployed contents and mode, or just --content or --mode
  adopt      Copy local contents into the existing source, preserving its mode
  forget     Drop ownership without touching the destination
  override   Allow the next install to replace or delete this local file once

Install and diff --source take a directory (default: .) and tags.
Each home is bound to one checkout.
Use either --tags (commas) or tags_file (whitespace, no comments).
Dropping a tag can remove files.
Place options before paths. Relative paths start in the working directory.
File commands must target a path inside the selected home.

      --source           Compare deployed snapshots with selected sources (diff only)
  -n, --dry-run          Preview without writing or prompting
      --home DIR         Use DIR for files and state (default $HOME)
  -t, --tags LIST        Select comma-separated tags (repeatable)
      --strict           Stop before writing on any planning conflict (default)
  -i, --interactive      Ask about conflicts before applying changes
  -l, --lazy             Skip conflicts without changing files
  -f, --force            Approve replacement/deletion or divergent source contents for adopt
      --ignore-case=BOOL Override filesystem case detection
      --json             Print the complete plan and results as JSON
  -v, --verbose          Include unchanged files and directories
  -q, --quiet            Suppress normal output
      --version          Print version
  -h, --help             Show this help

Exit status: 0 success, 1 error, 2 differences, planning conflicts or skipped files.
`

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, out, diagnostic io.Writer) int {
	return cli(args, os.Stdin, out, diagnostic)
}

func cli(args []string, input io.Reader, out, diagnostic io.Writer) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		fmt.Fprint(out, help)
		return 0
	}
	if len(args) == 1 && args[0] == "--version" {
		fmt.Fprintln(out, "dotsync", buildVersion)
		return 0
	}
	command := args[0]
	switch command {
	case "install", "uninstall", "status", "diff", "restore", "forget", "override", "adopt":
	default:
		fmt.Fprintf(diagnostic, "dotsync: unknown command %q\n%s", command, help)
		return 1
	}
	flags := flag.NewFlagSet("dotsync "+command, flag.ContinueOnError)
	flags.SetOutput(diagnostic)
	flags.Usage = func() {
		fmt.Fprint(diagnostic, help)
	}
	var dry, verbose bool
	var strict, lazy, force, interactive, quiet bool
	for _, opt := range []struct {
		names []string
		ptr   *bool
		help  string
	}{
		{[]string{"strict"}, &strict, "stop on planning conflicts (default)"},
		{[]string{"lazy", "l"}, &lazy, "skip conflicts without changing files"},
		{[]string{"force", "f"}, &force, "approve replacements, deletions or divergent source contents"},
		{[]string{"interactive", "i"}, &interactive, "ask about file conflicts"},
		{[]string{"quiet", "q"}, &quiet, "suppress normal output"},
	} {
		for _, name := range opt.names {
			flags.BoolVar(opt.ptr, name, false, opt.help)
		}
	}
	var tags []string
	for _, n := range []string{"dry-run", "n"} {
		flags.BoolVar(&dry, n, false, "preview only")
	}
	for _, n := range []string{"tags", "t"} {
		flags.Func(n, "comma-separated extras (repeatable)", func(value string) error {
			if value == "" {
				return errors.New("empty tag list")
			}
			tags = append(tags, value)
			return nil
		})
	}
	for _, n := range []string{"verbose", "v"} {
		flags.BoolVar(&verbose, n, false, "show unchanged paths")
	}
	var modeOnly, contentOnly bool
	if command == "restore" {
		flags.BoolVar(&modeOnly, "mode", false, "restore only the deployed mode")
		flags.BoolVar(&contentOnly, "content", false, "restore only the deployed contents")
	}
	var list, clear bool
	if command == "override" {
		flags.BoolVar(&list, "list", false, "list pending overrides")
		flags.BoolVar(&clear, "clear", false, "revoke an override")
	}
	var sourceDiff bool
	if command == "diff" {
		flags.BoolVar(&sourceDiff, "source", false, "compare deployment snapshots with current sources")
	}
	home := flags.String("home", os.Getenv("HOME"), "installation home")
	structured := flags.Bool("json", false, "emit the complete plan as JSON")
	fold := flags.Bool("ignore-case", false, "override automatic case detection (true or false)")
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 1
	}
	overrideCase := false
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "ignore-case" {
			overrideCase = true
		}
	})
	report := command == "status" || command == "diff"
	modes := 0
	for _, enabled := range []bool{strict, interactive, lazy, force} {
		if enabled {
			modes++
		}
	}
	if modes > 1 {
		fmt.Fprintln(diagnostic, "dotsync: choose only one of --strict, --interactive, --lazy or --force")
		return 1
	}
	if report && modes > 0 {
		fmt.Fprintln(diagnostic, "dotsync: read-only reports do not accept conflict modes")
		return 1
	}
	adjust := command == "adopt" || command == "restore" || command == "forget" || command == "override"
	if adjust && (modes > 0 && !(command == "adopt" && force) || verbose || modeOnly && contentOnly) {
		fmt.Fprintln(diagnostic, "dotsync: incompatible file command options")
		return 1
	}
	discovery := command == "install" || sourceDiff
	minArgs, maxArgs := 0, 0
	if adjust && !list {
		minArgs, maxArgs = 1, 1
	}
	if discovery {
		maxArgs++
	}
	if list && clear || flags.NArg() < minArgs || flags.NArg() > maxArgs || !discovery && len(tags) > 0 || *home == "" || quiet && (verbose || *structured) {
		flags.Usage()
		return 1
	}
	for _, arg := range flags.Args() {
		if arg == "" {
			flags.Usage()
			return 1
		}
	}
	dry = dry || report || list
	root, err := filepath.Abs(*home)
	if err != nil {
		fmt.Fprintln(diagnostic, err)
		return 1
	}
	lock, err := lockHome(root, dry)
	if err != nil {
		fmt.Fprintln(diagnostic, err)
		return 1
	}
	defer lock.Close()
	filesystemFold := detectFold(int(lock.Fd()))
	if !overrideCase {
		*fold = filesystemFold
	}
	request := planRequest{command: command, sourceDiff: sourceDiff, directory: flags.Arg(0), tags: strings.Join(tags, ","), filesystemFold: filesystemFold}
	if adjust {
		request.directory = ""
		request.modeOnly, request.contentOnly, request.force = modeOnly, contentOnly, force
		if clear {
			request.command = "clear"
		}
		if list {
			request.command = "list"
		}
		items, err := adjustPath(lock, request, flags.Arg(0), *fold, dry)
		if err == nil && !quiet {
			err = writeAdjustments(out, items, *structured, dry && !list)
		}
		if err != nil {
			fmt.Fprintln(diagnostic, "dotsync:", err)
			return 1
		}
		return 0
	}
	plan, err := buildPlan(root, &request, *fold, dry)
	if err != nil {
		fmt.Fprintln(diagnostic, "dotsync:", err)
		return 1
	}
	if *structured {
		classifyPlan(plan, &request)
	}
	if report {
		code, err := writeReport(lock, plan, &request, verbose, quiet, *structured, out, diagnostic)
		if err != nil {
			fmt.Fprintln(diagnostic, "dotsync:", err)
			return 1
		}
		return code
	}
	if !dry {
		strict = modes == 0 || strict
		if err = resolve(plan, strict, lazy, force, input, diagnostic); err != nil {
			code := 1
			if errors.Is(err, errStrict) {
				code = 2
			}
			for _, n := range plan {
				n.Result = "aborted"
				if !*structured && n.unresolved() {
					fmt.Fprintf(diagnostic, "CONFLICT  %s  %s (%s)\n", n.Path, n.Conflict, n.Action)
				}
			}
			fmt.Fprintf(diagnostic, "dotsync: %v. No changes applied.\n", err)
			return failureReport(plan, *structured, out, diagnostic, code)
		}
		if err = execute(lock, plan, request); err != nil {
			fmt.Fprintln(diagnostic, "dotsync: execution failed:", err)
			return failureReport(plan, *structured, out, diagnostic, 1)
		}
	}
	status := 0
	counts := map[string]int{}
	for _, n := range plan {
		if n.Result == "skipped" || (dry && n.unresolved()) {
			status = 2
		}
		if *structured || quiet {
			continue
		}
		label := n.Action
		if n.Result == "skipped" {
			label = "SKIP"
		} else if n.Override {
			label = "OVERRIDE"
		} else if dry && n.unresolved() {
			label = "CONFLICT"
		} else if n.Action == "KEEP" && n.Desired.Source != n.Owned.Source {
			label = "UPDATE SOURCE"
		}
		counts[label]++
		if label == "SKIP" {
			fmt.Fprintf(out, "SKIP      %s  %s\n", n.Path, n.Conflict)
		} else if label == "CONFLICT" || label == "OVERRIDE" {
			fmt.Fprintf(out, "%-9s %s  %s (%s)\n", label, n.Path, n.Conflict, n.Action)
		} else if label == "UPDATE SOURCE" {
			fmt.Fprintf(out, "KEEP      %s  source → %s\n", n.Path, n.Desired.Source)
		} else if verbose || n.Action != "KEEP" {
			fmt.Fprintf(out, "%-9s %s\n", n.Action, n.Path)
		}
	}
	if !quiet && !*structured && (verbose || counts["KEEP"] != len(plan)) {
		title := "Applied"
		if dry {
			title = "Preview"
		}
		var parts []string
		for _, action := range []string{"CREATE", "COPY", "REPLACE", "FAST-FORWARD", "CONVERT", "UPDATE SOURCE", "DELETE", "RELEASE", "FORGET", "KEEP", "SKIP", "CONFLICT", "OVERRIDE"} {
			if count := counts[action]; count > 0 {
				parts = append(parts, fmt.Sprintf("%s %d", strings.ToLower(action), count))
			}
		}
		if len(parts) > 0 {
			fmt.Fprintf(out, "%s  %s\n", title, strings.Join(parts, ", "))
		}
	}
	if *structured {
		if err = json.NewEncoder(out).Encode(plan); err != nil {
			fmt.Fprintln(diagnostic, err)
			return 1
		}
	}
	return status
}

// Keep stdout machine-readable even when a complete plan cannot be applied.
func failureReport(plan []*node, structured bool, out, diagnostic io.Writer, code int) int {
	if structured {
		if err := json.NewEncoder(out).Encode(plan); err != nil {
			fmt.Fprintln(diagnostic, err)
			return 1
		}
	}
	return code
}

type planRequest struct {
	sourceDiff                   bool
	modeOnly, contentOnly, force bool
	command, directory, tags     string
	effectiveTags                []string
	overrides                    []approval
	bound                        bool
	filesystemFold               bool
}

func (r *planRequest) usesCheckout() bool {
	return r.command == "install" || r.sourceDiff
}

func buildPlan(home string, request *planRequest, fold, dry bool) ([]*node, error) {
	root, err := filepath.Abs(home)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("expected home directory: %s", root)
	}
	t := tree{home: root, fold: fold, nodes: map[string]*node{}}
	if request.usesCheckout() {
		directory, err := filepath.Abs(request.directory)
		if err != nil {
			return nil, err
		}
		directory, err = filepath.EvalSymlinks(directory)
		if err != nil {
			return nil, err
		}
		request.directory = directory
		t.protected = append(t.protected, directory)
		info, err := os.Stat(directory)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("expected a directory containing dotsync.toml: %s", directory)
		}
		config := filepath.Join(directory, "dotsync.toml")
		if err = t.discover(config, request); err != nil {
			return nil, fmt.Errorf("%s: %w", config, err)
		}
	}
	if err = t.load(dry, request); err != nil {
		return nil, fmt.Errorf("ledger: %w", err)
	}
	if err := t.checkSources(request.filesystemFold); err != nil {
		return nil, err
	}
	switch request.command {
	case "status", "diff":
		if request.sourceDiff {
			return t.sourceReport(), nil
		}
		return t.status()
	case "install", "uninstall":
		plan, err := t.plan()
		if err == nil && request.command == "install" {
			matchOverrides(plan, request)
		}
		return plan, err
	default:
		return nil, fmt.Errorf("unknown command %q", request.command)
	}
}
