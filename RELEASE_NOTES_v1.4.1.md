# WPM Monitor v1.4.1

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
