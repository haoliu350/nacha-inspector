# NACHA test engine

Run from this directory with Go 1.26+ and the sibling Moov checkout at ../ach. The go.mod replace directive selects that checkout. The samples were tested with Moov commit bac90ea1 and Go 1.27.4.

These are synthetic fixtures for local tests only. Never submit them to a bank. The routing numbers can correspond to real banks. The account identifiers, trace sequences and company are illustrative. Moov validation does not establish bank acceptance.

## Commands

```sh
go test ./...
go vet ./...
go run ./cmd/nacha codes
go run ./cmd/nacha validate samples/100-returns.ach
go run ./cmd/nacha validate samples/100-nocs.ach
go run ./cmd/nacha diagnose samples/inspection-warnings.ach
go run ./cmd/nacha inspect samples/100-returns.ach > inspection.json
go run ./cmd/nacha build templates/50x200.json > test-payments.ach
go run ./cmd/nacha generate templates/R01.json > returns.ach
go run ./cmd/nacha generate templates/C01.json > nocs.ach
go run ./cmd/nacha generate templates/C01.json | go run ./cmd/nacha validate -
```

The codes command exports the SEC transaction catalog and Moov return and change reasons as JSON for the extension build. Each other command accepts a path or a dash for stdin. Generation emits ACH text on stdout. Inspection and validation emit JSON. Errors go to stderr with nonzero exit status. Use new output paths because shell redirection replaces existing files. Inspection includes unmasked values.

## Multi-batch test files

The build command accepts the same plan as the VS Code generator. See templates/50x200.json for 50 copies of a PPD batch with 200 synthetic checking credits each. Add more batches or more entries to either array. Each batch has a repeat count, kind (payment for Inbound, reversal, return or noc), a single sec or a secs array, and entry rules. With multiple codes, repeat must cover each code at least once. Codes rotate in list order. The all-payments and all-responses templates exercise all supported payment and response SEC codes. Moov writes IAT batches after domestic batches. Use the advice template for a standalone ADV file. The returns-and-nocs template creates 100 PPD returns and 100 COR notifications in one file. Use separate return and noc templates to set independent repeat counts. Older mixed plans with changeCode remain readable. The reversals template generates synthetic batches with the description fixed to REVERSAL. ENR requires AUTOENROLL so it is unavailable for reversals. Set `useGeneratorHeader` to true to use the extension’s fixed institutions, local creation timestamp and file ID A. Otherwise the CLI uses the supplied header. Optional batch overrides include company, companyId, description, odfi, effective and settlementDate. The settlement date accepts YYYY-MM-DD and writes the three-digit day of year. Entry rules accept repeat, code, rdfi, amountCents, individualId, name, account and payment memo. ODFI and RDFI accept eight digits or a complete routing number. Random amounts range from 1 to 500 cents unless zero is required. Limits apply after multiplication. See the extension README for supported codes.

The `build` command supports up to 2,000,000 transactions and 5,000 batches within the batch and file control field widths. ADV supports 9,999 entries. Above 100,000 transactions, `WritePlan` streams Moov-validated batches to stdout and aggregates the file control. Discard partial output on a nonzero exit. The legacy `generate` command has separate limits.

### Transaction code selection

The codes command lists permitted transaction codes for each kind and SEC under `transactions`. Each option includes the minimum and maximum amount in cents. The generator sends a `transactionCodes` map for each entry, for example `{"repeat": 5, "transactionCodes": {"PPD": 32, "CCD": 49}, "amountCents": 1875}`. Include exactly one numeric code per selected SEC. In this example PPD uses $18.75 and CCD uses zero. For returns and NOCs, also supply the reason in `code`. ADV uses kind payment and transaction codes 81–88. Older templates without a map retain the original 22/27 direction defaults.

## Scenario rules

Edit a copy of a template. R01 produces a PPD return for a synthetic checking debit. C01 produces a COR notification with a new account identifier for each entry. Both use transaction code 26 and service class 225. The response sender is the original RDFI. The response receiver is the original ODFI. The header models a direct test exchange. The date sets both creation and effective dates with a fixed creation time of noon. No settlement calendar is applied.

Use 1–100000 entries, nine-digit routing strings with valid checksums, a ten-character alphanumeric company ID and a company name up to 16 characters. Amounts are integer cents, positive for R01 and zero for C01. Traces and test identifiers are deterministic and repeat between runs. The two fixtures represent alternative scenarios for the same synthetic originals.

## Validation and inspection

Generation creates controls with Moov, validates, writes, then parses and validates the bytes again. A separate fixed-width check compares routing, trace references, addenda, amounts, counts, hash, controls and padding with the requested scenario. The validate command runs the Moov reader and File.Validate on the supplied file. Summary totals are cents. Addenda counts cover ordinary 98 and 99 records.

Inspection returns the parsed Moov file and a record list. Line and column are one-based physical positions. Field start and end are one-based inclusive positions within each record. The viewer command outputs positions and validation status even for invalid records. Short records show the fields present. Unrecognized record types are shown as raw text. The strict inspect and validate commands fail on Moov errors.

The diagnose command emits JSON even when validation fails. Check valid for the default Moov result and sourceCount for separate source warnings. When the reader fails, recovery is relaxed if a new reader with SkipAll succeeded or partial if reader errors remain. A file-level validation failure after a successful read requires no retry. The viewer command adds original records to the report. The positions command only decodes layouts, for example when paging through an incomplete batch. Findings use one-based logical records. Record zero indicates no reliable location. The first 100 findings in each category are included. The sample inspection-warnings.ach is intentionally invalid.
