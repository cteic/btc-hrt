---
'@cteic/btc-hrt': minor
---

First release. `explain(input, { nowUnix, network })` decodes a BOLT 11 invoice or a raw Bitcoin transaction into a plain-English headline and typed, guard-checked data, with a Go WebAssembly core that ships in the package. Includes the stable error codes with messages, BigInt amount helpers, a Node entry point that loads from disk, asset URLs for bundlers and the `btc-hrt-assets` copy command.
