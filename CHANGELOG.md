# Changelog

Format: [Keep a Changelog](https://keepachangelog.com/en/1.1.0/). Versions follow [SemVer](https://semver.org/).

## [0.1.0-rc.1] - 2026-11-15
### Added
- `kage scan --file`: static check of compose files with rules R1 to R10, a 0 to 100 score and a grade from A to F.
- `kage scan`: the same rules on running containers, plus whether UFW is being bypassed.
- `--json`, `--no-color` and `--lang en|es`.
- `kage doctor` and `kage version`.
- Allowlist in `~/.config/kage/config.toml`.
- `rules/rules.yaml` as the single source of rules, texts and scoring, with three reference examples.
