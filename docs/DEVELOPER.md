# Developer Guide

This document covers building, testing, releasing, and the internals of git-enc.

---

## Building

```bash
git clone https://github.com/tatums/git-enc
cd git-enc
go build -o git-enc .
```

Install system-wide:
```bash
sudo mv git-enc /usr/local/bin/
# or without sudo:
mv git-enc ~/.local/bin/
```

### Cross-compile

```bash
GOOS=linux   GOARCH=amd64  go build -o git-enc-linux-amd64  .
GOOS=linux   GOARCH=arm64  go build -o git-enc-linux-arm64  .
GOOS=darwin  GOARCH=arm64  go build -o git-enc-darwin-arm64 .
GOOS=darwin  GOARCH=amd64  go build -o git-enc-darwin-amd64 .
```

---

## Testing

```bash
go test ./...
```

---

## Architecture

### Repository layout

```
cmd/
  root.go         envName flag, getSecretsFile/getSecretsEncFile, getMasterKey(), atomicWrite(), AES-256-GCM helpers, EnvFile parser
  color.go        ANSI color helpers (cGreen, cYellow, cRed, cCyan, cBold, cDim)
  genkey.go       git-enc genkey
  savekey.go      git-enc save-key
  init.go         git-enc init
  encrypt.go      git-enc encrypt
  decrypt.go      git-enc decrypt
  set.go          git-enc set
  get.go          git-enc get
  list.go         git-enc list
  edit.go         git-enc edit
  addkey.go       git-enc add-key
  unlock.go       git-enc unlock  (also: findSlotFiles, loadSSHIdentities)
  listkeys.go     git-enc list-keys
  removekey.go    git-enc remove-key
  commands_test.go
  hookfiles/
    pre-commit    embedded hook scripts (written to <repo>/hooks/ by git-enc init)
    post-checkout
    post-merge
docs/
  DEVELOPER.md
main.go
```

**Runtime layout inside a repo using git-enc:**

```
.git-enc/
  decrypted-secrets/   ← gitignored, never committed
    secrets            ← default environment (.env format)
    staging            ← additional environment (optional)
  encrypted-secrets/   ← committed to git
    secrets.enc        ← AES-256-GCM encrypted (default)
    staging.enc        ← encrypted staging environment (optional)
  keys/                ← committed, optional
    alice.age          ← per-developer SSH key slots
  hooks/               ← written by git-enc init (symlinked from .git/hooks/)
    pre-commit
    post-checkout
    post-merge
```

The directory names are intentionally self-documenting: `decrypted-secrets` makes it obvious the contents are sensitive and unencrypted; `encrypted-secrets` makes it obvious the contents are safe to commit. Each file in `decrypted-secrets/` corresponds to a named environment; its encrypted counterpart is `encrypted-secrets/<name>.enc`. The default environment is `secrets`.

### Multi-environment support

All commands accept `-e <name>` / `--env <name>` to target a specific environment. The hooks automatically loop over every `*.enc` file in `encrypted-secrets/` so new environments are picked up without any hook changes.

```bash
git-enc -e staging set DB_HOST staging.example.com
git-enc -e staging encrypt
git-enc -e staging decrypt
```

### Terminal colors

`cmd/color.go` provides ANSI color helpers used across all commands. Colors are automatically disabled when:

- `NO_COLOR` is set (any value)
- `TERM=dumb`
- stdout is not a TTY (e.g. piped output or scripts)

Color conventions:

| Color | Used for |
|-------|----------|
| Green | Success actions: `Added`, `Created`, `Installed`, `Encrypted`, `Decrypted`, `Unlocked`, `Removed`, `Master key saved` |
| Yellow | Non-fatal states: `Updated`, `WARNING:`, `Warning:`, already-installed, skipping, empty-state messages |
| Cyan | Command snippets in next-steps hints |
| Bold | Section headers (`Next steps:`, `git-enc initialized.`) |
| Dim | Secondary info lines and passphrase-skip notices |

To add color to a new message, import the helpers from the same package:

```go
fmt.Printf("%s %s\n", cGreen("Created"), path)   // success
fmt.Printf("%s something: %v\n", cYellow("Warning:"), err) // warning
fmt.Println(cCyan("git-enc set KEY value"))        // code hint
```

---

### Key resolution order

`getMasterKey()` in `cmd/root.go`:

1. `GIT_ENC_MASTER_KEY` environment variable
2. `.git-enc/master.key` in the repo root (written by `git-enc save-key` or `git-enc unlock`, gitignored)

### SSH key slots

Slots use [`filippo.io/age`](https://pkg.go.dev/filippo.io/age) with SSH recipient support. Each slot file is the 32-byte AES master key encrypted to one or more SSH public keys as age recipients. Any one of the recipients' private keys can decrypt it.

`add-key github:<username>` fetches all of the user's public keys from `https://github.com/<username>.keys` and encrypts to all of them in a single slot file — the slot works on any of the developer's machines.

`unlock` scans `~/.ssh/id_ed25519`, `~/.ssh/id_rsa`, and `~/.ssh/id_ecdsa`. Passphrase-protected keys are skipped with a message; load them first with `ssh-add`.

### Git hooks

The three hook scripts (`pre-commit`, `post-checkout`, `post-merge`) are embedded in the binary from `cmd/hookfiles/` using Go's `embed` package. `git-enc init` writes them to `<repo>/.git-enc/hooks/` and creates `.git/hooks/` symlinks pointing to `../../.git-enc/hooks/<hook>`. This means the hooks work for any installed user, not just those who cloned the git-enc source repo.

---

## Encrypted file format

`.git-enc/encrypted-secrets/<env>.enc` is a text file:

```
# git-enc v1
<base64-encoded JSON>
```

The JSON payload:

```json
{
  "version": 1,
  "algorithm": "aes-256-gcm",
  "nonce": "<base64, 12 bytes>",
  "ciphertext": "<base64, ciphertext + 16-byte GCM tag>"
}
```

A fresh random nonce is generated on every encryption — identical plaintext always produces different ciphertext. The GCM authentication tag detects any tampering with the ciphertext or nonce.

---

## Security properties

- The master key is never stored in plaintext in the repo — only in `GIT_ENC_MASTER_KEY`, `.git-enc/master.key` (0600, gitignored), or inside age-encrypted slot files
- Decrypted secret files are written with `0600` permissions (owner read/write only)
- The `pre-commit` hook aborts the commit if anything under `.git-enc/decrypted-secrets/` is accidentally staged
- Revoking SSH slot access requires key rotation (`remove-key --rotate`) because the removed developer already holds a copy of the old master key

---

## Releasing

Releases are built and published by [GoReleaser](https://goreleaser.com/) via GitHub Actions when a version tag is pushed.

### One-time setup

1. Create a GitHub repository for the Homebrew tap: `homebrew-git-enc`
2. Create a Personal Access Token with `repo` scope for the tap repository
3. Add it as a repository secret named `HOMEBREW_TAP_GITHUB_TOKEN`
4. Update the `owner` field in `.goreleaser.yml` to your GitHub username

### Publishing a release

```bash
git tag v1.0.0
git push origin v1.0.0
```

The GitHub Actions workflow runs GoReleaser, which:
- Builds binaries for macOS (arm64/amd64), Linux (arm64/amd64), Windows (amd64)
- Creates a GitHub Release with all binaries and a `checksums.txt`
- Pushes an updated formula to the `homebrew-git-enc` tap
