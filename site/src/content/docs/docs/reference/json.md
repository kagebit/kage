---
title: JSON output
description: Fields of kagectl scan --json, exit codes, --fail-on for CI, and the JSON of kagectl exposure.
---

## `kagectl scan --json`

The output follows the JSON Schema in the repository at `docs/json-schema.json` (draft 2020-12). It is stable from v0.4: fields may be added, never renamed or removed without a major version. The tests check live and `--file` output against the schema.

### Top level

| Field | Type | Meaning |
|---|---|---|
| `host` | string | Hostname of the machine that ran the scan. |
| `at` | string | When the scan ran (RFC 3339). |
| `score` | integer | 0 to 100. |
| `grade` | string | `A` to `F`. |
| `services` | integer | How many services or containers were checked. |
| `findings` | array | Every finding, including the ones marked as intended. Always present, possibly empty. |
| `warnings` | array of strings | Ports kagectl could not read because they use variables. Omitted when empty. |
| `firewall` | object | Only in live scans. |

### `findings[]`

| Field | Meaning |
|---|---|
| `rule` | Rule id, `R1` to `R10`. |
| `severity` | `critical`, `high`, `medium` or `low`. |
| `service` | Service name. |
| `source` | `compose` or `runtime`. |
| `port` | Optional port object (below). |
| `autofix` | `bind_loopback` or `none`. |
| `allowed` | `true` when marked as intended in the allowlist; it does not count for the grade or for `--fail-on`. |
| `title`, `why`, `fix` | Texts, in the chosen language. |

Port object: `host_ip` (empty when bound to every interface), `host_port` (0 = chosen by Docker), `container_port`, `proto`, and `exposure` (`loopback`, `specific` or `all`).

### `firewall`

| Field | Meaning |
|---|---|
| `backend` | `ufw`, `iptables-nft`, `iptables-legacy`, `nftables`, `none` or `unknown`. |
| `ufw_active` | boolean |
| `bypassed` | Published ports that get past an active UFW. |
| `unsupported` | Why the system is not supported, when it is not. |
| `iptables` | `nf_tables` or `legacy`; omitted when iptables is not installed. |
| `docker_backend` | Docker's firewall backend; Docker 28.1 or newer only. |
| `rules` | `read`, `needs_root` or `failed`. |
| `docker_user_rules` | Count of `DOCKER-USER` rules Docker did not write. The raw rules are never printed. |

Secret values never appear in JSON: R6 reports only the variable name.

## Exit codes

| Code | Meaning |
|---|---|
| 0 | Done. |
| 1 | Runtime error. |
| 2 | Usage error: unknown flag, value, argument or command; `kagectl fix` without `-f`. |
| 3 | Findings at or above `--fail-on`. |

## `--fail-on` in CI

`--fail-on critical|high|med|medium|low` works with live scans and with `--file`. Without it the exit code is 0 even when there are findings. Findings in the allowlist do not count.

```yaml
# GitHub Actions step: fails the job on a high or critical finding
- run: kagectl scan --file docker-compose.yml --fail-on high
```

## `kagectl exposure --json`

Prints pulse's answer as JSON. It needs `--yes`, because `--json` asks nothing. The shape is the shared contract with pulse (version 1): request `{"ports": [22, 80, 443]}`, and response:

```json
{
  "region": "eu-south-2",
  "ip": "203.0.113.7",
  "results": [
    { "port": 22, "state": "closed" },
    { "port": 80, "state": "open" },
    { "port": 443, "state": "filtered" },
    { "port": 5432, "state": "unreachable" }
  ]
}
```

`203.0.113.7` is a documentation address (RFC 5737). `state` is one of `open`, `closed`, `filtered`, `unreachable`; results hold one entry per requested port, sorted by port, at most 16. The contract's schema and examples are in the repository at `internal/exposure/testdata/contract/`. See [Exposure](/docs/exposure/) for the caveats: it is tested with mocks only.
