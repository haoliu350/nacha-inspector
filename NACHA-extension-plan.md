# NACHA inspector and test file generator

## Recommendation

Build for desktop VS Code first. Use TypeScript for editor integration, a webview for the inspector and form, and a small Go executable that imports github.com/moov-io/ach. Keep the executable usable from the terminal so the same saved scenarios work in automated tests. Scope the first release to synthetic test files and inspection. Exclude transmission and production approval.

If the immediate need is just inspection, try [ACH Atlas](https://marketplace.visualstudio.com/items?itemName=SmallStepsStudio.ach-atlas) with synthetic data. Its listing covers field hovers, navigation, and control checks. Rule-driven returns and NOCs are the strongest reason to build a custom tool.

## Components and boundaries

- Create sibling directories for the extension and Go helper. Leave ach/ unchanged. The inspected checkout is bac90ea1, nine commits after v1.72.2. Use a local Go workspace during development and pin a tested Moov module version for releases. Include upstream licenses and notices.
- Use the VS Code [editor API](https://code.visualstudio.com/api/references/vscode-api#TextEditor) for selections, decorations, hover and diagnostics. Use a [webview](https://code.visualstudio.com/api/extension-guides/webview) beside the editor. Plain TypeScript and HTML are sufficient initially. Bundle with esbuild.
- Spawn the packaged helper directly without a shell. Send versioned JSON on stdin and receive JSON on stdout. Start with one process per request. Send document text, including unsaved edits. Cancel stale work and discard results for older document versions. Keep cursor movement local to the extension.
- Support inspect(text) returning a record index, decoded fields, batch relationships, totals and diagnostics. Support generate(scenario) returning ACH text and a validation summary. Keep Moov structs behind this interface. The [Lambda example](https://moov-io.github.io/ach/aws/lambda/nacha_to_json/lambda_nacha_to_json/) illustrates reading and validating ACH. See [the handler](ach/examples/example_lambda_nacha_to_json.go). No AWS account, HTTP server or Docker dependency is needed.
- Package the executable for each supported OS and CPU using [platform-specific VSIX builds](https://code.visualstudio.com/api/working-with-extensions/publishing-extension#platformspecific-extensions). Users need no Go installation. For remote workspaces, explicitly choose where the helper runs and document where data is processed.
- For a browser-first product, prototype Go WebAssembly in a worker using [Moov's existing demo](ach/docs/webui/ach_js.go). Test initialization, memory, cancellation and large documents before committing. [Browser extensions](https://code.visualstudio.com/api/extension-guides/web-extensions) lack Node APIs. Keep the same scenario and inspection contracts for both approaches.

## Inspector

Open the source and run **NACHA: Inspect File**. Show a file → batch → entry → addenda tree with controls and padding. Each selected record gets a table with field name, inclusive columns, width, raw text and decoded value. Show spaces explicitly on demand. Clicking a field highlights the exact source range. Moving the caret updates the table. Show validation issues even when the file cannot be fully parsed.

Use [Moov's reader](ach/reader.go) and File.Validate() for semantics. Preserve the original text separately. Build a small field layout catalog keyed by record type, Standard Entry Class (SEC) and addenda subtype. Cover reserved fields and padding. Verify layouts against [Nacha's field tables](https://achdevguide.nacha.org/ach-file-details) and [Moov's entry parser](ach/entryDetail.go). Test that each supported layout covers positions 1–94 exactly once. Mark unsupported variants as raw with a warning.

Moov supplies LineNumber for many records. Also index each logical record's source start. For ASCII records, convert inclusive columns a–b to VS Code offsets [start + a - 1, start + b). Use document.positionAt for editor positions. Preserve LF and CRLF. Flag non-ASCII or short records and avoid highlighting across record boundaries. Never regenerate the source from parsed JSON for highlighting.

Checks from the local fixtures, based on raw text inspection only

| Sample | Expected inspector behavior |
|---|---|
| [return-WEB](ach/test/testdata/return-WEB.ach) | Record 3 columns 30–39 show 0000012354 as $123.54. Record 4 starts with 799. |
| [cor-example](ach/test/testdata/cor-example.ach) | Record 3 shows zero amount. Record 4 starts with 798. |
| [ppd-debit-fixedLength](ach/test/testdata/ppd-debit-fixedLength.ach) | One 470-character line contains five records. The third record's amount spans physical columns 218–227. |
| [ppd-debit](ach/test/testdata/ppd-debit.ach) | Header is 75 characters. Report missing columns without shifting the next record. |

## Generator

Run **NACHA: Generate Test File**. Choose a scenario, enter parameters, preview counts and totals, then save to a new file. Use a JSON Schema for reusable presets. Store amounts as integer cents and identifiers as strings. Include a seed, creation timestamp, effective date and trace sequence for reproducibility.

Start with a synthetic original PPD checking debit and two response templates. Ask for original ODFI and RDFI routing numbers, company identification and name, original account, count and applicable scenario fields. Distinguish the original banks from the response sender and receiver and from file header destination and origin. Show derived identifiers, transaction codes, service class and traces in preview. Verify mappings against known-good bank test fixtures. Reject invalid widths, routing check digits, incompatible codes and sequence overflow before writing.

| Scenario | Rules |
|---|---|
| [Ordinary return](https://moov-io.github.io/ach/returns/) | Start with R01 for insufficient funds. Use CategoryReturn, a matching return transaction code and Addenda99. Preserve the original amount, original trace and original RDFI identification. Assign a new response trace. |
| [Notification of Change](https://moov-io.github.io/ach/changes/) | Use a COR batch, CategoryNOC, zero amount and Addenda98. Start with C01 and require a corrected account number. Preserve original references. See [Moov's COR example](ach/examples/example_corWrite_credit_test.go). |

Set the addenda indicator and link each addenda to its entry. Build separate batches for different categories. For each batch use AddEntry and Create, then file.AddBatch, file.Create, file.Validate and [ach.NewWriter(...).Write](ach/writer.go). Check errors at every step. Reparse the exact output and validate again. Independently compare counts, amounts, hashes, trace relationships and padding to the scenario. Moov validation alone cannot establish bank acceptance.

## Delivery order and acceptance tests

1. **Go proof of concept.** Generate 100 synthetic $25.00 R01 returns in one batch. Expect 100 entries, 100 type-99 addenda, $2,500.00 total returned, 200 entry/addenda records, four header/control records and six padding records. Verify 210 records in 21 blocks per [Nacha blocking rules](https://achdevguide.nacha.org/ach-file-overview). Repeat for 100 C01 NOCs with zero dollars and 100 type-98 addenda. Compare with independently approved test examples.
2. **Inspector.** Implement file and batch headers and controls, PPD, CCD, WEB and COR entries, 05, ordinary 98 and 99 addenda, and padding. Test both navigation directions with the fixtures above. Include malformed files, stale results and large documents.
3. **Generator UI.** Bind the form and saved JSON presets to the tested Go scenarios. Preview in the inspector before saving. Test bad input, canceled saves, identical reruns and prevention of accidental overwrites.
4. **Release.** Test packaged builds on clean machines. Mask account numbers, names and corrected data in the inspector by default. The original editor remains unmasked. Keep payloads out of logs and telemetry. Validate webview messages and enforce a restrictive content security policy. Add specialized layouts such as IAT, refused NOCs and dishonored or contested returns with dedicated fixtures.

This is a research plan. No extension or generator was built or executed.
