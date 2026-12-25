---
layout: default
title: dotsync · Dotfiles for macOS and Linux
---

<div class="hero">
<p class="eyebrow">Command-line tool for macOS &amp; Linux</p>
<h1>Sync your dotfiles.</h1>
<p class="lead">Install independent copies from your checkout. Preview changes before you sync. Local edits stay in your home until you choose to copy them back.</p>
</div>

<div class="terminal">
<div class="bar"><span>Install the latest release</span><button type="button" hidden>Copy command</button></div>
<pre><code id="install">curl -fsSL https://furechan.github.io/dotsync/install.sh | sh</code></pre>
</div>
<p class="meta"><a href="https://github.com/furechan/dotsync/blob/main/docs/install.sh">Inspect the script</a> &nbsp;·&nbsp; <a href="https://github.com/furechan/dotsync/releases/latest">Download binaries</a></p>

The installer checks the download and puts `dotsync` in `~/.local/bin`. Add that directory to your `PATH`. Supported platforms are macOS arm64 and Linux arm64 or amd64.

## Try a sync

This example uses a temporary checkout and an empty home. It leaves your own dotfiles alone. Run the commands in the same shell.

```sh
demo=$(mktemp -d)
mkdir -p "$demo/repo/git" "$demo/home"
printf '%s\n' '[core]' > "$demo/repo/git/.gitconfig"
printf '%s\n' 'mappings = [{ src = "git" }]' > "$demo/repo/dotsync.toml"
```

Preview the install. Look for `COPY` beside `.gitconfig`. No files have been installed yet.

```sh
dotsync install -n --home "$demo/home" "$demo/repo"
```

Apply the change, then repeat the preview with verbose output. This time you should see `KEEP`.

```sh
dotsync install --home "$demo/home" "$demo/repo"
dotsync install -n -v --home "$demo/home" "$demo/repo"
```

## See a local edit

Change just the installed copy and compare it with the last install.

```sh
printf '%s\n' '    editor = vim' >> "$demo/home/.gitconfig"
dotsync diff --home "$demo/home"
dotsync install -n --home "$demo/home" "$demo/repo"
```

The diff shows the new line. The preview reports a conflict because installing the checkout version would erase your edit. Both commands return exit code `2` in this example.

## Keep the edit

Use `adopt` to copy the edit back into the temporary checkout. Preview the path first, then check the next install.

```sh
dotsync adopt -n --home "$demo/home" "$demo/home/.gitconfig"
dotsync adopt --home "$demo/home" "$demo/home/.gitconfig"
dotsync install -n --home "$demo/home" "$demo/repo"
```

Look for `FAST-FORWARD`. Both files now match, so the next install can record the change without rewriting the copy. [Resolving conflicts](resolution.md) covers other choices, including discarding an edit.

## Use your own checkout

Start with the [example checkout](https://github.com/furechan/dotsync#example-dotfiles-checkout) or [write your own mappings](configuration.md). Run `dotsync install -n` from that directory to preview changes to your real home.

**Check every deletion.** Each install covers your entire selection. Removing a tag or narrowing a mapping can remove previously installed files. The ledger stores plaintext copies of managed files.

[CLI reference](cli.md) · [Upgrade notes](cli.md#upgrading)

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
