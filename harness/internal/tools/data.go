package tools

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
	_ "modernc.org/sqlite"
)

var identCleanRe = regexp.MustCompile(`[^a-zA-Z0-9_]+`)

func sanitizeIdent(s, fallback string) string {
	s = strings.Trim(identCleanRe.ReplaceAllString(strings.ToLower(strings.TrimSpace(s)), "_"), "_")
	if s == "" || (s[0] >= '0' && s[0] <= '9') {
		s = fallback + "_" + s
	}
	return s
}

func loadTabularIntoSQLite(path string) (*sql.DB, []string, error) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return nil, nil, err
	}
	ext := strings.ToLower(filepath.Ext(path))
	tables := []string{}

	insertTable := func(rawName string, rows [][]string) error {
		if len(rows) == 0 {
			return nil
		}
		tname := sanitizeIdent(rawName, "data")
		header := rows[0]
		cols := make([]string, len(header))
		seen := map[string]int{}
		for i, h := range header {
			c := sanitizeIdent(h, fmt.Sprintf("col%d", i+1))
			seen[c]++
			if seen[c] > 1 {
				c = fmt.Sprintf("%s_%d", c, seen[c])
			}
			cols[i] = c
		}
		// Infer REAL vs TEXT per column from first 50 data rows.
		colTypes := make([]string, len(cols))
		for i := range cols {
			allNum := true
			seenVal := false
			for r := 1; r < len(rows) && r <= 50; r++ {
				if i >= len(rows[r]) {
					continue
				}
				v := strings.TrimSpace(strings.ReplaceAll(strings.TrimPrefix(rows[r][i], "$"), ",", ""))
				if v == "" {
					continue
				}
				seenVal = true
				if _, err := strconv.ParseFloat(v, 64); err != nil {
					allNum = false
					break
				}
			}
			if allNum && seenVal {
				colTypes[i] = "REAL"
			} else {
				colTypes[i] = "TEXT"
			}
		}
		defs := make([]string, len(cols))
		phs := make([]string, len(cols))
		for i, c := range cols {
			defs[i] = fmt.Sprintf(`"%s" %s`, c, colTypes[i])
			phs[i] = "?"
		}
		if _, err := db.Exec(fmt.Sprintf(`CREATE TABLE "%s" (%s)`, tname, strings.Join(defs, ","))); err != nil {
			return err
		}
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		stmt, err := tx.Prepare(fmt.Sprintf(`INSERT INTO "%s" VALUES (%s)`, tname, strings.Join(phs, ",")))
		if err != nil {
			_ = tx.Rollback()
			return err
		}
		for r := 1; r < len(rows); r++ {
			vals := make([]any, len(cols))
			for i := range cols {
				raw := ""
				if i < len(rows[r]) {
					raw = strings.TrimSpace(rows[r][i])
				}
				if colTypes[i] == "REAL" {
					clean := strings.ReplaceAll(strings.TrimPrefix(raw, "$"), ",", "")
					if f, err := strconv.ParseFloat(clean, 64); err == nil {
						vals[i] = f
					} else {
						vals[i] = nil
					}
				} else {
					vals[i] = raw
				}
			}
			_, _ = stmt.Exec(vals...)
		}
		_ = stmt.Close()
		if err := tx.Commit(); err != nil {
			return err
		}
		tables = append(tables, fmt.Sprintf("%s (%d rows, columns: %s)", tname, len(rows)-1, strings.Join(defs, ", ")))
		return nil
	}

	switch ext {
	case ".csv", ".tsv":
		f, err := os.Open(path)
		if err != nil {
			_ = db.Close()
			return nil, nil, err
		}
		defer f.Close()
		cr := csv.NewReader(f)
		if ext == ".tsv" {
			cr.Comma = '\t'
		}
		cr.FieldsPerRecord = -1
		rows, err := cr.ReadAll()
		if err != nil {
			_ = db.Close()
			return nil, nil, err
		}
		base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		if err := insertTable(base, rows); err != nil {
			_ = db.Close()
			return nil, nil, err
		}
	case ".xlsx":
		xf, err := excelize.OpenFile(path)
		if err != nil {
			_ = db.Close()
			return nil, nil, err
		}
		defer func() { _ = xf.Close() }()
		for _, sh := range xf.GetSheetList() {
			rows, err := xf.GetRows(sh)
			if err != nil {
				continue
			}
			if err := insertTable(sh, rows); err != nil {
				_ = db.Close()
				return nil, nil, err
			}
		}
	default:
		_ = db.Close()
		return nil, nil, fmt.Errorf("unsupported tabular format %s (use .csv, .tsv, or .xlsx)", ext)
	}
	return db, tables, nil
}

