# Two-million-entry NACHA load test

The synthetic [inbound-2m.ach](inbound-2m.ach) is for local testing only. Do not submit it for processing. It contains 410,436,100 bytes, 4,320,380 records, 432,038 blocks and 201 batches. Each 94-byte record ends with LF.

## Measured performance

VS Code 1.151.1 on macOS arm64, 16 GiB RAM. The clock starts after the development host starts. Filesystem caches were warm after generation and verification. These are individual observations and exclude application startup.

| Event | Elapsed |
|---|---:|
| Native open command, preliminary run | 835 ms |
| Native open command, integrated run | 908 ms |
| NACHA command through first webview render, including activation | 403 ms |
| Integrated run, start to rendered inspector | 1,312 ms |
| Separate Moov CLI validation | 5.18 s |
| Generation with per-batch validation | 5.75 s |

[Timing events](vscode-timing.jsonl) use a monotonic stopwatch. The preliminary run measured only native opening because the inspector command had not been activated. The integrated run invoked it directly. The native milestone is resolution of vscode.open. The inspector milestone is an acknowledgement after two animation frames following DOM population. Events are rounded individually. The native tab opened before the open operation completed. VS Code did not expose an active TextEditor to the extension host for this oversized file. The raw file and parsed controls were also verified in the regular VS Code UI.

The panel uses a read-only on-disk index and parses requested pages. It excludes full-file Moov validation. The [validation result](moov-validation.json) and [independent audit](audit.json) cover the whole saved file. Native editing features such as tokenization and folding are disabled automatically by VS Code at this size.

## Coverage

1,200,000 inbound entries with one or more type 05 addenda and 300,000 with type 02. The 500,000 responses are 250,000 type 99 returns and 250,000 type 98 NOCs. The main file has 22 SEC codes. The [standalone ADV sample](adv-companion.ach) uses Moov's ADV example layout and contains two accounting advice entries outside the load-test count. Moov requires ADV-only files. Scenarios exercise parsing and controls, not every bank-specific business rule. Original references are synthetic, not reconciled to a payment history.

| Jump to record | Scenario |
|---:|---|
| 3 | PPD prenote |
| 40007 | CTX with 9,999 addenda |
| 80006 | ATX with 9,999 addenda |
| 160009 | DNE |
| 180011 | ENR |
| 250016 | MTE with type 02 |
| 310022 | REVERSAL batch |
| 3320269 | First return |
| 3820317 | First NOC |
| 4320367 | IAT return |
| 4320377 | File control |

## Reproduction

Run from the project root. The benchmark opens a separate VS Code development window and appends timing events. Use NACHA: Open Large File for manual inspection.

```sh
(cd nacha-extension && npm run build && npm test)
python3 load-test/audit.py
GOMEMLIMIT=3200MiB /usr/bin/time -p nacha-extension/bin/nacha validate load-test/inbound-2m.ach
sh load-test/run.sh
```

The [generator](../nacha-engine/cmd/loadtest/main.go) uses the sibling Moov examples and the two original sample headers. Run (cd nacha-engine && go run ./cmd/loadtest) in a fresh copy without the target file. Existing files are protected against overwrite. The smaller smoke.ach uses three entries per ordinary batch and contains the same 9,999-addenda stress cases.
