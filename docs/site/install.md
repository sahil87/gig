# Installing gig

`gig` ships as a single self-contained Go binary with no runtime dependencies.
It starts agent CLIs (`claude`, `codex`, `agy`, `kimi`) but installs none of
them: install the ones your presets name yourself.

## With the toolkit installer (preferred)

```bash
curl -fsSL https://hexokit.com/install | sh
```

Installs the [HexoKit toolkit](https://hexokit.com) directly from GitHub
Releases into `~/.local/share/shll/bin` via the `shll` toolkit manager — no
Homebrew or `sudo` required. If you already have `shll`, `shll install gig`
installs gig on its own.

Check the install:

```bash
gig --version
```

## Updating

```bash
gig update
```

Delegates up to `shll update gig` when `shll` is on `PATH` (including migrating
legacy Homebrew `/Cellar/` installs). On standalone Homebrew-only hosts without
`shll`, `gig update` falls back to Homebrew. `shll update` upgrades every
toolkit tool at once.

## From source (requires Go and `just`)

```bash
git clone https://github.com/sahil87/gig
cd gig
just local-install   # builds bin/gig and copies it to ~/.local/bin/gig
```

Make sure `~/.local/bin` is on your `PATH`. A binary installed this way is not
managed by `shll` or Homebrew, so `gig update` tells you to update it manually:
pull and run `just local-install` again.

## Shell completion

Enable tab completion for commands, roles, presets, CLIs, models, efforts, and
preset fields in your shell.

```bash
# zsh, in ~/.zshrc after compinit
source <(gig completion zsh)
# bash, in ~/.bashrc (needs the bash-completion package)
source <(gig completion bash)
# fish
mkdir -p ~/.config/fish/completions
gig completion fish > ~/.config/fish/completions/gig.fish
```

Completion reads gig's configuration and the model cache populated by
`gig models`. It skips hook execution and model discovery. Only names made
of ASCII letters, digits and `. _ - / : @ + = , [ ]` are offered; type any other name
yourself, in quotes.
