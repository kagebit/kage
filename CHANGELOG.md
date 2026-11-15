# Changelog

Format: [Keep a Changelog](https://keepachangelog.com/en/1.1.0/). Versions follow [SemVer](https://semver.org/).

## [0.1.0] - 2026-11-16
### Fixed (code review)
- Live scan: ports assigned by the daemon (`docker run -P`) were not read; a failed inspect silently dropped the container.
- Secrets with a default (`${VAR:-secret}`) and non-string values passed R6.
- A port set by a variable aborted the whole scan; it is now reported as unreadable.
- The Docker socket mounted through a parent directory, a rootless path or a variable was missed by R2.
- `privileged: yes`, `mem_limit: 0` and `healthcheck: NONE` were misread.
- `--lang` could lose to the config file. Unknown keys in the config file are now an error.
### Fixed (security audit)
- Huge port ranges could exhaust memory: capped at 1024 ports per entry and 4096 per file.
- YAML errors quoted the file, which could leak part of a secret.
- Malformed environment entries were printed as if they were names.
- Control characters in image names, hostnames and notes reached the terminal.
- With no home directory, the config was read from the working directory.
- Reading a named pipe blocked forever.

## [0.1.0-rc.1] - 2026-11-15
### Added
- `kage scan --file`: static check of compose files with rules R1 to R10, a 0 to 100 score and a grade from A to F.
- `kage scan`: the same rules on running containers, plus whether UFW is being bypassed.
- `--json`, `--no-color` and `--lang en|es`.
- `kage doctor` and `kage version`.
- Allowlist in `~/.config/kage/config.toml`.
- `rules/rules.yaml` as the single source of rules, texts and scoring, with three reference examples.