func RegisterDataTools(r *Registry) {
	r.Register(Tool{
		Name:        "data_inspect",
		Plugin:      "data",
		Description: "Inspect the tables, row counts, column names/types, and sample rows of a .csv, .tsv, or .xlsx file.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path": map[string]any{"type": "string", "description": "Spreadsheet file name or path."},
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
			db, tables, err := loadTabularIntoSQLite(full)
			if err != nil {
				return "", err
			}
			defer func() { _ = db.Close() }()
			var sb strings.Builder
			sb.WriteString(fmt.Sprintf("Spreadsheet: %s\nTables:\n", filepath.Base(full)))
			for _, t := range tables {
				sb.WriteString("- " + t + "\n")
			}
			return sb.String(), nil
		},
	})

	r.Register(Tool{
		Name:        "data_sql_query",
		Plugin:      "data",
		Description: "Run a read-only SQLite SELECT query on a .csv, .tsv, or .xlsx file for exact math, aggregations, filtering, and grouping. Always use data_inspect first to see exact table and column names.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path": map[string]any{"type": "string", "description": "Spreadsheet file name or path."},
				"sql":  map[string]any{"type": "string", "description": "Read-only SELECT SQL query (e.g. SELECT region, SUM(revenue) FROM sales GROUP BY region)."},
			},
			"required": []string{"path", "sql"},
		},
		Run: func(ctx context.Context, ec *ExecContext, args json.RawMessage) (string, error) {
			var in struct {
				Path string `json:"path"`
				SQL  string `json:"sql"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", err
			}
			upper := strings.ToUpper(strings.TrimSpace(in.SQL))
			if !strings.HasPrefix(upper, "SELECT") && !strings.HasPrefix(upper, "WITH") {
				return "", fmt.Errorf("only read-only SELECT / WITH queries are allowed")
			}
			for _, bad := range []string{"INSERT ", "UPDATE ", "DELETE ", "DROP ", "ALTER ", "ATTACH ", "PRAGMA "} {
				if strings.Contains(upper, bad) {
					return "", fmt.Errorf("disallowed SQL keyword: %s", strings.TrimSpace(bad))
				}
			}
			full, err := ResolveReadablePath(ec, in.Path)
			if err != nil {
				return "", err
			}
			db, _, err := loadTabularIntoSQLite(full)
			if err != nil {
				return "", err
			}
			defer func() { _ = db.Close() }()

			rows, err := db.QueryContext(ctx, in.SQL)
			if err != nil {
				return "", fmt.Errorf("sql error: %w", err)
			}
			defer rows.Close()
			cols, err := rows.Columns()
			if err != nil {
				return "", err
			}
			var sb strings.Builder
			sb.WriteString("| " + strings.Join(cols, " | ") + " |\n")
			sep := make([]string, len(cols))
			for i := range sep {
				sep[i] = "---"
			}
			sb.WriteString("| " + strings.Join(sep, " | ") + " |\n")
			count := 0
			for rows.Next() {
				vals := make([]any, len(cols))
				ptrs := make([]any, len(cols))
				for i := range vals {
					ptrs[i] = &vals[i]
				}
				if err := rows.Scan(ptrs...); err != nil {
					return "", err
				}
				cells := make([]string, len(cols))
				for i, v := range vals {
					if v == nil {
						cells[i] = ""
					} else {
						cells[i] = fmt.Sprintf("%v", v)
					}
				}
				sb.WriteString("| " + strings.Join(cells, " | ") + " |\n")
				count++
				if count >= 200 {
					sb.WriteString("\n...(truncated at 200 rows; add LIMIT/GROUP BY for larger results)\n")
					break
				}
			}
			if count == 0 {
				return "Query returned 0 rows.", nil
			}
			return truncateForMode(ec, sb.String(), 6000, 12000), nil
		},
	})
}
