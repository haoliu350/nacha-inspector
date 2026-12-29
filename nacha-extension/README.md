# NACHA Inspector

Open an .ach or .nacha file in desktop VS Code and click the preview icon in the editor title or run **NACHA: Inspect File** from the Command Palette. The panel follows the current NACHA editor. To inspect another text format, run the command while that file is active.

Move the caret in the source to see field details. Select a field in the panel to select its exact source columns. Enter a record number and press Enter, use the previous and next buttons, or use the batch selector to jump to a batch header. Each batch shows its number, entry count, SEC code and company. The header and footer links open parsed controls. Selecting an entry or any of its consecutive addenda displays the entry followed by its addenda, ten at a time. Show spaces displays padding as dots. Positions count from 1, inclusive. Both panes show full values, including account numbers and corrected data.

The bundled Go executable reads the editor buffer on stdin, including unsaved changes. It runs locally in the desktop extension host. No server or Go installation is required. Moov validation is a format check, not a bank acceptance guarantee. Invalid input may show partial or unmapped records. Layouts cover domestic, IAT and ADV headers and controls, entry details, addenda 02, 05, 10–18, 98, 99 and padding. Short records show only available characters. Unknown domestic SEC codes use the common entry layout. Unmapped layouts appear as raw text. Summary counts are for recognized layouts. The inspection response limit is 64 MB.

## Generate a test file

Run **NACHA: Generate File**. The batch and entry multipliers start at 1. Each batch copies all its transaction rows. For example, 50 batches with 150 credit entries and 50 debit entries per batch produce 10,000 transactions. Select **Add transaction** for another rule, **Duplicate** to copy an entire batch template, or **Add batch** for a fresh one.

**Restore defaults** resets the entire form to today's date, the test institutions, and a single Inbound PPD batch with one entry. It leaves saved files untouched. **Select None** clears only that batch’s SEC tags. It preserves repeat counts and other inputs. Select at least one SEC in each batch to enable generation.

Select one or more addenda types and SEC tags. Each generated batch uses one SEC. The batch count automatically increases to cover all selected tags. Codes cycle in selection order. For example, 8 batches split across PPD, CCD and CTX produce 3 PPD, 3 CCD and 2 CTX batches. The distribution is shown under the tags. To use just the second addenda type, select it and then deselect the first.

### Make a return file

Select **Return** for Addenda 99 with the full Moov return code list. Choose **Add batch** and select **Noc** for COR entries with Addenda 98 and the full Moov change code list. Each section has independent batch and entry counts. For example, three Return batches with 50 entries each and one Noc batch with 25 entries produce 150 returns and 25 notifications in one file.

The dropdowns use the bundled Moov checkout’s 71 return codes and 20 change codes. Ordinary, dishonored and contested returns require separate batches. IAT accepts ordinary returns only. Refused NOCs use the refused Addenda 98 layout. Original trace references, settlement dates and corrected data are synthetic. Choose a reason appropriate for the SEC and scenario. Moov validation cannot establish that a reason is appropriate for a real payment.

### Generate synthetic reversals

**Reversal** uses the Inbound form with the company entry description locked to REVERSAL. The output uses the selected credit or debit for flexible codes. CIE requires a reversal debit. ARC, BOC, POP, RCK, TEL, TRC, TRX and XCK require reversal credits. ENR requires AUTOENROLL and is excluded. This mode creates test records from a template. It does not undo a previous payment or transform an existing file.

### SEC coverage

Use **Select all** to include each compatible SEC. Each selected code gets a share of the batches in that section. The generator follows the local Moov version and validates the serialized result.

| Batch type | SEC codes | Addenda |
| --- | --- | --- |
| Inbound | PPD, CCD, CTX, WEB, CIE, ACK, ATX, DNE, ENR, TRX | 05 |
| Inbound | POS, MTE, SHR | 02 |
| Inbound | ARC, BOC, POP, RCK, TEL, TRC, XCK | None |
| Inbound | IAT | 10–16 |
| Reversal | All inbound codes except ENR | Same as Inbound |
| Return | All inbound codes except ACK | 99, plus 10–16 for IAT |
| Noc | COR | 98 |
| Accounting Advice (ADV) | ADV | None |

### Transaction codes

Each entry row offers transaction codes for the selected batch type and SEC. Codes with identical menus share a dropdown. When menus differ, separate dropdowns appear under **Transaction codes by SEC**. For different values within the same menu, create separate batch templates. A change of batch type or SEC keeps compatible selections and replaces incompatible codes with a valid default. Return reasons and NOC change codes remain separate from account transaction codes.

- Inbound PPD offers checking, savings, general ledger and loan credits, debits where supported, and prenotes. CCD, CTX and IAT add zero-dollar remittances. Loan debit 55 is available on compatible reversals.
- Prenotes, zero-dollar remittances and NOCs use $0.00. Other selected SEC codes can share a positive amount on that row. The form applies the lowest applicable maximum. Returned prenotes may use zero where permitted.
- NOC offers 21, 26, 31, 36, 41, 46, 51 and 56. Return choices depend on the SEC. Accounting Advice offers 81 through 88. Service classes are calculated from the actual codes in each generated batch.

