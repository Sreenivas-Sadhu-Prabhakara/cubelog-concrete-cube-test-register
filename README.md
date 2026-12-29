# CubeLog: Concrete Cube Test Register

CubeLog is part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/), free software for micro and small businesses in India and the Philippines.

## What it does

A register for concrete strength specimens, run on your own machine:

- **Register each cube set** when it is cast: set ID, batch, pour location, grade, optional mix reference, casting date, specimen size (150 or 100 mm cubes for IS 456, 150 x 300 or 100 x 200 mm cylinders for ACI 318 / NSCP).
- **Tests owed.** Each set is owed a 7-day and a 28-day test. The first page lists every untested one: missed first, then due, then upcoming.
- **Crushing loads to strength.** Loads in kN per specimen; strength = load / nominal area, to 0.01 N/mm². The sample result is the mean of its specimens, rounded once.
- **Running mean and standard deviation** per grade and mix, over valid 28-day results in casting order (n - 1 divisor).
- **Acceptance test** per batch: IS 456 Table 11 (groups of four non-overlapping consecutive results, mean and individual limits, SD term rounded to 0.5 N/mm²) or ACI 318 26.12.3.1 / NSCP 2015 426.12.3.1 (every run of three, individual limit). Every figure is a setting an engineer confirms; until then every verdict and report is stamped **DRAFT**.
- **Stamped report per batch**, printable or saved as PDF: sets in casting order with loads, specimen strengths, 7-day guide, 28-day result, corrections and voids; the groups; the rule and figures used and who confirmed them; the hash-chain check; and a fingerprint.

The register is append-only. A wrong set or result is corrected by a new entry that supersedes the old one; both stay and the report shows what changed, when and why. A set registered in error is voided with a reason and stays on its report, struck through. Each entry carries a SHA-256 hash over the previous entry's hash and its own content (canonical form `cubelog-entry-v1`); the chain is re-walked on every page load and every report, names the first broken entry, and blocks new entries until the backup is restored.

## Who it's for

Site QA engineers, small testing labs, RMC plants and project management consultants who keep cube registers on paper or in spreadsheets.

## Ways this tool could mislead you, and what it does about each

| Risk | What the tool does | Tests |
|---|---|---|
| The acceptance margins in force are not what the tool assumes (IS 456 Amendment 1 says fck + 4 / fck - 4 for M20+; Amendment 3 reportedly fck + 3 / fck - 3) | Every figure is a setting; the starting values are unconfirmed and every verdict, banner and report says DRAFT until an engineer saves them with name, date and the copy of the code checked. That save is a hashed register entry and the report names it. | `TestAmendmentMarginDecidesTheVerdict`, `TestWorkedExampleMeetsAsDraft`, `TestRulesValidateAndConfirm` |
| A 7-day, late-crushed or invalid sample is counted toward acceptance | Only 28-day results inside the age window (0 days either side by default) and passing the specimen-count and +/-15 % checks are judged; the rest are named as "not judged". A late cube reads stronger than the concrete was at 28 days. | `TestOnlyTwentyEightDayInWindowValidResultsCount`, `TestVariationIsExact` |
| Missing, missed, pending or voided tests read as "all clear" | The verdict is "not yet judged" while anything is open; a missed 28-day test stays open and is referred to the engineer; a batch of only voided sets is never judged; voids are listed on the report. Fewer than four results never "meets". | `TestPendingAndMissedTestsAreNeverAllClear`, `TestVoidKeepsTheSetAndBlocksResults`, `TestSmallLotIsShownButDoesNotPass` |
| A number typed wrong becomes a plausible strength (decimal comma, tonnes for kN, 100 mm cube taken as 150 mm) | One strict parser: a comma only as a thousands separator (1,050 or 1,00,000), anything else refused with what was typed; specimen size is per set and printed; a 28-day result under half or over three times the grade is flagged. | `TestParseScaledCommas`, `TestFormattedValuesReadBack`, `TestPlausibilityCatchesTonnesAndWrongSize`, `TestBadNumbersAreRefusedWithWhatWasTyped` |
| A failing result is quietly edited | No edit or delete path. Corrections supersede and stay visible; the hash chain detects a changed, removed or reordered entry and names it. | `TestCorrectionsSupersedeAndStayVisible`, `TestChainNamesTheTamperedEntry`, `TestBrokenChainOpensButRefusesWrites` |
| Wrong grouping or SD: a late-recorded set shifts the groups, grades or mixes are mixed, the SD term is rounded wrongly | Results are ordered by casting date, not entry order; a batch is one grade and one mix; SD is per grade and mix with n - 1; the 0.825 x SD term is rounded half up to 0.5 in exact integer arithmetic; limits are compared exactly. | `TestLateRecordedSetLandsInCastingOrder`, `TestLateCorrectionEqualsRightFirstTime`, `TestBatchIsOneGradeAndMix`, `TestSDTermRoundsToHalf`, `TestExactTieOnTheMeanPasses`, `TestEstablishedSDReplacesAssumed` |

## The named rules it implements

All figures live in one file, `internal/cube/rules.go`, and are editable under **Acceptance figures**.

