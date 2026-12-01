# Installing gig

`gig` ships as a single self-contained Go binary with no runtime dependencies.

**Status: scaffold.** There is no release yet, so the Homebrew and shll.ai
install paths do not work until the first version is tagged. Build from source
for now.

## From source (requires Go and `just`)

```bash
git clone https://github.com/sahil87/gig
cd gig
just local-install   # builds bin/gig and copies it to ~/.local/bin/gig
```

Make sure `~/.local/bin` is on your `PATH`, then check the install:

```bash
gig --version
```

## After the first release

```bash
curl -fsSL https://shll.ai/install | sh -s -- gig
```

`gig update` will then self-update through Homebrew.
