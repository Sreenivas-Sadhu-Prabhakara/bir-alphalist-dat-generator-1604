# BIR Alphalist (.DAT) Generator — 1604-C/E

Turn a payroll or payee CSV into the year-end alphalist `.DAT` file a Philippine withholding agent attaches to **BIR Form 1604-C** (employees) or **BIR Form 1604-E** (payees under expanded withholding) — after checking every row. Part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/), open-source software for micro and small businesses in India and the Philippines.

Explainer: https://sreenivas-sadhu-prabhakara.github.io/bir-alphalist-dat-generator-1604/

## What it does

- Reads a CSV by column name (download a template from the tool), so any payroll or accounting export works after renaming headers. Extra columns are ignored with a note.
- Checks each row. **Errors** stop the file: a TIN that is not nine digits, a branch code that does not fit, a name the DAT cannot carry, employment dates outside the taxable year, gross compensation that is not non-taxable + taxable, non-taxable 13th month pay over the ceiling, a refund larger than the tax withheld, the same employee twice in one schedule, a malformed ATC or rate.
- Re-does the tax. **1604-C:** the annual tax on total taxable compensation from the graduated table, compared with your tax due, and your Jan–Nov plus December withholding (less refunds) compared with that tax due — over- and under-withholding are shown in pesos. **1604-E:** income payment × rate compared with tax withheld, to the centavo. Blank tax figures are filled in from the computation. Differences are **warnings**, because they can be legitimate (compensation from a previous employer, for example).
- Writes the `.DAT` **to the BIR's published record layout** — Revenue Memorandum Circular No. 61-2024, Annex "A" (see [Layout and its source](#layout-and-its-source)): a four-field header, then the schedule's detail records and its control record of totals, summed in whole centavos. File name `<TIN><BC><MMDDYYYY><FORM TYPE>.DAT` per Annex "B". A list with errors is never written.
- Local web interface, plus a `generate` command for scripts. Only the agent's own details are remembered (in a local JSON file, mode 0600); payroll rows are never stored.

## Who it is for

Employers and payors — sari-sari stores with a few staff, clinics, contractors, small manufacturers — who file BIR Form 1604-C and/or 1604-E and today re-type their list into the BIR's Alphalist Data Entry module.

## Rules it implements

| Rule | What the tool does with it |
|------|----------------------------|
| BIR Form 1604-C, Annual Information Return of Income Taxes Withheld on Compensation | Builds and checks the alphalist of employees attached to it |
| BIR Form 1604-E, Annual Information Return of Creditable Income Taxes Withheld (Expanded) | Builds and checks the alphalist of payees attached to it |
| NIRC Sec. 24(A)(2), graduated income tax rates for individuals, as amended by RA 10963 (TRAIN) | The 2018–2022 table and the 2023-onwards table, used to compute each employee's annual tax due |
| ₱90,000 exclusion of 13th month pay and other benefits (TRAIN) | Default ceiling for `nontaxable_13th_month`; a setting — check current rules |
| RMC No. 61-2024 (13 May 2024), Annex "A" — file structures for the annual alphalist | The field order, field count and record markers written for 1604-C Schedule 1 and 1604-E Schedule 3 |
| RMC No. 61-2024, Annex "B" — standard file naming convention | `<TIN><BC><MMDDYYYY><FORM TYPE>.DAT` |
| RMC No. 15-2025 (25 Feb 2025) — Alphalist Data Entry and Validation Module v7.4 | The module to validate against before submitting; also the source of the physical encoding (comma-separated, CRLF, quoted name columns) |

Tax rates per ATC for 1604-E are **not** built in: you give the rate on each row, because rates change by issuance and the tool will not guess them.

## Install and run

Requires Go 1.25 or later. Standard library only.

```sh
git clone https://github.com/Sreenivas-Sadhu-Prabhakara/bir-alphalist-dat-generator-1604
cd bir-alphalist-dat-generator-1604
go build
./bir-alphalist-dat-generator-1604            # http://127.0.0.1:8080
./bir-alphalist-dat-generator-1604 -addr 127.0.0.1:9000 -data ~/alphalist-data.json
```

