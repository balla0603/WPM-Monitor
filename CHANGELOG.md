# Changelog｜版本紀錄

## v1.4.1 — 2026-12-01


v1.4.0 is retained unchanged. This patch is the recommended download.

## 繁體中文

- 修正首個完整10秒結束點落在兩次按鍵之間時，滑動峰值可能偏低的邊界問題。
- 新增邊界回歸測試，並擴充獨立比對測試，現在共30項自動測試。
- 關閉編譯時的 Git 版本戳，讓原始碼 ZIP、本機及 GitHub 建置可產生相同 EXE。
- 保留 v1.4.0 的日常原始／估算淨 WPM、IKI 節奏估算、四頁雙語介面、系統匣與置頂小工具。
- 自動匯入本機 v1.2／v1.3、v1.1、Portable v2 及 v1.0 CSV；來源分開標記，重疊日期不重複相加，原始檔保留。

新資料仍使用 `%LOCALAPPDATA%\WPM Monitor 1.4`，與 v1.4.0 相容。先從系統匣結束舊版再啟動新版。程式只保存聚合數據；未數位簽章。依使用者要求，未完成桌面介面／實體鍵盤驗收；詳見 VALIDATION.md。

## English

- Fixes a low sliding-peak result when the first full 10-second window ends between two input arrivals.
- Adds a boundary regression and expands the independent oracle; 30 automated tests now pass.
- Disables Git build stamping so source ZIP, local and GitHub builds can reproduce identical EXEs.
- Retains v1.4.0 daily gross/estimated net WPM, IKI rhythm estimates, the four-page bilingual UI, tray and topmost widget.
- Imports local v1.2/v1.3, v1.1, Portable v2 and v1.0 CSV history with separate source labels. Overlapping daily cumulative records are never summed across versions, and source files remain unchanged.

Uses the same compatible `%LOCALAPPDATA%\WPM Monitor 1.4` dataset. Exit the old tray process before starting. Aggregate-only persistence; unsigned EXE. Desktop UI and physical keyboard acceptance were not completed, as requested; see VALIDATION.md.


## v1.4.0 — 2026-12-01

- 分開呈現日常原始／估算淨 WPM、IKI 節奏估算與完整 10 秒即時速度。
- 修正每段首鍵造成的分子偏差，設置最少時間與按鍵門檻，維持不計尾端閒置。
- 峰值改為每個事件更新的滑動 10 秒視窗；中位數、P90 及分布清楚標記為不重疊 10 秒樣本。
- Enter 納入輸入鍵，分別辨識長按文字、一般／重複退格、多鍵盤與延伸鍵；刪除量未知的編輯不猜字數。「退格／100鍵」取代易誤解的估算準確率。
- 新舊指標分開保存及檢視，保留原始舊資料與快照；CSV 提供算法標籤、分子、時間與樣本基準。
- 保留四頁介面、雙語、深淺色、高 DPI、系統匣、趨勢拖曳、時分秒與置頂小工具。
- 程式只保存每日聚合數據，不保存輸入文字或逐鍵序列。

升級：先從系統匣結束舊版。新資料位於 `%LOCALAPPDATA%\WPM Monitor 1.4`，舊版資料不合併重算。EXE 未數位簽章。詳細驗證範圍請見 VALIDATION.md。

### English

- Separates everyday gross/estimated net WPM, IKI rhythm estimation and complete 10-second live speed.
- Removes first-key numerator inflation, rejects insufficient display samples and retains confirmed-interval timing without an idle tail.
- Replaces block peaks with event-updated sliding 10-second windows; median/P90/distribution explicitly use non-overlapping complete 10-second blocks.
- Includes Enter; distinguishes physical keys, held-text repeats, normal/repeated Backspace, multiple devices and extended keys. Unknown edit sizes are not guessed. Backspaces per 100 input keys replaces the misleading accuracy label.
- Keeps legacy and new metrics separate, with an unchanged original file and byte-preserving snapshot. CSV exposes metric version, numerators, seconds and sample support.
- Retains the four-page bilingual light/dark DPI-aware dashboard, system tray, draggable trends, HH:MM:SS durations and topmost non-activating widget.
- Persists only daily aggregates, never input text or a keystroke sequence.

Exit the old version through its tray before upgrading. New data is under `%LOCALAPPDATA%\WPM Monitor 1.4`. Legacy metrics are retained separately. Unsigned EXE. See VALIDATION.md for observed validation and limits.



## Unreleased｜待發布 v1.1.0

- Redesigned dashboard and Traditional Chinese / English switching.
- 全新儀表板及繁體中文／English 切換。

[Release notes｜版本說明](docs/releases/v1.1.0.md)

## v1.0.0

- Real-time gross and net WPM, KPM and correction statistics.
- Median, P90, sustained peak speed and historical trends.
- System tray controls, CSV export, high-DPI support and light/dark themes.

- 即時原始與淨 WPM、KPM 及修正統計。
- 中位數、P90、持續峰值與歷史趨勢。
- 系統匣操作、CSV 匯出、高 DPI 顯示與深淺色主題。

[Download｜下載 v1.0.0](https://github.com/balla0603/WPM-Monitor/releases/tag/v1.0.0)
