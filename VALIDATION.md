# v1.4.1 validation / 驗證範圍

Validation date: 2026-12-01 (Asia/Taipei).

## Executed locally on Windows x64

- Official Go 1.27.4 Windows/amd64 archive downloaded and checked against its official SHA256: `178ab98950ac69ab25069307dc6ade79f3816e414cce95b4da166a115cde1e7e`.
- 30 automated tests passed, including native Win32 ABI/API availability and native callback payload copying. See `TEST_RESULTS.txt` in the Windows package for the final build's test output.
- `go vet ./...` passed.
- Native Windows x64 GUI-subsystem build completed with `CGO_ENABLED=0`; no installed .NET, Python, Go or external runtime is required to run the EXE.
- A preview process was launched in a separate test-data folder during development. The user then stopped desktop interaction and requested no further GUI operation. This is process-launch evidence only, not a completed GUI acceptance test.

## Algorithm, counting, export and storage checks

- Confirmed interval duration has no idle tail; one right-endpoint speed credit per interval avoids counting the first key of every burst as an extra interval.
- Daily display rejects short samples. Live and peak metrics require a complete 10-second burst and at least 20 input keys.
- Sliding peaks agree with an independent brute-force oracle for 1,600 randomized input/correction events, varying cadence and session gaps.
- Exact 10-second boundaries, live/peak denominator consistency, complete non-overlapping samples, pause/day resets and out-of-order timestamps are tested.
- IKI rhythm is independent of the daily idle threshold, uses exact interval sums, rejects insufficient/implausible samples and refuses to extrapolate from a retained minority of fast intervals. Backspace interrupts text-to-text pairs.
- Raw x64 keyboard packet parsing, make/break/repeat classification, Enter, shortcuts, AltGr, extended keys, multiple devices, disconnects and invalid packets are tested with deterministic packets.
- Native file replacement, repeat imports, changed-source refresh, corruption/future-schema rejection, byte-preserving legacy snapshots and persistence of aggregate data only are tested.
- v1.2/v1.3, older Portable JSON, v1.1 JSON and v1.0 CSV records remain separate datasets. Tests verify that overlapping dates and repeated imports do not add cumulative totals twice. Unknown speed/correction fields stay unavailable.
- CSV exports identify the metric version, window basis, histogram overflow cap, known/unknown fields and rhythm sample support. Legacy peaks are never labeled as sliding 10-second peaks.

## Not established by these checks

- No completed hands-on GUI acceptance test, screenshot proof, physical-keyboard ground-truth comparison, IME-output accuracy measurement or exhaustive hardware/remote-session test is claimed.
- Topmost behavior, focus retention, tray recovery after Explorer restarts, drag interactions, multi-monitor DPI transitions and visual clipping still require manual acceptance on the user's display configuration.
- The IKI cutoff and readiness rules are transparent product heuristics. They do not establish a validated measure of a person's typing ability.
- No image in this release is presented as an actual app screenshot; the icon is a graphic asset.

核心測試與 Windows 原生建置已執行；依使用者要求，後續不操作桌面介面，因此不宣稱已完成介面／實體鍵盤驗收。原始舊資料留在原位，僅匯入每日聚合紀錄。實際本機匯入核對另存於使用者交付資料夾，不會放入公開原始碼或 Release。

The v1.4.1 boundary regression verifies the first complete 10-second peak when no event arrives exactly on its boundary. The brute-force oracle now checks both event arrivals and the first eligible boundary. Builds disable VCS stamping so the source ZIP can reproduce the EXE byte for byte.