Command line:

```sh
./bir-alphalist-dat-generator-1604 generate -form 1604E -csv payees.csv \
  -tin 111-222-333 -branch 0 -name "Sari Sari Ventures Inc" -year 2025 -out .
# exit 0 = written, 1 = errors in the data (listed), 2 = bad arguments or unreadable input
```

Flags `-branch-width` (default 4) and `-ceiling` (default 90000.00) match the settings in the web interface. There is no schedule flag: the schedule number is field 1 of every record and decides how many fields follow, so it comes from the form.

Checks: `gofmt -l .` · `go vet ./...` · `go test ./...`

### CSV columns

1604-C: `schedule, tin, branch, last_name, first_name, middle_name, employed_from, employed_to, gross_compensation, nontaxable_13th_month, nontaxable_de_minimis, nontaxable_contributions, nontaxable_other, taxable_basic, taxable_13th_month, taxable_other, tax_due, withheld_jan_nov, withheld_december, over_withheld_refunded, substituted_filing, minimum_wage_earner` (required: `tin, last_name, first_name`)

1604-E: `schedule, tin, branch, registered_name, last_name, first_name, middle_name, atc, rate, income_payment, tax_withheld` (required: `tin, atc, rate, income_payment`)

Amounts may carry commas or a peso sign; at most two decimals. Dates `YYYY-MM-DD` or `MM/DD/YYYY`; blank employment dates mean the whole year. A TIN may include its branch code (`123-456-789-000`).

`schedule` may be left blank; the only value accepted is the schedule the form writes (1604-C: `1`, 1604-E: `3`), and any other value is an error naming the schedule it belongs to. `minimum_wage_earner = Y` is an error for the same reason: minimum wage earners are 1604-C Schedule 2, a different record.

### Layout and its source

