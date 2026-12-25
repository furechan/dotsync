---
layout: default
title: dotsync · Dotfiles for macOS and Linux
---

<div class="hero">
<p class="eyebrow">Command-line tool for macOS &amp; Linux</p>
<h1>Sync your dotfiles.</h1>
<p class="lead">Keep your dotfiles in Git and install independent copies in your home directory. Edit them locally without changing the checkout. By default, dotsync stops before overwriting a local edit.</p>
</div>

<div class="terminal">
<div class="bar"><span>Install the latest release</span><button type="button" hidden>Copy command</button></div>
<pre><code id="install">curl -fsSL https://furechan.github.io/dotsync/install.sh | sh</code></pre>
</div>
<p class="meta"><a href="https://github.com/furechan/dotsync/blob/main/docs/install.sh">Inspect the script</a> &nbsp;·&nbsp; <a href="https://github.com/furechan/dotsync/releases/latest">Download binaries</a></p>

The installer checks the download and puts `dotsync` in `~/.local/bin`. Add that directory to your `PATH`. Supported platforms are macOS arm64 and Linux arm64 or amd64.

## Example checkout

Suppose you keep your Git and Zsh settings in `~/dotfiles`.

```text
~/dotfiles/
├── dotsync.toml
├── git/
│   ├── config
│   └── ignore
└── zsh/
    └── .zshrc
```

In `dotsync.toml`, map each directory to the place its contents belong.

```toml
[[mappings]]
src = "git"
dest = ".config/git"

[[mappings]]
src = "zsh"
```

Git gets `~/.config/git/config` and `~/.config/git/ignore`. The default destination is your home directory, so `zsh/.zshrc` becomes `~/.zshrc`.

Preview the changes from the checkout.

```sh
cd ~/dotfiles
dotsync install -n
```

Review any `DELETE` entries. Each install covers the full selection, so removing a mapping can delete files you installed earlier. When the plan looks right, apply it.

```sh
dotsync install
```

## Everyday use

From the checkout, compare your home and your sources with the last install.

| Command | What it shows |
| --- | --- |
| `dotsync status` | Which managed files changed or went missing |
| `dotsync diff` | Edits you made in your home directory |
| `dotsync diff --source` | Incoming changes from the checkout |
| `dotsync install -n` | What the next install would do, including conflicts |

Dotsync keeps the last installed contents in plaintext under `~/.local/state/dotsync/`. Protect its backups as you would the files themselves.

[Configuration](configuration.md) · [CLI reference](cli.md) · [Resolving conflicts](resolution.md) · [Multi-machine example](https://github.com/furechan/dotsync#example-dotfiles-checkout)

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
