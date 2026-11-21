# Security

## Reporting a vulnerability
Use GitHub's private vulnerability reporting on this repository: **Security → Report a vulnerability**
(`https://github.com/kagebit/kage/security/advisories/new`). Please don't open a public issue. There is no
security email address. The same contact is in `/.well-known/security.txt` on the docs site.

GitHub offers private reporting on public repositories; while this repository is still private, the form is not
available to outside reporters.

## What matters most

- any way to make kage print or store a secret value;
- any way to make kage change the system (v0.1 is meant to be read-only);
- wrong "all clear" results: a port that is exposed and not reported.
- since v0.5, `kagectl exposure` is the only command that contacts a server on its own: the pulse endpoint set in
  `config.toml` (https only, no default). Anything that makes it send more than the port list, or print server
  text that is not sanitised, matters.

See [`THREAT_MODEL.md`](THREAT_MODEL.md) for the risks the design already accounts for.
