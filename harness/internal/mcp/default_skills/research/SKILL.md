---
name: research
description: Multi-step cited research report combining Knowledge Vault documents, web search, and academic papers.
---
Follow this workflow for `/research`:
1. Call `update_steps` with 4 clear steps: Scope questions, Gather local & web sources, Cross-check key claims, Write cited report artifact.
2. Check local documents first with `vault_search` (if relevant).
3. If online, run targeted `web_search` and/or `academic_search` (arxiv, wikipedia, crossref) queries covering 2-3 distinct angles. Call `web_read_page` on the 2-4 most authoritative sources.
4. Synthesize findings into a structured **Markdown Artifact** via `artifact_create` (`kind: "markdown"`), including:
   - Executive Summary
   - Key Findings (with inline citations like `[Filename, p. N]` or `[Source Title](URL)`)
   - Data / Evidence Comparison Table (when helpful)
   - Caveats, Gaps & Conflicting Evidence
   - References list
5. Mark all steps `done` and give a concise executive takeaway in chat pointing to the artifact (never repeat the full report in chat).
