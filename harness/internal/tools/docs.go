package tools

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/dslipak/pdf"
	"github.com/xuri/excelize/v2"
	"golang.org/x/net/html"
)

// DocPage represents a single logical page/sheet/slide/section of a document.
type DocPage struct {
	Number  int    `json:"number"`
	Heading string `json:"heading"`
	Text    string `json:"text"`
}

// SupportedDocExts lists document formats supported natively without MS Office/Python.
var SupportedDocExts = map[string]bool{
	".pdf":  true,
	".docx": true,
	".xlsx": true,
	".pptx": true,
	".csv":  true,
	".tsv":  true,
	".epub": true,
	".html": true,
	".htm":  true,
	".md":   true,
	".txt":  true,
	".json": true,
	".xml":  true,
	".log":  true,
}

// ExtractDocumentPages reads a local document into indexed pages/sheets/slides.
func ExtractDocumentPages(path string) ([]DocPage, error) {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".pdf":
		return extractPDF(path)
	case ".docx":
		return extractDOCX(path)
	case ".xlsx":
		return extractXLSX(path)
	case ".pptx":
		return extractPPTX(path)
	case ".csv", ".tsv":
		return extractCSV(path, ext == ".tsv")
	case ".epub":
		return extractEPUB(path)
	case ".html", ".htm":
		return extractHTMLFile(path)
	default:
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		return splitMarkdownOrText(string(b)), nil
	}
}

func extractPDF(path string) ([]DocPage, error) {
	r, err := pdf.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open pdf: %w", err)
	}
	total := r.NumPage()
	pages := make([]DocPage, 0, total)
	for i := 1; i <= total; i++ {
		p := r.Page(i)
		if p.V.IsNull() {
			continue
		}
		txt, err := p.GetPlainText(nil)
		if err != nil {
			txt = ""
		}
		txt = cleanWhitespace(txt)
		pages = append(pages, DocPage{
			Number:  i,
			Heading: fmt.Sprintf("Page %d", i),
			Text:    txt,
		})
	}
	if len(pages) == 0 {
		pages = append(pages, DocPage{Number: 1, Heading: "Page 1", Text: "(No extractable text found in PDF.)"})
	}
	return pages, nil
}

func extractDOCX(path string) ([]DocPage, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("open docx: %w", err)
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			text := extractWordXML(rc)
			return splitMarkdownOrText(text), nil
		}
	}
	return nil, fmt.Errorf("word/document.xml not found in docx")
}

func extractWordXML(r io.Reader) string {
	dec := xml.NewDecoder(r)
	var sb strings.Builder
	inP := false
	isHeading := false
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "p":
				inP = true
				isHeading = false
			case "pStyle":
				for _, a := range t.Attr {
					if a.Name.Local == "val" && strings.HasPrefix(strings.ToLower(a.Value), "heading") {
						isHeading = true
						sb.WriteString("## ")
					}
				}
			case "tab":
				sb.WriteString("\t")
			case "br":
				sb.WriteString("\n")
			}
		case xml.CharData:
			if inP {
				sb.Write(t)
			}
		case xml.EndElement:
			if t.Name.Local == "p" && inP {
				sb.WriteString("\n")
				if isHeading {
					sb.WriteString("\n")
				}
				inP = false
			}
		}
	}
	return strings.TrimSpace(sb.String())
}

func extractXLSX(path string) ([]DocPage, error) {
	f, err := excelize.OpenFile(path)
	if err != nil {
		return nil, fmt.Errorf("open xlsx: %w", err)
	}
	defer func() { _ = f.Close() }()
	sheets := f.GetSheetList()
	pages := make([]DocPage, 0, len(sheets))
	for i, name := range sheets {
		rows, err := f.GetRows(name)
		if err != nil {
			continue
		}
		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("Sheet: %s (%d rows)\n\n", name, len(rows)))
		maxRows := len(rows)
		if maxRows > 300 {
			maxRows = 300
		}
		for rIdx := 0; rIdx < maxRows; rIdx++ {
			sb.WriteString(strings.Join(rows[rIdx], "\t"))
			sb.WriteString("\n")
		}
		if len(rows) > maxRows {
			sb.WriteString(fmt.Sprintf("\n...(%d more rows; use data_sql_query to analyze full sheet)\n", len(rows)-maxRows))
		}
		pages = append(pages, DocPage{Number: i + 1, Heading: name, Text: sb.String()})
	}
	return pages, nil
}

