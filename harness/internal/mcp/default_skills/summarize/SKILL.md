---
name: summarize
description: Executive brief, key takeaways, risks, and action items with exact page citations across one or more documents.
---
Follow this workflow for `/summarize`:
1. Inspect each target document's structure with `doc_outline` first.
2. Read the core sections via `doc_read` (for very long docs, read intro, conclusion, and use `doc_search_pages` / `vault_search` for key sections).
3. Produce a crisp **Markdown Artifact** (or direct chat summary for short 1-page memos) containing:
   - **TL;DR** (3-4 sentences)
   - **Key Points & Findings** (each citing `[Filename, p. N]`)
   - **Decisions, Risks & Open Questions**
   - **Action Items** (Owner / Action / Deadline if mentioned)
4. Keep claims strictly grounded in the source documents; explicitly note anything omitted or ambiguous.
