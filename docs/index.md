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

## Try a sync

Create `dotsync.json` in your dotfiles checkout.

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
dotsync --dry-run --tags mac dotsync.json
dotsync --tags mac dotsync.json
```

[See the complete example](https://github.com/furechan/dotsync#example-dotfiles-checkout) · [Read the CLI reference](cli.md)

## Review changes

The development build adds [two read-only reports](cli.md#read-only-reports). Run `dotsync --status` to check installed paths against the ledger. Run `dotsync --diff --tags mac dotsync.json` to compare installed files with the selected sources. Both return 2 when they find differences.

## Preview removal

Use [`--uninstall`](cli.md#uninstall) with dotsync v0.2.0 or later.

```sh
dotsync --uninstall --dry-run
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
