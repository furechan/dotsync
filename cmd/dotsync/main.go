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

const help = `Usage: dotsync [options] <config>
       dotsync --status [options]
       dotsync --diff [options] <config>
       dotsync --uninstall [options]

Sync all selected mappings. Omitting an extra can remove its owned files.

      --status           Compare managed paths to the ledger (no config or tags)
      --diff             Show changes from installed files to selected sources
      --uninstall        Remove all managed files in this home (no config or tags)
  -n, --dry-run          Preview without writing or prompting
      --home DIR         Use DIR for files and state (default $HOME)
  -t, --tags LIST        Add comma-separated tags (repeatable)
  -i, --interactive      Ask about conflicts before applying changes (default)
  -l, --lazy             Skip conflicts and release ownership
  -f, --force            Approve file replacement, adoption and deletion
      --ignore-case=BOOL Override filesystem case detection
      --json             Print the complete plan and results as JSON
  -v, --verbose          Include unchanged files and directories
  -q, --quiet            Suppress normal output
      --version          Print version
  -h, --help             Show this help

Exit status: 0 success, 1 error, 2 differences, preview conflicts or skipped files.
`

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, out, diagnostic io.Writer) int {
	return cli(args, os.Stdin, out, diagnostic)
}

func cli(args []string, input io.Reader, out, diagnostic io.Writer) int {
	flags := flag.NewFlagSet("dotsync", flag.ContinueOnError)
	flags.SetOutput(diagnostic)
	flags.Usage = func() {
		fmt.Fprint(diagnostic, help)
	}
	var dry, verbose bool
	var lazy, force, interactive, quiet, version bool
	for _, opt := range []struct {
		names []string
		ptr   *bool
		help  string
	}{
		{[]string{"lazy", "l"}, &lazy, "skip conflicts and release ownership"},
		{[]string{"force", "f"}, &force, "approve file replacements, adoptions and deletions"},
		{[]string{"interactive", "i"}, &interactive, "ask about file conflicts (default)"},
		{[]string{"quiet", "q"}, &quiet, "suppress normal output"},
		{[]string{"version"}, &version, "print version"},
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
	statusOnly := flags.Bool("status", false, "compare home to ledger")
	showDiff := flags.Bool("diff", false, "compare home to selected sources")
	uninstall := flags.Bool("uninstall", false, "remove all managed files")
	home := flags.String("home", os.Getenv("HOME"), "installation home")
	structured := flags.Bool("json", false, "emit the complete plan as JSON")
	fold := flags.Bool("ignore-case", false, "override automatic case detection (true or false)")
	if err := flags.Parse(args); err != nil {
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
	if version {
		fmt.Fprintln(out, "dotsync", buildVersion)
		return 0
	}
	report := *statusOnly || *showDiff
	if report {
		if (*statusOnly && *showDiff) || *uninstall || interactive || lazy || force {
			fmt.Fprintln(diagnostic, "dotsync: use --status or --diff alone without --uninstall or conflict modes")
			return 1
		}
		dry = true
	}
	withoutConfig := *uninstall || *statusOnly
	if withoutConfig && (flags.NArg() != 0 || len(tags) != 0) {
		fmt.Fprintln(diagnostic, "dotsync: --status and --uninstall cannot be combined with a config or --tags")
		return 1
	}
	if (!withoutConfig && flags.NArg() != 1) || *home == "" || (lazy && force) || (interactive && (lazy || force)) || (quiet && (verbose || *structured)) {
		flags.Usage()
		return 1
	}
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
	if !overrideCase {
		*fold = detectFold(int(lock.Fd()))
	}
	request := planRequest{config: flags.Arg(0), tags: strings.Join(tags, ","), uninstall: *uninstall, status: *statusOnly}
	plan, err := buildPlan(root, request, *fold, dry)
	if err != nil {
		fmt.Fprintln(diagnostic, "dotsync:", err)
		return 1
	}
	if report {
		code, err := writeReport(lock, plan, *showDiff, verbose, quiet, *structured, out)
		if err != nil {
			fmt.Fprintln(diagnostic, "dotsync:", err)
			return 1
		}
		return code
	}
	if !dry {
		if err = resolve(plan, lazy, force, input, diagnostic); err == nil {
			err = execute(lock, plan)
		}
		if err != nil {
			fmt.Fprintln(diagnostic, "dotsync:", err)
			return 1
		}
	}
	status := 0
	counts := map[string]int{}
	for _, n := range plan {
		if n.Result == "skipped" || (dry && n.Conflict != "") {
			status = 2
		}
		if *structured || quiet {
			continue
		}
		label := n.Action
		if n.Result == "skipped" {
			label = "SKIP"
		} else if dry && n.Conflict != "" {
			label = "CONFLICT"
		} else if n.Action == "KEEP" && n.Desired.Source != n.Owned.Source {
			label = "UPDATE SOURCE"
		}
		counts[label]++
		if label == "SKIP" {
			fmt.Fprintf(out, "SKIP      %s  %s\n", n.Path, n.Conflict)
		} else if label == "CONFLICT" {
			fmt.Fprintf(out, "CONFLICT  %s  %s (%s)\n", n.Path, n.Conflict, n.Action)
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
		for _, action := range []string{"CREATE", "COPY", "REPLACE", "ADOPT", "CONVERT", "UPDATE SOURCE", "DELETE", "RELEASE", "FORGET", "KEEP", "SKIP", "CONFLICT"} {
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

type planRequest struct {
	config, tags      string
	uninstall, status bool
}

func buildPlan(home string, request planRequest, fold, dry bool) ([]*node, error) {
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
	t := tree{root, fold, map[string]*node{}}
	if !request.uninstall && !request.status {
		config, err := filepath.Abs(request.config)
		if err != nil {
			return nil, err
		}
		if err = t.discover(config, request.tags); err != nil {
			return nil, fmt.Errorf("%s: %w", config, err)
		}
	}
	if err = t.load(dry); err != nil {
		return nil, fmt.Errorf("ledger: %w", err)
	}
	if request.status {
		return t.status()
	}
	return t.plan()
}
