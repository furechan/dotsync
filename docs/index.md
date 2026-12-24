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

**Upgrading from v0.5.0?** Remove `#` comments from tag files. Replace `install --diff` with `diff --source` to compare the checkout with the last deployment. Use `install --dry-run` to preview actions and conflicts.

**Upgrading from v0.3.0?** Convert your JSON mappings to `dotsync.toml` and run the first install from the original checkout. See the [migration guide](cli.md#upgrading-from-v030).

## Try a sync

Create `dotsync.toml` in your dotfiles checkout. Run the commands there or pass the checkout directory after the options.

```toml
mappings = [
  { src = "shared/*" },
  { src = "mac/ssh", tags = ["mac"] },
]
```

Each [directory wildcard](cli.md#directory-wildcards) maps the contents of immediate package directories into the destination.

For a per-machine selection, add `tags_file = "dotsync.tags"` above `mappings` and create a whitespace-separated tag file without comments. For example, `printf '%s\n' mac > dotsync.tags` selects the Mac mappings. Omit `--tags mac` from the commands below when using `tags_file`. See [configuration](cli.md#configuration).

| Source in your checkout | Destination | When |
| --- | --- | --- |
| `shared/git/.config/git/config` | `~/.config/git/config` | Always |
| `mac/ssh/.ssh/config` | `~/.ssh/config` | With `mac` |

Each home is bound to one checkout. The ledger saves plaintext copies of deployed files. **Include every tag you want to keep.** Dropping a tag can delete files. Review the preview before running the second command.

```sh
dotsync install --dry-run --tags mac
dotsync install --tags mac
```

[See the complete example](https://github.com/furechan/dotsync#example-dotfiles-checkout) · [Read the CLI reference](cli.md)

## Review changes

Use `dotsync status` to list local changes and `dotsync diff` to see the edits. Use `dotsync diff --source --tags mac` to compare the selected sources with the last deployment. Preview actions and conflicts with `dotsync install -n --tags mac`. The [read-only reports](cli.md#read-only-reports) `status`, `diff` and `diff --source` exit with 2 for differences. A dry run exits with 2 for unresolved conflicts. It can exit with 0 even when it proposes changes. See [Resolving conflicts](resolution.md) for a step-by-step workflow.

## Preview removal

```sh
dotsync uninstall --dry-run
```

This previews cleanup across all tags in your home. If you installed with `--home DIR`, supply the same directory here. See [how removal handles local edits](behavior.md#uninstalling-managed-files) before applying the plan.

## Pin a release

For a bootstrap script, pass the desired binary version to the installer.

```sh
curl -fsSL https://furechan.github.io/dotsync/install.sh | sh -s -- v0.8.0
```

To pin the installer too, use the script from the same release.

```sh
curl -fsSLo install-release.sh https://raw.githubusercontent.com/furechan/dotsync/v0.8.0/docs/install.sh
sh install-release.sh v0.8.0
```
