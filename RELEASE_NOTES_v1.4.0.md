# WPM Monitor v1.4.0

## 繁體中文

- 分開呈現日常原始／估算淨 WPM、IKI 節奏估算與完整 10 秒即時速度。
- 修正每段首鍵造成的分子偏差，設置最少時間與按鍵門檻，維持不計尾端閒置。
- 峰值改為每個事件更新的滑動 10 秒視窗；中位數、P90 及分布清楚標記為不重疊 10 秒樣本。
- Enter 納入輸入鍵，分別辨識長按文字、一般／重複退格、多鍵盤與延伸鍵；刪除量未知的編輯不猜字數。「退格／100鍵」取代易誤解的估算準確率。
- 新舊指標分開保存及檢視，保留原始舊資料與快照；CSV 提供算法標籤、分子、時間與樣本基準。
- 保留四頁介面、雙語、深淺色、高 DPI、系統匣、趨勢拖曳、時分秒與置頂小工具。
- 程式只保存每日聚合數據，不保存輸入文字或逐鍵序列。

升級：先從系統匣結束舊版。新資料位於 `%LOCALAPPDATA%\WPM Monitor 1.4`，舊版資料不合併重算。EXE 未數位簽章。詳細驗證範圍請見 VALIDATION.md。

## English

- Separates everyday gross/estimated net WPM, IKI rhythm estimation and complete 10-second live speed.
- Removes first-key numerator inflation, rejects insufficient display samples and retains confirmed-interval timing without an idle tail.
- Replaces block peaks with event-updated sliding 10-second windows; median/P90/distribution explicitly use non-overlapping complete 10-second blocks.
- Includes Enter; distinguishes physical keys, held-text repeats, normal/repeated Backspace, multiple devices and extended keys. Unknown edit sizes are not guessed. Backspaces per 100 input keys replaces the misleading accuracy label.
- Keeps legacy and new metrics separate, with an unchanged original file and byte-preserving snapshot. CSV exposes metric version, numerators, seconds and sample support.
- Retains the four-page bilingual light/dark DPI-aware dashboard, system tray, draggable trends, HH:MM:SS durations and topmost non-activating widget.
- Persists only daily aggregates, never input text or a keystroke sequence.

Exit the old version through its tray before upgrading. New data is under `%LOCALAPPDATA%\WPM Monitor 1.4`. Legacy metrics are retained separately. Unsigned EXE. See VALIDATION.md for observed validation and limits.
