---
layout: default
title: dotsync · Dotfiles for macOS and Linux
---

<div class="hero">
<p class="eyebrow">Command-line tool for macOS &amp; Linux</p>
<h1>Sync your dotfiles.</h1>
<p class="lead">Deploy independent copies from one checkout. Preview every change, keep local edits safe, and clean up files you no longer need.</p>
</div>

<div class="terminal">
<div class="bar"><span>Install the latest release</span><button type="button" hidden>Copy command</button></div>
<pre><code id="install">curl -fsSL https://furechan.github.io/dotsync/install.sh | sh</code></pre>
</div>
<p class="meta"><a href="https://github.com/furechan/dotsync/blob/main/docs/install.sh">Inspect the script</a> &nbsp;·&nbsp; <a href="https://github.com/furechan/dotsync/releases/latest">Download binaries</a></p>

The installer verifies the binary’s SHA-256 checksum and places it in `~/.local/bin`. It supports macOS arm64 and Linux arm64 or amd64. Add that directory to your `PATH` to run `dotsync`.

## Try a sync

From your dotfiles checkout, create a `dotsync.json` beside the source directories. This example always installs Git settings and adds SSH settings when you select the `mac` tag.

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

Preview first. Then apply the same selection.

```sh
dotsync --dry-run --tags mac dotsync.json
dotsync --tags mac dotsync.json
```

**Each sync describes the whole installation.** Dropping a tag can remove previously installed files. By default, dotsync asks before replacing or deleting a locally modified file. Skipping a conflict releases ownership.

[See the complete example](https://github.com/furechan/dotsync#example-dotfiles-checkout) · [Read the CLI reference](design.md#cli)

## Pin a release

For a bootstrap script, pass the desired binary version to the installer.

```sh
curl -fsSL https://furechan.github.io/dotsync/install.sh | sh -s -- v0.1.0
```

The installer follows the main branch. To pin the script too, use the [versioned installation instructions](https://github.com/furechan/dotsync#install).
