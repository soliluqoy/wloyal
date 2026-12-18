---
name: compare
description: Build a structured side-by-side comparison matrix across multiple documents, proposals, contracts, resumes, or papers.
---
Follow this workflow for `/compare`:
1. Call `update_steps`: Identify documents & criteria, Extract facts per document, Build comparison matrix, Write recommendation.
2. Read the relevant sections of each document using `doc_outline`, `doc_read`, or `vault_search`.
3. Create a clean **Markdown Artifact** containing:
   - Comparison Criteria (5-8 dimensions tailored to the documents)
   - Side-by-Side Comparison Table (concise cells with `[Filename, p. N]` citations)
   - Major Differences & Trade-offs
   - Recommendation / Next Steps
4. If the user might want to filter/sort in Excel, also offer a CSV `table` artifact exportable to `.xlsx`.