| Rule | Starting value in the tool | Source, and date read | Status |
|---|---|---|---|
| IS 456:2000 cl. 16.1(a) as amended by Amd 1 (June 2001): mean of any group of four non-overlapping consecutive results | groups of 4, non-overlapping | BIS copy with Amd 1 and 2, https://law.resource.org/pub/in/bis/S03/is.456.2000.pdf (read 29 Dec 2026) | read |
| IS 456 Table 11 column 2, M15 | mean >= max(fck + 0.825 x SD rounded to 0.5, fck + 3) | same copy | read |
| IS 456 Table 11 column 2, M20 and above | mean >= max(fck + 0.825 x SD rounded to 0.5, **fck + 3**) | Amd 1 text in the same copy reads fck + 4. Amd 3 (Aug 2007) reportedly changes it to fck + 3: Open MSME law check of 22 Dec 2026 and https://www.scribd.com/document/394615048/IS-456-2000-A3-2007-pdf (search result, not opened) | **unconfirmed: engineer must confirm** |
| IS 456 Table 11 column 3, individual result | M15 >= fck - 3; M20+ >= **fck - 3** | Amd 1 text: fck - 3 (M15), fck - 4 (M20+); Amd 3 reportedly fck - 3 for both | **unconfirmed** |
| IS 456 Table 8 assumed SD | M10-M15 3.5, M20-M25 4.0, M30-M50 5.0 N/mm², the values for good site control. The Table 8 note raises them by 1 N/mm² where control falls short (no weigh batching, no checks of aggregate moisture and so on); the starting values do not, so set them yourself | law.resource.org copy, 2000 text (read 29 Dec 2026) | read; amendments not checked |
| IS 456 9.2.4.1(a) results for an established SD | 30 | same | read |
| IS 456 15.4 sample result | mean of 3 specimens; invalid if any is more than 15 % from the mean | same | read |
| IS 456 15.1 | the 28-day strength alone decides; 7-day results are a guide | same | read |
| IS 456 small pour (fewer than four samples, up to 30 m³) | mean >= fck + 4, each >= fck - 2; shown for reference only, never a pass | secondary sources via search, 29 Dec 2026 | **unconfirmed** |
| IS 516 (Part 1/Sec 1):2021 | cited as the strength test method | Open MSME law check of 22 Dec 2026 (BIS committee list) | edition confirmed; content not used |
| ACI 318 26.12.3.1 / NSCP 2015 Vol. I 426.12.3.1 | every run of 3 consecutive tests >= f'c; each >= f'c - 3.5 MPa when f'c <= 35 MPa, else >= 0.90 f'c | https://aedoconstruction.com/blog/concrete-core-testing-philippines/ and https://www.nrmca.org/wp-content/uploads/2020/04/Tip2w.pdf (search results, 29 Dec 2026) | **unconfirmed: secondary sources** |
| ACI 318 26.12.1.1 strength test | at least 2 cylinders of 150 x 300 mm or 3 of 100 x 200 mm | https://concrete.org/tools/frequentlyaskedquestions.aspx?faqid=13 (search result, 29 Dec 2026) | **unconfirmed** |
| ASTM C39 age tolerance | 28 days +/- 20 h is reported; the tool records whole days and starts at 0 days either side | https://open-exam-prep.com/study-guides/icc-reinforced-concrete-inspector/field-testing/cylinders-strength-acceptance (search result, 29 Dec 2026) | **unconfirmed** |

## Install and run

Needs Go 1.25 or later; no other dependency.

```sh
go run . -addr 127.0.0.1:8080 -data ./cubelog-concrete-cube-test-register-data.json
# or
go build && ./cubelog-concrete-cube-test-register
```

Open the address it prints. Tests: `go test ./...`.

The data file is plain JSON, written atomically and with mode 0600, so only your own user account (and an administrator of the machine) can read it. It holds set IDs, pour locations and the names of people who tested or confirmed; nothing else personal. The tool makes no outbound network connection; by default it listens only on loopback (127.0.0.1), and it refuses requests from other sites (non-JSON posts, foreign Origin, foreign Host). An empty, cut-off or foreign data file is refused at start-up instead of being opened as an empty register.

## Scope and accuracy: what it does not do

- It does not certify concrete or make it compliant. A "meets" verdict is arithmetic on the figures entered; acceptance is the engineer-in-charge's decision.
- It does not know the volume poured: no check of sampling frequency (IS 456 15.2.2), and the small-pour rule is reference only.
- Strength uses the nominal specimen size, not measured dimensions. Cylinder area goes through one floating-point step (pi) before rounding to 0.01 N/mm².
- No cores (IS 456 17.4), flexural tests, accelerated curing or test ages other than 7 and 28 days. No cube-to-cylinder conversion.
- The established SD for a group uses all valid results of that grade and mix cast up to the group's last sample, across batches. Settings changed later re-work earlier verdicts; each printed report records the figures and register entry it used.
- Hash-chaining detects changes to saved entries. It does not stop someone deleting or replacing the whole file: keep backups.
- Batches are grouped by name as typed (ignoring case, spaces and punctuation); the tool does not know which pours form one lot unless you name them so.
