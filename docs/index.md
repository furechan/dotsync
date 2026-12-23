---
layout: default
title: dotsync · Dotfiles for macOS and Linux
---

<div class="hero">
<p class="eyebrow">Command-line tool for macOS &amp; Linux</p>
<h1>Sync your dotfiles.</h1>
<p class="lead">Copy files from your checkout into your home directory. Preview changes and review conflicts before applying them.</p>
</div>

<div class="terminal">
<div class="bar"><span>Install the latest release</span><button type="button" hidden>Copy command</button></div>
<pre><code id="install">curl -fsSL https://furechan.github.io/dotsync/install.sh | sh</code></pre>
</div>
<p class="meta"><a href="https://github.com/furechan/dotsync/blob/main/docs/install.sh">Inspect the script</a> &nbsp;·&nbsp; <a href="https://github.com/furechan/dotsync/releases/latest">Download binaries</a></p>

The installer verifies the binary’s SHA-256 checksum and places it in `~/.local/bin`. It supports macOS arm64 and Linux arm64 or amd64. Add that directory to your `PATH` to run `dotsync`.

**Development CLI.** The examples below use subcommands. The v0.2.0 release still uses the [previous syntax](https://github.com/furechan/dotsync/blob/v0.2.0/docs/cli.md). Run `dotsync --help` to check your version’s commands.

## Try a sync

Create `dotsync.json` in your dotfiles checkout. Run the commands there or pass the checkout directory after the options.

```json
[
  {"src": "shared/git"},
  {"src": "mac/ssh", "tags": ["mac"]}
]
```

| Source in your checkout | Destination | When |
| --- | --- | --- |
| `shared/git/.config/git/config` | `~/.config/git/config` | Always |
| `mac/ssh/.ssh/config` | `~/.ssh/config` | With `mac` |

**Include every tag you want to keep.** Dropping a tag can delete files. Review the preview before running the second command.

```sh
dotsync install --dry-run --tags mac
dotsync install --tags mac
```

[See the complete example](https://github.com/furechan/dotsync#example-dotfiles-checkout) · [Read the CLI reference](cli.md)

## Review changes

Use `dotsync status` to list local changes and `dotsync diff` to see the edits. Use `dotsync install --diff --tags mac` to review the full deployment. These [read-only reports](cli.md#read-only-reports) exit with 2 for differences.

## Preview removal

```sh
dotsync uninstall --dry-run
```

This previews cleanup across all tags in your home. If you installed with `--home DIR`, supply the same directory here. See [how removal handles local edits](behavior.md#uninstalling-managed-files) before applying the plan.

## Pin a release

For a bootstrap script, pass the desired binary version to the installer.

```sh
curl -fsSL https://furechan.github.io/dotsync/install.sh | sh -s -- v0.2.0
```

To pin the installer too, use the script from the same release.

```sh
curl -fsSLo install-release.sh https://raw.githubusercontent.com/furechan/dotsync/v0.2.0/docs/install.sh
sh install-release.sh v0.2.0
```