func extractPPTX(path string) ([]DocPage, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("open pptx: %w", err)
	}
	defer zr.Close()
	var slides []*zip.File
	for _, f := range zr.File {
		if strings.HasPrefix(f.Name, "ppt/slides/slide") && strings.HasSuffix(f.Name, ".xml") {
			slides = append(slides, f)
		}
	}
	sort.Slice(slides, func(i, j int) bool { return slides[i].Name < slides[j].Name })
	pages := make([]DocPage, 0, len(slides))
	for i, sf := range slides {
		rc, err := sf.Open()
		if err != nil {
			continue
		}
		dec := xml.NewDecoder(rc)
		var parts []string
		inT := false
		for {
			tok, err := dec.Token()
			if err != nil {
				break
			}
			switch t := tok.(type) {
			case xml.StartElement:
				if t.Name.Local == "t" {
					inT = true
				}
			case xml.CharData:
				if inT {
					s := strings.TrimSpace(string(t))
					if s != "" {
						parts = append(parts, s)
					}
				}
			case xml.EndElement:
				if t.Name.Local == "t" {
					inT = false
				}
			}
		}
		_ = rc.Close()
		pages = append(pages, DocPage{
			Number:  i + 1,
			Heading: fmt.Sprintf("Slide %d", i+1),
			Text:    strings.Join(parts, "\n"),
		})
	}
	return pages, nil
}

