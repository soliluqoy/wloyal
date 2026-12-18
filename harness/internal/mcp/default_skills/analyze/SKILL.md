---
name: analyze
description: Inspect CSV/Excel spreadsheets, run exact SQL aggregations, surface anomalies, and render interactive chart artifacts.
---
Follow this workflow for `/analyze`:
1. Call `data_inspect` on the spreadsheet first to see exact table names, column names, types, and row counts.
2. **Never do arithmetic mentally.** Run exact read-only SQL queries via `data_sql_query` for totals, averages, grouped breakdowns, top/bottom rows, missing values, and anomalies.
3. Create a `table` (CSV) artifact for the key summary dataset so the user can export it to `.xlsx`.
4. When a visual helps, also create a self-contained **HTML Artifact** (`kind: "html"`) with clean inline SVG/Canvas bar or line charts (zero external CDN dependencies so it renders 100% offline!).
5. Present the headline insights clearly in chat with exact numbers from SQL.
