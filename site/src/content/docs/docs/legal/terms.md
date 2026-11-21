---
title: Terms and license
description: A plain summary of the Apache-2.0 license that covers kage's code, and the risks of using it; draft pending review.
---

:::caution
Draft, not legal advice. Pending review.
:::

The code of kage is licensed under the **Apache License, Version 2.0**. This page is a summary in plain words; the full text is the `LICENSE` file shipped with kage, and it is the only authoritative version. The `NOTICE` file ships with it too.

## Key terms of the license

- **Permission.** You may use, copy, modify and distribute the code, including for commercial use, free of charge. The license also gives you a patent license for the contributions of each contributor, as the license text describes.
- **Conditions.** If you distribute the code or a modified version, you must keep the license, copyright and attribution notices, include a copy of the license, and state the changes you made to files.
- **No trademark grant.** The license does not give you the right to use the names, marks or mascot of the project. See [Trademarks](/docs/legal/trademarks/).
- **No warranty.** The software is provided **"AS IS"**, without warranties or conditions of any kind.
- **Limitation of liability.** The authors and contributors are not liable for damages arising from the use of the software, as the license text details.

## Use at your own risk

kage is early software: v0.5.0 is tagged locally and not published, and only linux/amd64 is tested. In particular:

- **Close door** changes your firewall rules (adds rules to `DOCKER-USER`). It has been tested on a disposable VM, not on a production machine, and IPv6 is not changed.
- **Fix** edits your compose file. kagectl keeps a backup next to it and `kagectl undo` restores it, but you remain responsible for reviewing the diff and recreating containers.
- **Stop** stops a container; stopping the wrong one can interrupt a service.
- **`kagectl exposure`** is tested with mocks only and its answer is advisory. A grade, a finding or an "all clear" from kage is not a guarantee that your system is secure.

Test changes on a machine you can afford to break first.

## Third-party software

kagectl includes third-party Go modules under their own licenses. See [Third-party notices](/docs/legal/third-party/).
