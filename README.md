# WPM Monitor v1.4.1

[繁體中文](README.zh-TW.md) · English · [Releases](https://github.com/balla0603/WPM-Monitor/releases)

A portable Windows 10/11 x64 typing monitor. Four rounded dashboard pages, Traditional Chinese / English, light / dark themes, DPI scaling, double-buffered drawing, a system tray, draggable 7/30-day trends, HH:MM:SS durations and a non-activating topmost live-speed widget.

## Start and upgrade

Exit the previous version through its tray menu, then launch `WPM_Monitor_v1.4.1.exe`. No runtime or installation is required. This is an unsigned application.

The new version writes only daily aggregate statistics and settings to `%LOCALAPPDATA%\WPM Monitor 1.4\statistics.json`. On first start it copies the v1.2/v1.3 aggregate file into a separate legacy dataset and creates a byte-preserving snapshot. The original `%LOCALAPPDATA%\WPM Monitor 1.2\statistics.json` is never modified. Use **Data: v1.4 / Data: legacy (separate)** to inspect or export either dataset. Older metrics cannot be recalculated without event timestamps; they are never pooled with v1.4. Older local v1.1 JSON, Portable v2 JSON and v1.0 CSV archives are also imported into individually labeled datasets. Overlapping dates are never summed across versions. Missing speed/correction fields remain unavailable; original counters, time and observed duration are retained. Re-import refreshes cumulative daily rows without adding them twice and preserves every source snapshot.

Run WPM_Monitor_v1.4.1.exe --import-only to import/refresh local legacy files without opening any windows. Imported records are visible with the Data selector on Overview, Trends and History. Only one default monitor can run at once, including v1.2/v1.3. `--data-dir <folder>` is available for isolated development and verification; it does not import user history.

## What each speed means

All WPM figures use **5 physical input keystrokes = 1 standard word**. They do not measure committed text, Chinese characters, semantic accuracy or verified typing ability.

| Metric | Exact sample basis |
|---|---|
| Daily gross WPM | `12 × confirmed interval input keys / confirmed seconds`. Only the right-hand event is credited for each observed interval within the configured 0.5–5 s threshold. Each burst's first event remains in the physical-key total, but not the speed numerator. No timer adds an idle tail. Display requires ≥20 interval input keys and ≥5 s. |
| Daily estimated net WPM | `12 × max(interval input keys − interval backspaces, 0) / confirmed seconds`. Normal and repeated Backspace each estimate one correction; actual deletion size is unknowable without reading text. |
| IKI rhythm estimate | Direct physical input-to-input intervals, including Enter, with a fixed 5 s maximum, independently of the daily threshold. Backspace and unknown-size edits break input pairs. A 10 ms histogram sets a cutoff `min(5 s, max(0.5 s, 3 × approximate median IKI))`. Whole bins below the cutoff are retained. The rate uses **exact retained interval sums**, not histogram midpoints or an average of reciprocal intervals. Requires ≥30 retained intervals, ≥5 retained seconds, ≥70% retention, approximate median ≥30 ms and estimate ≤400 WPM. These are product heuristics, not a validated ability test. |
| Live gross WPM / widget | Physical input keys in `(now−10 s, now]`, divided by exactly 10 s. Requires a continuous observed burst spanning ≥10 s and ≥20 input keys in the window. The session threshold applies. It never extrapolates a fraction of a second to a minute. |
| Sliding 10 s peak | Highest eligible complete 10 s window, evaluated on every input/correction event. Same 10 s denominator and ≥20-key minimum. Windows crossing pause, day, unknown-size edit or session boundaries are excluded. |
| Median / P90 / WPM distribution | Complete **non-overlapping 10 s blocks** within bursts, each ≥20 input keys. Histogram buckets round WPM; the final bucket pools 300+. P90 can differ from the sliding peak because the windows differ. |
| Backspaces / 100 input keys | `(normal + repeated Backspace) / physical input keys × 100`. May exceed 100. **Not accuracy.** Delete, Ctrl+Backspace and Ctrl+Z have separate counters and are never assigned a guessed character count. |

The overview shows physical keys separately from interval-credit keys. Exports include both numerators, exact seconds, validity flags, sample counts, rhythm retention/cutoff and threshold interval-count/time arrays. Threshold array indexes represent 0.5, 1.0, …, 5.0 seconds; changing the setting affects future intervals only. Aggregated averages use summed counts and time.

## Input and privacy

Windows Raw Input receives physical keyboard make/break notifications in the background. Enter, letters, digits, space, numpad and punctuation are input keys. Navigation keys, Tab, ordinary shortcuts and modifier keys are excluded. AltGr text is supported. Text auto-repeat is counted separately and excluded from speed; Backspace auto-repeat is tracked separately and included in estimated corrections. Device and extended-scan identities prevent simultaneous keyboards or the two Enter keys from falsely sharing repeat state. Device removal clears its held state.

Arrival time comes from the Windows message timestamp, avoiding artificial speed bursts when UI work delays message processing. Message timestamps have millisecond resolution; equal-time input is counted without inventing extra duration.

**No text, clipboard, foreground-app names, virtual-key sequence, scan-code sequence or per-key event log is saved or sent.** Persistence is limited to daily counters, duration sums, histograms and settings. A held-key set and anonymous count timestamps for the last 10 seconds exist temporarily in RAM for repeat handling and the sliding window; neither is serialized. The app contains no network client. IME commits, paste, speech and software-injected text are not equivalent to physical keyboard input. Keyboard rollover, remote/virtual devices and provider behavior require hardware-specific verification.

## Build and verify

Requires Go 1.23+; there are no third-party Go dependencies. The included x64 resource object contains the icon and PerMonitorV2 manifest.

```powershell
go test -count=1 -v ./...
go vet ./...
$env:CGO_ENABLED='0'
$env:GOOS='windows'
$env:GOARCH='amd64'
go build -buildvcs=false -trimpath -ldflags='-H=windowsgui -s -w' -o WPM_Monitor_v1.4.1.exe .
```

Linux/macOS can test the core and cross-compile with `GOOS=windows GOARCH=amd64 CGO_ENABLED=0`. Core tests, native Windows GUI checks and physical keyboard verification are different validation levels; see [VALIDATION.md](VALIDATION.md) for the observed checks and remaining limits.

`make_resources.py` can regenerate the resource object using Python/Pillow and clang. Normal builds need neither Python nor clang. Version, EXE/ZIP checksums and source provenance are documented with the release.

## Widget

The widget displays current valid gross 10 s WPM. Before a valid sample it shows a dash; during sampling, idle or pause it retains the last valid reading and labels the state. It checks for changes every 500 ms, does not activate on click, and remains visible when the dashboard is in the tray. Drag it to reposition; right-click for dashboard, pause, hide and reset. Position, language, theme and visibility are saved. Dashboard repainting is event-driven rather than continuously redrawing an idle screen.