func extractCSV(path string, tsv bool) ([]DocPage, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	cr := csv.NewReader(f)
	if tsv {
		cr.Comma = '\t'
	}
	cr.FieldsPerRecord = -1
	rows, err := cr.ReadAll()
	if err != nil {
		return nil, err
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Table (%d rows)\n\n", len(rows)))
	maxRows := len(rows)
	if maxRows > 300 {
		maxRows = 300
	}
	for i := 0; i < maxRows; i++ {
		sb.WriteString(strings.Join(rows[i], "\t"))
		sb.WriteString("\n")
	}
	if len(rows) > maxRows {
		sb.WriteString(fmt.Sprintf("\n...(%d more rows; use data_sql_query to analyze full file)\n", len(rows)-maxRows))
	}
	return []DocPage{{Number: 1, Heading: filepath.Base(path), Text: sb.String()}}, nil
}

func extractEPUB(path string) ([]DocPage, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	var docs []*zip.File
	for _, f := range zr.File {
		ext := strings.ToLower(filepath.Ext(f.Name))
		if ext == ".xhtml" || ext == ".html" || ext == ".htm" {
			docs = append(docs, f)
		}
	}
	sort.Slice(docs, func(i, j int) bool { return docs[i].Name < docs[j].Name })
	pages := make([]DocPage, 0, len(docs))
	for i, df := range docs {
		rc, err := df.Open()
		if err != nil {
			continue
		}
		txt := HTMLToReadableText(rc)
		_ = rc.Close()
		if strings.TrimSpace(txt) == "" {
			continue
		}
		pages = append(pages, DocPage{
			Number:  i + 1,
			Heading: filepath.Base(df.Name),
			Text:    txt,
		})
	}
	return pages, nil
}

func extractHTMLFile(path string) ([]DocPage, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return splitMarkdownOrText(HTMLToReadableText(bytes.NewReader(b))), nil
}

// HTMLToReadableText converts HTML into clean readable Markdown-like plain text.
func HTMLToReadableText(r io.Reader) string {
	doc, err := html.Parse(r)
	if err != nil {
		return ""
	}
	var sb strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch strings.ToLower(n.Data) {
			case "script", "style", "noscript", "svg", "nav", "footer", "header", "aside":
				return
			case "h1":
				sb.WriteString("\n# ")
			case "h2":
				sb.WriteString("\n## ")
			case "h3":
				sb.WriteString("\n### ")
			case "p", "div", "section", "article", "tr":
				sb.WriteString("\n")
			case "br":
				sb.WriteString("\n")
			case "li":
				sb.WriteString("\n- ")
			}
		} else if n.Type == html.TextNode {
			s := strings.TrimSpace(n.Data)
			if s != "" {
				sb.WriteString(s)
				sb.WriteString(" ")
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
		if n.Type == html.ElementNode {
			switch strings.ToLower(n.Data) {
			case "h1", "h2", "h3", "p", "tr":
				sb.WriteString("\n")
			}
		}
	}
	walk(doc)
	return cleanWhitespace(sb.String())
}

func splitMarkdownOrText(text string) []DocPage {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(text, "\n")
	var pages []DocPage
	curHeading := "Section 1"
	var cur []string
	flush := func() {
		body := strings.TrimSpace(strings.Join(cur, "\n"))
		if body == "" {
			return
		}
		pages = append(pages, DocPage{
			Number:  len(pages) + 1,
			Heading: curHeading,
			Text:    body,
		})
		cur = nil
	}
	charCount := 0
	for _, ln := range lines {
		trim := strings.TrimSpace(ln)
		if (strings.HasPrefix(trim, "# ") || strings.HasPrefix(trim, "## ")) && charCount > 400 {
			flush()
			curHeading = strings.TrimLeft(trim, "# ")
			charCount = 0
		}
		cur = append(cur, ln)
		charCount += len(ln) + 1
		if charCount >= 4500 {
			flush()
			curHeading = fmt.Sprintf("Section %d", len(pages)+1)
			charCount = 0
		}
	}
	flush()
	if len(pages) == 0 {
		pages = append(pages, DocPage{Number: 1, Heading: "Page 1", Text: strings.TrimSpace(text)})
	}
	return pages
}

func cleanWhitespace(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	var out []string
	blanks := 0
	for _, ln := range lines {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			blanks++
			if blanks <= 1 {
				out = append(out, "")
			}
			continue
		}
		blanks = 0
		out = append(out, ln)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// ResolveReadablePath locates a file by absolute path, workspace folder, uploads dir, or vault doc name.
func ResolveReadablePath(ec *ExecContext, input string) (string, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", fmt.Errorf("empty file path")
	}
	candidates := []string{}
	if filepath.IsAbs(input) {
		candidates = append(candidates, filepath.Clean(input))
	} else {
		if ec.WorkspaceFolder != "" {
			candidates = append(candidates, filepath.Join(ec.WorkspaceFolder, input))
		}
		candidates = append(candidates, filepath.Join(ec.Config.UploadsDir, ec.WorkspaceID, input))
		candidates = append(candidates, filepath.Join(ec.Config.UploadsDir, input))
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			return c, nil
		}
	}
	// Fallback: match by basename inside vault docs.
	if docs, err := ec.Store.ListVaultDocs(ec.WorkspaceID); err == nil {
		lower := strings.ToLower(filepath.Base(input))
		for _, d := range docs {
			if strings.ToLower(d.Name) == lower || strings.ToLower(d.Path) == strings.ToLower(input) {
				if info, err := os.Stat(d.Path); err == nil && !info.IsDir() {
					return d.Path, nil
				}
			}
		}
	}
	return "", fmt.Errorf("file not found: %s", input)
}

