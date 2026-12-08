# BIR Alphalist (.DAT) Generator — 1604-C/E

Turn a payroll or payee CSV into the year-end alphalist `.DAT` file a Philippine withholding agent attaches to **BIR Form 1604-C** (employees) or **BIR Form 1604-E** (payees under expanded withholding) — after checking every row. Part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/), open-source software for micro and small businesses in India and the Philippines.

Explainer: https://sreenivas-sadhu-prabhakara.github.io/bir-alphalist-dat-generator-1604/

## What it does

- Reads a CSV by column name (download a template from the tool), so any payroll or accounting export works after renaming headers. Extra columns are ignored with a note.
- Checks each row. **Errors** stop the file: a TIN that is not nine digits, a branch code that does not fit, a name the DAT cannot carry, employment dates outside the taxable year, gross compensation that is not non-taxable + taxable, non-taxable 13th month pay over the ceiling, a refund larger than the tax withheld, the same employee twice in one schedule, a malformed ATC or rate.
- Re-does the tax. **1604-C:** the annual tax on total taxable compensation from the graduated table, compared with your tax due, and your Jan–Nov plus December withholding (less refunds) compared with that tax due — over- and under-withholding are shown in pesos. **1604-E:** income payment × rate compared with tax withheld, to the centavo. Blank tax figures are filled in from the computation. Differences are **warnings**, because they can be legitimate (compensation from a previous employer, for example).
- Writes the `.DAT`: a header record, then for each schedule its detail records and a control record of totals, all summed in whole centavos. File name `<TIN><branch><MMDDYYYY><form>.DAT`. A list with errors is never written.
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
| Alphalist DAT file (BIR Alphalist Data Entry module output) | H / D / C records per schedule, file naming — field order as documented below; validate in the BIR module |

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
  -tin 111-222-333 -branch 0 -rdo 050 -name "Sari Sari Ventures Inc" -year 2025 -out .
# exit 0 = written, 1 = errors in the data (listed), 2 = bad arguments or unreadable input
```

Flags `-branch-width` (default 4), `-schedule` (default 1) and `-ceiling` (default 90000.00) match the settings in the web interface.

Checks: `gofmt -l .` · `go vet ./...` · `go test ./...`

### CSV columns

1604-C: `schedule, tin, branch, last_name, first_name, middle_name, employed_from, employed_to, gross_compensation, nontaxable_13th_month, nontaxable_de_minimis, nontaxable_contributions, nontaxable_other, taxable_basic, taxable_13th_month, taxable_other, tax_due, withheld_jan_nov, withheld_december, over_withheld_refunded, substituted_filing, minimum_wage_earner` (required: `tin, last_name, first_name`)

1604-E: `schedule, tin, branch, registered_name, last_name, first_name, middle_name, atc, rate, income_payment, tax_withheld` (required: `tin, atc, rate, income_payment`)

Amounts may carry commas or a peso sign; at most two decimals. Dates `YYYY-MM-DD` or `MM/DD/YYYY`; blank employment dates mean the whole year. A TIN may include its branch code (`123-456-789-000`).

### DAT layout written

```
H<form>,<agent TIN>,<agent branch>,<12/31/YYYY>,<RDO>,"<agent name>"
D<sched>,<form>,<agent TIN>,<agent branch>,<12/31/YYYY>,<seq>,<detail fields…>
C<sched>,<form>,<agent TIN>,<agent branch>,<12/31/YYYY>,<sum of each amount column…>
```

1604-C detail: employee TIN, branch, "last", "first", "middle", from, to, gross, non-taxable 13th month, de minimis, contributions, other, total non-taxable, taxable basic, taxable 13th month, other, total taxable, tax due, withheld Jan–Nov, December, refunded, adjusted, substituted filing Y/N, MWE Y/N.
1604-E detail: payee TIN, branch, "registered name", "last", "first", "middle", ATC, rate %, income payment, tax withheld.
CRLF line ends, names upper case in double quotes, amounts `1234.56`.

## Scope and accuracy

- **The field order is this tool's implementation, not a copy of a BIR specification.** The BIR revises its Alphalist Data Entry module and its layouts by schedule. The layout is defined in one place (`internal/alphalist/dat.go`, `employeeAmounts` in `form1604c.go`) so it can be adjusted. **Always open the generated file in the BIR's Alphalist Data Entry & Validation Module before submitting.**
- Schedule numbers are not interpreted: you set the schedule the current module uses for each list (per row, or a default). One detail layout is used for all 1604-C schedules and one for all 1604-E schedules; schedules the BIR lays out differently (for example, separate previous-employer columns) are not modelled.
- Branch-code width (default 4 digits), the 13th month ceiling (default ₱90,000) and the default schedule are settings — check current rules.
- Names are upper-cased; Ñ is written as N, commas and double quotes are removed (each reported as a warning); other non-ASCII letters are rejected for you to retype. Names over 50 characters are flagged, not cut.
- Tax tables cover taxable years 2018 onward only. Tax is rounded half-up to the centavo.
- It does not compute payroll, classify income as taxable, decide substituted-filing eligibility (it only flags a part-year employee marked for it), or produce BIR Forms 2316/2307 or the 1604 returns themselves.
- No network calls; nothing leaves your machine. Not tax advice.

## Licence

MIT — see [LICENSE](LICENSE).
