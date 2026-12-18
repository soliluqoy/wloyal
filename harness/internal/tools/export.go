package tools

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/xuri/excelize/v2"
)

func sanitizeFilename(name string) string {
	re := regexp.MustCompile(`[^a-zA-Z0-9._ -]+`)
	s := strings.TrimSpace(re.ReplaceAllString(name, "-"))
	s = strings.Trim(s, ".- ")
	if s == "" {
		return "document"
	}
	if len(s) > 80 {
		s = s[:80]
	}
	return s
}

func xmlEscape(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// BuildDOCX converts Markdown-formatted text into a real OpenXML .docx binary (Word / LibreOffice compatible).
func BuildDOCX(title, markdown string) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	writeFile := func(name, content string) error {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = w.Write([]byte(content))
		return err
	}

	contentTypes := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>
  <Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/>
</Types>`

	rels := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>
</Relationships>`

	docRels := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>
</Relationships>`

	styles := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:style w:type="paragraph" w:default="1" w:styleId="Normal">
    <w:name w:val="Normal"/>
    <w:rPr><w:rFonts w:ascii="Calibri" w:hAnsi="Calibri"/><w:sz w:val="22"/><w:color w:val="1F2937"/></w:rPr>
    <w:pPr><w:spacing w:after="140" w:line="276" w:lineRule="auto"/></w:pPr>
  </w:style>
  <w:style w:type="paragraph" w:styleId="Heading1">
    <w:name w:val="heading 1"/><w:basedOn w:val="Normal"/>
    <w:rPr><w:b/><w:sz w:val="36"/><w:color w:val="0F172A"/></w:rPr>
    <w:pPr><w:spacing w:before="280" w:after="120"/></w:pPr>
  </w:style>
  <w:style w:type="paragraph" w:styleId="Heading2">
    <w:name w:val="heading 2"/><w:basedOn w:val="Normal"/>
    <w:rPr><w:b/><w:sz w:val="28"/><w:color w:val="1E293B"/></w:rPr>
    <w:pPr><w:spacing w:before="220" w:after="80"/></w:pPr>
  </w:style>
  <w:style w:type="paragraph" w:styleId="Heading3">
    <w:name w:val="heading 3"/><w:basedOn w:val="Normal"/>
    <w:rPr><w:b/><w:sz w:val="24"/><w:color w:val="334155"/></w:rPr>
    <w:pPr><w:spacing w:before="160" w:after="60"/></w:pPr>
  </w:style>
</w:styles>`

	var body strings.Builder
	boldRe := regexp.MustCompile(`\*\*([^*]+)\*\*`)
	italicRe := regexp.MustCompile(`\*([^*]+)\*`)
	renderRuns := func(line string) string {
		// Split by **bold** tokens simply and safely.
		var out strings.Builder
		locs := boldRe.FindAllStringSubmatchIndex(line, -1)
		pos := 0
		writePlain := func(seg string) {
			// Strip simple inline italic markers while marking italic runs if isolated.
			il := italicRe.FindAllStringSubmatchIndex(seg, -1)
			ip := 0
			for _, m := range il {
				if m[0] > ip {
					out.WriteString(`<w:r><w:t xml:space="preserve">` + xmlEscape(seg[ip:m[0]]) + `</w:t></w:r>`)
				}
				out.WriteString(`<w:r><w:rPr><w:i/></w:rPr><w:t xml:space="preserve">` + xmlEscape(seg[m[2]:m[3]]) + `</w:t></w:r>`)
				ip = m[1]
			}
			if ip < len(seg) {
				out.WriteString(`<w:r><w:t xml:space="preserve">` + xmlEscape(seg[ip:]) + `</w:t></w:r>`)
			}
		}
		for _, m := range locs {
			if m[0] > pos {
				writePlain(line[pos:m[0]])
			}
			out.WriteString(`<w:r><w:rPr><w:b/></w:rPr><w:t xml:space="preserve">` + xmlEscape(line[m[2]:m[3]]) + `</w:t></w:r>`)
			pos = m[1]
		}
		if pos < len(line) {
			writePlain(line[pos:])
		}
		return out.String()
	}

	if strings.TrimSpace(title) != "" && !strings.HasPrefix(strings.TrimSpace(markdown), "# ") {
		body.WriteString(`<w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr>` + renderRuns(title) + `</w:p>`)
	}

	lines := strings.Split(strings.ReplaceAll(markdown, "\r\n", "\n"), "\n")
	for _, raw := range lines {
		ln := strings.TrimSpace(raw)
		if ln == "" {
			continue
		}
		switch {
		case strings.HasPrefix(ln, "### "):
			body.WriteString(`<w:p><w:pPr><w:pStyle w:val="Heading3"/></w:pPr>` + renderRuns(strings.TrimPrefix(ln, "### ")) + `</w:p>`)
		case strings.HasPrefix(ln, "## "):
			body.WriteString(`<w:p><w:pPr><w:pStyle w:val="Heading2"/></w:pPr>` + renderRuns(strings.TrimPrefix(ln, "## ")) + `</w:p>`)
		case strings.HasPrefix(ln, "# "):
			body.WriteString(`<w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr>` + renderRuns(strings.TrimPrefix(ln, "# ")) + `</w:p>`)
		case strings.HasPrefix(ln, "- ") || strings.HasPrefix(ln, "* "):
			body.WriteString(`<w:p><w:pPr><w:ind w:left="420" w:hanging="200"/></w:pPr><w:r><w:t xml:space="preserve">• </w:t></w:r>` + renderRuns(ln[2:]) + `</w:p>`)
		case strings.HasPrefix(ln, "> "):
			body.WriteString(`<w:p><w:pPr><w:ind w:left="480"/><w:pBdr><w:left w:val="single" w:sz="12" w:space="12" w:color="6366F1"/></w:pBdr></w:pPr>` + renderRuns(ln[2:]) + `</w:p>`)
		case strings.HasPrefix(ln, "|") && strings.HasSuffix(ln, "|"):
			// Skip markdown separator row |---|---|
			if strings.Contains(ln, "---") {
				continue
			}
			cells := strings.Split(strings.Trim(ln, "|"), "|")
			for i := range cells {
				cells[i] = strings.TrimSpace(cells[i])
			}
			body.WriteString(`<w:p><w:r><w:rPr><w:rFonts w:ascii="Consolas" w:hAnsi="Consolas"/><w:sz w:val="19"/></w:rPr><w:t xml:space="preserve">` + xmlEscape(strings.Join(cells, "  |  ")) + `</w:t></w:r></w:p>`)
		default:
			body.WriteString(`<w:p>` + renderRuns(ln) + `</w:p>`)
		}
	}

	documentXML := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>` + body.String() + `<w:sectPr><w:pgSz w:w="12240" w:h="15840"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440"/></w:sectPr></w:body>
</w:document>`

	for name, content := range map[string]string{
		"[Content_Types].xml":          contentTypes,
		"_rels/.rels":                  rels,
		"word/_rels/document.xml.rels": docRels,
		"word/styles.xml":              styles,
		"word/document.xml":            documentXML,
	} {
		if err := writeFile(name, content); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// BuildXLSX converts CSV or Markdown-table text into a styled .xlsx workbook.
func BuildXLSX(sheetName, content string) ([]byte, error) {
	if strings.TrimSpace(sheetName) == "" {
		sheetName = "Data"
	}
	if len(sheetName) > 31 {
		sheetName = sheetName[:31]
	}
	sheetName = regexp.MustCompile(`[\\/*?:\[\]]`).ReplaceAllString(sheetName, "-")

	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	idx, err := f.NewSheet(sheetName)
	if err != nil {
		return nil, err
	}
	f.SetActiveSheet(idx)
	if sheetName != "Sheet1" {
		_ = f.DeleteSheet("Sheet1")
	}

	var rows [][]string
	trim := strings.TrimSpace(content)
	if strings.HasPrefix(trim, "|") {
		for _, ln := range strings.Split(strings.ReplaceAll(trim, "\r\n", "\n"), "\n") {
			ln = strings.TrimSpace(ln)
			if !strings.HasPrefix(ln, "|") || strings.Contains(ln, "---") {
				continue
			}
			parts := strings.Split(strings.Trim(ln, "|"), "|")
			for i := range parts {
				parts[i] = strings.TrimSpace(parts[i])
			}
			rows = append(rows, parts)
		}
	} else {
		cr := csv.NewReader(strings.NewReader(trim))
		cr.FieldsPerRecord = -1
		rows, _ = cr.ReadAll()
	}

	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"1E293B"}, Pattern: 1},
	})
	for rIdx, row := range rows {
		for cIdx, val := range row {
			cell, err := excelize.CoordinatesToCellName(cIdx+1, rIdx+1)
			if err != nil {
				continue
			}
			_ = f.SetCellValue(sheetName, cell, val)
			if rIdx == 0 {
				_ = f.SetCellStyle(sheetName, cell, cell, headerStyle)
			}
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func RegisterArtifactTools(r *Registry) {
	r.Register(Tool{
		Name:        "artifact_create",
		Plugin:      "core",
		Description: "Create a rich Artifact in the right-side Solusi Canvas. Use for reports/documents (markdown), datasets (table in CSV format), interactive charts/dashboards (html), or diagrams (mermaid). Users can preview, edit, version, and export artifacts to DOCX/XLSX/HTML/MD.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"title":   map[string]any{"type": "string", "description": "Short descriptive title."},
				"kind":    map[string]any{"type": "string", "enum": []string{"markdown", "table", "html", "mermaid"}, "description": "Artifact format."},
				"content": map[string]any{"type": "string", "description": "Full content of the artifact."},
				"summary": map[string]any{"type": "string", "description": "Optional brief version note."},
			},
			"required": []string{"title", "kind", "content"},
		},
		Run: func(ctx context.Context, ec *ExecContext, args json.RawMessage) (string, error) {
			var in struct {
				Title   string `json:"title"`
				Kind    string `json:"kind"`
				Content string `json:"content"`
				Summary string `json:"summary"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", err
			}
			if in.Summary == "" {
				in.Summary = "Initial version"
			}
			a, err := ec.Store.CreateArtifact(ec.ThreadID, ec.WorkspaceID, in.Title, in.Kind, in.Content, in.Summary)
			if err != nil {
				return "", err
			}
			if ec.EmitEvent != nil {
				ec.EmitEvent("artifact", a)
			}
			return fmt.Sprintf("Created artifact %q (id=%s, kind=%s, v%d).", a.Title, a.ID, a.Kind, a.Version), nil
		},
	})

	r.Register(Tool{
		Name:        "artifact_update",
		Plugin:      "core",
		Description: "Replace the full content of an existing Artifact (creates a new version).",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"id":      map[string]any{"type": "string", "description": "Artifact ID."},
				"title":   map[string]any{"type": "string", "description": "Optional new title."},
				"content": map[string]any{"type": "string", "description": "Updated full content."},
				"summary": map[string]any{"type": "string", "description": "Brief description of what changed."},
			},
			"required": []string{"id", "content"},
		},
		Run: func(ctx context.Context, ec *ExecContext, args json.RawMessage) (string, error) {
			var in struct {
				ID      string `json:"id"`
				Title   string `json:"title"`
				Content string `json:"content"`
				Summary string `json:"summary"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", err
			}
			a, err := ec.Store.UpdateArtifact(in.ID, in.Title, in.Content, in.Summary)
			if err != nil {
				return "", err
			}
			if ec.EmitEvent != nil {
				ec.EmitEvent("artifact", a)
			}
			return fmt.Sprintf("Updated artifact %q (id=%s) to v%d.", a.Title, a.ID, a.Version), nil
		},
	})

	r.Register(Tool{
		Name:        "artifact_patch",
		Plugin:      "core",
		Description: "Make a targeted text replacement inside an existing Artifact without regenerating the whole document (creates a new version).",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"id":          map[string]any{"type": "string", "description": "Artifact ID."},
				"target":      map[string]any{"type": "string", "description": "Exact existing snippet to replace."},
				"replacement": map[string]any{"type": "string", "description": "Replacement text."},
				"summary":     map[string]any{"type": "string", "description": "Brief edit summary."},
			},
			"required": []string{"id", "target", "replacement"},
		},
		Run: func(ctx context.Context, ec *ExecContext, args json.RawMessage) (string, error) {
			var in struct {
				ID          string `json:"id"`
				Target      string `json:"target"`
				Replacement string `json:"replacement"`
				Summary     string `json:"summary"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", err
			}
			existing, err := ec.Store.GetArtifact(in.ID)
			if err != nil {
				return "", err
			}
			if !strings.Contains(existing.Content, in.Target) {
				return "", fmt.Errorf("target snippet not found in artifact %s", in.ID)
			}
			updated := strings.Replace(existing.Content, in.Target, in.Replacement, 1)
			a, err := ec.Store.UpdateArtifact(in.ID, "", updated, in.Summary)
			if err != nil {
				return "", err
			}
			if ec.EmitEvent != nil {
				ec.EmitEvent("artifact", a)
			}
			return fmt.Sprintf("Patched artifact %q (id=%s) to v%d.", a.Title, a.ID, a.Version), nil
		},
	})

	r.Register(Tool{
		Name:        "export_office",
		Plugin:      "documents",
		Description: "Export an Artifact to a real .docx (Word) or .xlsx (Excel) file saved in Solusi's exports folder.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"artifact_id": map[string]any{"type": "string", "description": "Artifact ID to export."},
				"format":      map[string]any{"type": "string", "enum": []string{"docx", "xlsx"}, "description": "Export file format."},
			},
			"required": []string{"artifact_id", "format"},
		},
		Run: func(ctx context.Context, ec *ExecContext, args json.RawMessage) (string, error) {
			var in struct {
				ArtifactID string `json:"artifact_id"`
				Format     string `json:"format"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", err
			}
			a, err := ec.Store.GetArtifact(in.ArtifactID)
			if err != nil {
				return "", err
			}
			var data []byte
			if in.Format == "docx" {
				data, err = BuildDOCX(a.Title, a.Content)
			} else {
				data, err = BuildXLSX(a.Title, a.Content)
			}
			if err != nil {
				return "", err
			}
			fname := sanitizeFilename(a.Title) + "." + in.Format
			outPath := filepath.Join(ec.Config.ExportsDir, fname)
			if err := os.WriteFile(outPath, data, 0o644); err != nil {
				return "", err
			}
			return fmt.Sprintf("Exported %s (%d bytes) to %s (download via /api/artifacts/%s/export?format=%s).", fname, len(data), outPath, a.ID, in.Format), nil
		},
	})
}