func RegisterDocTools(r *Registry) {
	r.Register(Tool{
		Name:        "doc_outline",
		Plugin:      "documents",
		Description: "Inspect the structure (page count, sheets, slides, or headings) of a PDF, DOCX, XLSX, PPTX, CSV, EPUB, HTML, or Markdown file before reading full pages.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path": map[string]any{"type": "string", "description": "File name or path."},
			},
			"required": []string{"path"},
		},
		Run: func(ctx context.Context, ec *ExecContext, args json.RawMessage) (string, error) {
			var in struct{ Path string `json:"path"` }
			if err := json.Unmarshal(args, &in); err != nil {
				return "", err
			}
			full, err := ResolveReadablePath(ec, in.Path)
			if err != nil {
				return "", err
			}
			pages, err := ExtractDocumentPages(full)
			if err != nil {
				return "", err
			}
			var sb strings.Builder
			sb.WriteString(fmt.Sprintf("Document: %s (%d pages/sections)\n", filepath.Base(full), len(pages)))
			for _, p := range pages {
				preview := strings.ReplaceAll(p.Text, "\n", " ")
				if len(preview) > 90 {
					preview = preview[:90] + "..."
				}
				sb.WriteString(fmt.Sprintf("- [%d] %s (%d chars): %s\n", p.Number, p.Heading, len(p.Text), preview))
			}
			return truncateForMode(ec, sb.String(), 4500, 8000), nil
		},
	})

	r.Register(Tool{
		Name:        "doc_read",
		Plugin:      "documents",
		Description: "Read extracted text from specific pages/sheets/slides of a document (PDF, DOCX, XLSX, PPTX, CSV, EPUB, HTML, MD, TXT). Always prefer reading relevant page ranges for large files.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path":       map[string]any{"type": "string", "description": "File name or path."},
				"start_page": map[string]any{"type": "integer", "description": "1-based start page/section (default 1)."},
				"end_page":   map[string]any{"type": "integer", "description": "1-based end page/section (inclusive; default start_page + 2)."},
			},
			"required": []string{"path"},
		},
		Run: func(ctx context.Context, ec *ExecContext, args json.RawMessage) (string, error) {
			var in struct {
				Path      string `json:"path"`
				StartPage int    `json:"start_page"`
				EndPage   int    `json:"end_page"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", err
			}
			full, err := ResolveReadablePath(ec, in.Path)
			if err != nil {
				return "", err
			}
			pages, err := ExtractDocumentPages(full)
			if err != nil {
				return "", err
			}
			start := in.StartPage
			if start < 1 {
				start = 1
			}
			end := in.EndPage
			if end < start {
				end = start + 2
			}
			if end > len(pages) {
				end = len(pages)
			}
			var sb strings.Builder
			sb.WriteString(fmt.Sprintf("Document: %s (showing %d-%d of %d)\n", filepath.Base(full), start, end, len(pages)))
			for i := start - 1; i < end; i++ {
				p := pages[i]
				sb.WriteString(fmt.Sprintf("\n--- [%s, p. %d: %s] ---\n%s\n", filepath.Base(full), p.Number, p.Heading, p.Text))
			}
			return truncateForMode(ec, sb.String(), 6000, 14000), nil
		},
	})

	r.Register(Tool{
		Name:        "doc_search_pages",
		Plugin:      "documents",
		Description: "Search inside a single document for a keyword or phrase and return matching page numbers and snippets.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path":  map[string]any{"type": "string", "description": "File name or path."},
				"query": map[string]any{"type": "string", "description": "Keyword or phrase to search for."},
			},
			"required": []string{"path", "query"},
		},
		Run: func(ctx context.Context, ec *ExecContext, args json.RawMessage) (string, error) {
			var in struct {
				Path  string `json:"path"`
				Query string `json:"query"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", err
			}
			full, err := ResolveReadablePath(ec, in.Path)
			if err != nil {
				return "", err
			}
			pages, err := ExtractDocumentPages(full)
			if err != nil {
				return "", err
			}
			needle := strings.ToLower(strings.TrimSpace(in.Query))
			if needle == "" {
				return "", fmt.Errorf("empty query")
			}
			var sb strings.Builder
			hits := 0
			for _, p := range pages {
				lower := strings.ToLower(p.Text)
				idx := strings.Index(lower, needle)
				if idx >= 0 {
					hits++
					lo := idx - 120
					if lo < 0 {
						lo = 0
					}
					hi := idx + len(needle) + 220
					if hi > len(p.Text) {
						hi = len(p.Text)
					}
					sb.WriteString(fmt.Sprintf("- [%s, p. %d] ...%s...\n", filepath.Base(full), p.Number, strings.ReplaceAll(p.Text[lo:hi], "\n", " ")))
					if hits >= 12 {
						break
					}
				}
			}
			if hits == 0 {
				return fmt.Sprintf("No matches for %q in %s.", in.Query, filepath.Base(full)), nil
			}
			return sb.String(), nil
		},
	})
}