ACK, ATX, DNE, ENR and COR use zero amounts. DNE and ENR carry structured synthetic information. TRC, XCK and SHR use generated check or card data in place of the name. Moov writes IAT after domestic batches. ADV uses separate controls, one template and up to 9,999 entries per file. Select it on a fresh form.

The generator fixes the file origin at `691000134` (ASF APPLICATION SUPERVI) and the destination at `065000090` (CAPITAL ONE, NATIONAL A). It stamps the local date and time when generating and uses file ID A.

Each batch starts with Wells Fargo, company ID `121042882`, and ODFI `35506071`. Settlement defaults to today and is stored as the three-digit day of year. The effective date is independent. Blank descriptions vary by batch unless the batch requires a specific value such as REVERSAL, AUTOENROLL or REDEPCHECK.

Entries start with RDFI `03117611` and account `41420185647`. The engine calculates the routing check digit. Leave individual ID, name, and payment information blank for synthetic values per entry. Structured addenda follow the SEC format. Random amounts range from $0.01 to $5.00. You can enter larger amounts where allowed. Zero-dollar codes and NOCs use zero. Random values can repeat. Trace numbers are unique within each generated file.

Choose **Generate file** and save to a new local path. The inspector opens automatically. Use only synthetic values and never submit generated files to a bank.

### Large test files

The generator supports up to 5,000 batches and 2,000,000 transactions per file. For example, use 100 PPD batches of 20,000 entries to generate about 380 MB with Addenda 05. The generator stages output in a private temporary directory before saving. Allow space for both copies.

Above 100,000 transactions the engine writes one batch at a time. Moov validates and reads back each serialized batch, then the engine aggregates the controls and validates the file control. Smaller files get a full Moov round trip. The batch control holds up to 999,999 entries plus addenda combined, so a PPD batch with one addenda per entry fits 499,999 transactions. The file control holds up to 999,999 ten-record blocks. IAT batches consume more records per transaction. ADV files retain the 9,999-entry sequence limit.

## Validation issues

Normal inspection checks the editor buffer automatically. If Moov rejects the read, the inspector retries with SkipAll to see whether the records can be parsed. The first result determines validation status. Structural errors may remain. The field tables always use the original text. The inspector never repairs or writes the file.

Expand the issue count and select a record to jump to it. The inspector highlights the field when it can identify its position. Some checks only identify a batch footer or the file. One rejected entry can cause further addenda and control errors. The list shows up to 100 findings per category and cannot establish a percentage of valid transactions.

Separate source warnings flag short records, unknown record types, NUL characters and nondigit entry amounts, even when Moov normalizes the input. The synthetic sample **inspection-warnings.ach** has a blank account at record 3 and an incorrect check digit at record 101.

## Special cases

- The addenda navigation box jumps to a one-based number within the selected entry. The entry stays above the selected page. CTX, ATX and TRX returns can carry the original count in columns 55–58. The panel separately counts the attached records. Forward count mismatches are flagged.
- A batch is marked REVERSAL only when its trimmed company entry description matches that exact uppercase word. Moov validation separately uses a case-insensitive comparison.
- Select a DNE, ENR or self-contained TXP addenda 05 to see clickable payment subfields. The original text stays available. DNE dates use MMDDYY while ordinary return dates use YYMMDD. DNE SSNs are visible in full.
- The inspector uses Moov's code descriptions and parses compound C03, C06 and C07 corrections when the original spans can be identified. It distinguishes POP, SHR, TRC, ACK and ATX field meanings.
- Addenda 05 punctuation is preserved. Invisible controls are shown as Unicode codes. A warning identifies the first unsupported character in a payment field. The badge always reflects default Moov checks. Source locations follow characters in the editor, including non-BMP characters. Embedded line breaks remain record boundaries. The inspector does not reconstruct split EDI segments or repair invalid encodings.

## Development

On an Apple Silicon Mac, keep nacha-engine and ach beside this directory. Run npm ci, npm run build, npm test and npm run package. The build requires Go and Node.js. Use Extensions > Install from VSIX to install the darwin-arm64 package.

## Large files

Use **NACHA: Open Large File** or right-click a local ACH file in Explorer. **NACHA: Inspect File** also uses this mode for saved files larger than 8 MiB. This read-only panel scans fixed-width records into a compact index and displays the selected records from disk. It does not see unsaved changes. When VS Code exposes the original text editor, moving the caret in that editor updates the inspector. On oversized files VS Code can hide the entire text model from extensions. In that case a separate read-only source tab opens automatically with up to 20,000 original records. Use this tab for cursor tracking. Its tab title shows the record range and the inspector displays absolute record numbers. Line numbers in the read-only tab are relative to the current page.

Click any field to select it in the source tab. Move to the first or last record to load an adjacent range. Jump anywhere with the inspector's Record input or batch selector. Use Show source to return to the synchronized tab if you switched back to the unsynchronized original. The source tab reads the saved file without modifying it.

Use 94-byte ASCII records, with consistent LF, CRLF or no separators, and at most 5,000 batches. Summary counts reflect record types, and dollar totals come from the footer. Select **Check file** to run Moov against the complete saved file. The check runs separately from navigation and can use several GB of memory. Closing the panel cancels it.
