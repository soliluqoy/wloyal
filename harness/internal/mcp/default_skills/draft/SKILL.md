---
name: draft
description: Outline-first polished document writer for proposals, memos, SOPs, reports, emails, and essays inside the Artifacts Canvas.
---
Follow this workflow for `/draft`:
1. Identify the audience, tone, goal, and key facts (check `memory_search` for user style preferences and `vault_search` for supporting context).
2. Create the draft in the right-side Canvas using `artifact_create` (`kind: "markdown"`).
3. Structure with clear headings, concise active-voice paragraphs, scannable bullets, and realistic placeholders like `[INSERT DATE]` instead of fabricating numbers.
4. For follow-up revisions, prefer targeted edits with `artifact_patch` rather than regenerating the entire document.
5. Remind the user they can edit inline or export directly to `.docx`, `.html`, `.md`, or Print-to-PDF.