The field order, the field count and the literal markers in field 1 are the BIR's
published ones, not this tool's invention. The source is **Revenue Memorandum
Circular No. 61-2024** (issued 13 May 2024), **Annex "A"**, published by the BIR
as the sheet "FILE STRUCTURES" of
[RMC No.61-2024 Annexes.xlsx](https://bir-cdn.bir.gov.ph/BIR/pdf/RMC%20No.61-2024%20Annexes.xlsx);
the file name is Annex "B" of the same circular. Validate the output against
**Alphalist Data Entry and Validation Module version 7.4** (RMC No. 15-2025,
25 February 2025) plus its ATC patch — the current module on
[bir.gov.ph/downloadables](https://www.bir.gov.ph/downloadables), checked
15 December 2026. The BIR's download page now links RMC No. 15-2025 as the
file-structure reference, but that circular's Annex "A" revises the SAWT layout
only, so the 1604 layouts in RMC No. 61-2024 are still the operative ones.

```
H1604C,<agent TIN>,<agent branch>,<12/31/YYYY>                     4 fields
D1,1604C,<agent TIN>,<branch>,<12/31/YYYY>,<seq>,<43 more>         49 fields
C1,1604C,<agent TIN>,<branch>,<12/31/YYYY>,<31 totals>             36 fields

H1604E,<agent TIN>,<agent branch>,<12/31/YYYY>                     4 fields
D3,1604E,<agent TIN>,<branch>,<12/31/YYYY>,<seq>,<10 more>         16 fields
C3,1604E,<agent TIN>,<branch>,<12/31/YYYY>,<total withheld>         6 fields
```

The header carries **no RDO code and no registered name** — the annual alphalist
header is four fields. A 1604-E record is **D3/C3**, not D1/C1, and its detail
puts `INCOME_PAYMENT` **before** `TAX_RATE`.

One place the annex and the shipped module disagree: Annex "A" gives the 1604-E
control record's `RETRN_PERIOD` as DATE width 7, `MM/YYYY`, but the BIR module
writes `MM/DD/YYYY` there, because it builds the control from the same key as
the detail records. This tool follows the module, since the module is what has
to accept the file. Every other field matches both.

The physical encoding is in no annex. It is taken from the generator inside the
BIR's own module version 7.4: one record per line, fields joined with a comma,
CRLF line ends, plain ASCII, no escaping, double quotes around the four name
columns only (an empty name is written as nothing between two commas), amounts
with two decimals and no thousands separator, dates `MM/DD/YYYY`.

**Which schedules it writes.** Each schedule has its own layout, so the tool
writes only the two it holds the data for: 1604-C **Schedule 1** (employees,
BIR Form 2316) and 1604-E **Schedule 3** (payees subject to expanded
withholding, BIR Form 2307). Schedule 2 (minimum wage earners, a 59-field
record) and Schedule 4 (payees exempt from withholding, a 14-field record) are
refused with a message rather than written in the wrong shape — enter those in
the BIR module.

**Official columns this tool leaves empty.** It writes them the way the BIR
module writes a field left empty — `0.00` for an amount, nothing for text — so
the record is the right length. Fill them in the BIR module if they apply to you:

| Field | Column | Why |
|-------|--------|-----|
| 12 | `REGION_NUM` | not collected |
| 13–23 | the eleven `PREV_*` columns | a previous employer's figures are not collected |
| 26 | `PRES_NONTAX_GROSS_COMP_INCOME` | **the annex contradicts itself** — see below |
| 27 | `NONTAX_BASIC_SAL` | a minimum wage earner's exempt wage belongs in Schedule 2 |
| 40 | `PREV_TAX_WTHLD` | not collected |
| 45 | `NATIONALITY` | not collected |
| 46 | `EMPLOYMENT_STATUS` | list of values (R, S, C, P, CP, AL) — not collected |
| 47 | `REASON_SEPARATION` | list of values (NA, T, TR, R, D) — not collected |
| 49 | `TAX_CREDIT_PERA` | not collected |

Field 26 is left at zero on purpose. Annex "A" names it
`PRES_NONTAX_GROSS_COMP_INCOME` and describes it as "Non-Taxable Gross
Compensation Income from present employer", but describes the matching
previous-employer column (field 13, `PREV_NONTAX_GROSS_COMP_INCOME`) as plain
"Gross Compensation Income Previous". Either reading duplicates a column that is
already unambiguous — field 32 carries the total non-taxable and field 37 the
gross — so this tool guesses neither. **Check current rules** and set it in the
BIR module if your situation needs it.

## Scope and accuracy

- The field order is the BIR's published one, cited above, and lives in one place (`internal/alphalist/dat.go`, with the control-record order in `employeeAmounts` in `form1604c.go`) so a later circular can be followed in one edit. **Always open the generated file in the BIR's Alphalist Data Entry & Validation Module before submitting** — its validator is the final word, and nobody has run this tool's output through it on Windows.
- It writes 1604-C Schedule 1 and 1604-E Schedule 3 only, and leaves the official columns listed above empty. A file it writes is the right shape; it is not necessarily a complete return.
- Branch-code width (default 4 digits) and the 13th month ceiling (default ₱90,000) are settings — check current rules. Annex "A" gives `BRANCH_CODE` as four digits and the BIR module writes four, so anything else is warned about.
- Submission: validate in the BIR module, then submit through the BIR eSubmission facility. This tool prints no submission address, because none could be confirmed from a BIR source — check with your RDO or on bir.gov.ph.
- Names are upper-cased; Ñ is written as N, commas and double quotes are removed (each reported as a warning); other non-ASCII letters are rejected for you to retype. Names over 50 characters are flagged, not cut.
- Tax tables cover taxable years 2018 onward only. Tax is rounded half-up to the centavo.
- It does not compute payroll, classify income as taxable, decide substituted-filing eligibility (it only flags a part-year employee marked for it), or produce BIR Forms 2316/2307 or the 1604 returns themselves.
- No network calls; nothing leaves your machine. Not tax advice.

## Licence

MIT — see [LICENSE](LICENSE).
