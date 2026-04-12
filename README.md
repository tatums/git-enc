# git-enc

Safely commit secrets to git. git-enc encrypts your secrets with AES-256-GCM so only the encrypted version ever enters your history. Git hooks handle encryption and decryption automatically — you just work normally.

## Installation

**macOS**
```bash
brew tap tatums/git-enc
brew install git-enc
```

**Linux**
```bash
curl -Lo git-enc https://github.com/tatums/git-enc/releases/latest/download/git-enc-linux-amd64
chmod +x git-enc
sudo mv git-enc /usr/local/bin/
```

**Windows**
```powershell
# via go install
go install github.com/tatums/git-enc@latest
```

**Binary download** — pre-built binaries for macOS, Linux, and Windows are on the [Releases](https://github.com/tatums/git-enc/releases) page.

---

## How it works

```
.git-enc/
  decrypted-secrets/   ← gitignored, never committed
    secrets            ← your plaintext secrets (default environment)
    staging            ← a second environment (optional)
  encrypted-secrets/   ← safe to commit
    secrets.enc        ← AES-256-GCM encrypted (default environment)
    staging.enc        ← encrypted staging secrets (optional)
  keys/                ← per-developer SSH key slots (optional, committed)
  master.key           ← gitignored, your local copy of the master key
```

On every commit the `pre-commit` hook encrypts all files under `.git-enc/decrypted-secrets/` and stages their `.enc` counterparts. On checkout and merge the hooks decrypt all `*.enc` files back. You edit `.git-enc/decrypted-secrets/<env>` directly; git-enc keeps `.git-enc/encrypted-secrets/<env>.enc` in sync.

The default environment is named `secrets`. Use `-e <name>` to work with other environments (e.g. `git-enc -e staging set DB_HOST ...`).

---

## Getting started

There are two ways to manage the master key: a **pre-shared single key** (simpler) or **SSH key slots** (no key sharing needed). Choose one approach for your repo, or use both together — for example, SSH slots for developers and the shared key as a CI/CD secret.

### Using a pre-shared single key

Everyone on the team shares the same master key. Distribute it via a password manager or CI secret.

**Set up a new repo**

```bash
# Generate a master key and save it locally
export GIT_ENC_MASTER_KEY=$(git-enc genkey)
git-enc save-key

# Initialize the repo (updates .gitignore, installs git hooks)
git-enc init

# Add secrets
git-enc set DB_HOST localhost
git-enc set DB_PASSWORD "hunter2"

# Commit
git add .git-enc/encrypted-secrets
git commit -m "add encrypted secrets"
```

Store the key somewhere safe — a password manager or CI secret. It cannot be recovered if lost.

**Set up on a new machine**

```bash
git clone <repo>
cd <repo>
git-enc init
export GIT_ENC_MASTER_KEY="<your key>"
git-enc save-key
```

The `post-checkout` hook decrypts secrets automatically after `git clone` if the key is already set.

### Using key-slots

Each developer gets their own encrypted slot — no shared key to distribute. Anyone with a slot can unlock the repo using their SSH key.

**Set up a new repo**

```bash
# Generate a master key and save it locally
export GIT_ENC_MASTER_KEY=$(git-enc genkey)
git-enc save-key

# Initialize the repo and add secrets
git-enc init
git-enc set DB_HOST localhost
git-enc set DB_PASSWORD "hunter2"

# Add a slot for each developer (including yourself)
git-enc add-key github:alice
git-enc add-key github:bob

# Commit
git add .git-enc/encrypted-secrets .git-enc/keys
git commit -m "add encrypted secrets and key slots"
```

`add-key` fetches the developer's public keys from GitHub automatically. Pass a path to a local `.pub` file instead if needed.

**Set up on a new machine**

```bash
git clone <repo>
cd <repo>
git-enc init
git-enc unlock   # uses your SSH key to decrypt your slot and save the master key locally
```

If `unlock` fails, you don't have a slot yet — ask the repo owner to run `git-enc add-key github:<your-username>` and push the result.

---

## Commands

All commands accept an optional `-e <name>` / `--env <name>` flag to target a specific environment (default: `secrets`).

| Command | Description |
|---|---|
| `git-enc genkey` | Generate a new 256-bit master key |
| `git-enc save-key` | Save `GIT_ENC_MASTER_KEY` to `.git-enc/master.key` (gitignored) |
| `git-enc init` | Add secrets to `.gitignore`, install git hooks |
| `git-enc set KEY VALUE` | Add or update a secret |
| `git-enc get KEY` | Print a secret value |
| `git-enc list` | List all secret key names (values never shown) |
| `git-enc edit` | Open secrets in `$EDITOR`, re-encrypts on close |
| `git-enc encrypt` | Manually encrypt the current environment |
| `git-enc decrypt` | Manually decrypt the current environment |
| `git-enc add-key` | Add an SSH key slot for a developer |
| `git-enc unlock` | Unlock the repo using your SSH key slot |
| `git-enc list-keys` | List developers with key slots |
| `git-enc remove-key` | Remove a developer's key slot |

### Multiple environments

```bash
# Work with a "staging" environment
git-enc -e staging set DB_HOST staging.example.com
git-enc -e staging encrypt

# In CI
git-enc -e staging decrypt
```

---

## Key management

git-enc supports two approaches. Choose based on your team's needs:

| | Shared key | SSH key slots |
|---|---|---|
| Setup complexity | Low | Medium |
| Onboarding a new developer | Share the key out-of-band | `git-enc add-key github:<user>` |
| Developer self-service | No — key must be given to them | Yes — `git-enc unlock` after cloning |
| Individual access revocation | Rotate key, redistribute to everyone | `remove-key --rotate`, re-add remaining developers |
| Audit who has access | No | Yes — slot files are committed to git |
| Works without GitHub | Yes | Yes (local `.pub` file as fallback) |
| CI/CD | One secret to manage | Still needs `GIT_ENC_MASTER_KEY` as a secret |

**Use shared key** when you have a small team, a simple setup, or no GitHub accounts to pull SSH keys from.

**Use SSH key slots** when you want developers to self-serve on clone, need an audit trail of who has access, or want to revoke individual access without coordinating a key rotation across the team.

The two approaches are compatible — you can use both at once. A common pattern is SSH slots for developers and `GIT_ENC_MASTER_KEY` as a CI/CD secret.

### Shared key

Everyone on the team uses the same master key. Distribute it via a password manager or CI secret.

```bash
# Store locally
export GIT_ENC_MASTER_KEY="<key>"
git-enc save-key
```

| Where | How |
|---|---|
| Local development | `git-enc save-key` → `.git-enc/master.key` (gitignored) |
| GitHub Actions | Repository secret `GIT_ENC_MASTER_KEY` |
| Other CI | Environment variable `GIT_ENC_MASTER_KEY` |

### SSH key slots

Each developer gets their own encrypted slot — no shared key to distribute. Anyone with repo access can unlock using their SSH key.

**Repo owner: bootstrap a new repo**

```bash
# 1. Generate a master key (you'll need this for CI/CD — save it somewhere safe)
export GIT_ENC_MASTER_KEY=$(git-enc genkey)
git-enc save-key

# 2. Initialize and add secrets
git-enc init
git-enc set DB_PASSWORD "hunter2"

# 3. Add a slot for each developer (including yourself)
git-enc add-key github:alice
git-enc add-key github:bob

# 4. Commit
git add .git-enc/encrypted-secrets .git-enc/keys
git commit -m "add encrypted secrets and key slots"
```

`add-key` fetches the developer's public keys from GitHub automatically. Pass a path to a local `.pub` file instead if needed.

**Developer: join a repo**

```bash
git clone <repo>
cd <repo>
git-enc init
git-enc unlock   # decrypts your slot using ~/.ssh/id_ed25519 (or id_rsa / id_ecdsa)
```

`unlock` writes the master key to `.git-enc/master.key` (gitignored). After that, all git-enc commands and hooks work automatically — no environment variable needed.

If `unlock` can't find your key, ask the repo owner to run `git-enc add-key github:<your-username>`.

### Revoking access

Removing a slot alone is not enough — the developer already knows the old key. Use `--rotate` to generate a new key and re-encrypt everything:

```bash
git-enc remove-key charlie --rotate
git add .git-enc/
git commit -m "revoke charlie's access"
# Update GIT_ENC_MASTER_KEY in CI/CD with the new key printed above
# Re-add remaining developers: git-enc add-key github:alice ...
```

### Rotating the master key

```bash
git-enc decrypt
export GIT_ENC_MASTER_KEY=$(git-enc genkey)
git-enc save-key
git-enc encrypt
git add .git-enc/encrypted-secrets
git commit -m "rotate master key"
# Update the key in CI/CD and anywhere else it's stored
```

---

## CI/CD

Set `GIT_ENC_MASTER_KEY` as a repository secret. In your workflow:

```yaml
- name: Decrypt secrets
  run: git-enc decrypt
  env:
    GIT_ENC_MASTER_KEY: ${{ secrets.GIT_ENC_MASTER_KEY }}
```

---

For developer and contributor documentation, see [docs/DEVELOPER.md](docs/DEVELOPER.md).
