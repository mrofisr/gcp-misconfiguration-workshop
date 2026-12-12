package portal

import (
	"encoding/csv"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"app/internal/storage"
)

// Kind is the type badge shown next to a file name. Class picks the colour.
type Kind struct {
	Label string
	Class string
}

// kindByExt maps a lower-case extension (without the dot) to its badge.
// static/app.js keeps the same table in its KINDS literal for the upload drop
// zone; TestKindTablesMatch keeps the two in step.
var kindByExt = map[string]Kind{
	"csv":  {"CSV", "sheet"},
	"tsv":  {"TSV", "sheet"},
	"xls":  {"XLSX", "sheet"},
	"xlsx": {"XLSX", "sheet"},
	"doc":  {"DOC", "doc"},
	"docx": {"DOC", "doc"},
	"pdf":  {"PDF", "pdf"},
	"ppt":  {"PPT", "slides"},
	"pptx": {"PPT", "slides"},
	"png":  {"PNG", "img"},
	"jpg":  {"JPG", "img"},
	"jpeg": {"JPG", "img"},
	"gif":  {"GIF", "img"},
	"webp": {"WEBP", "img"},
	"svg":  {"SVG", "img"},
	"json": {"JSON", "data"},
	"yaml": {"YAML", "data"},
	"yml":  {"YAML", "data"},
	"xml":  {"XML", "data"},
	"txt":  {"TXT", "text"},
	"md":   {"MD", "doc"},
	"zip":  {"ZIP", "zip"},
	"gz":   {"ZIP", "zip"},
	"tgz":  {"ZIP", "zip"},
	"tar":  {"ZIP", "zip"},
}

var binaryKind = Kind{"BIN", "bin"}

// kindOf picks a badge from the extension first, then the content type.
func kindOf(name, contentType string) Kind {
	ext := strings.ToLower(strings.TrimPrefix(path.Ext(name), "."))
	if kind, ok := kindByExt[ext]; ok {
		return kind
	}
	contentType = strings.ToLower(contentType)
	switch {
	case strings.HasPrefix(contentType, "text/csv"):
		return kindByExt["csv"]
	case strings.HasPrefix(contentType, "text/"):
		return kindByExt["txt"]
	case strings.HasPrefix(contentType, "image/"):
		return Kind{"IMG", "img"}
	case strings.Contains(contentType, "json"):
		return kindByExt["json"]
	case strings.Contains(contentType, "xml"), strings.Contains(contentType, "yaml"):
		return Kind{"DATA", "data"}
	}
	return binaryKind
}

// ago renders t relative to now: "just now", "5 min ago", "3 h ago",
// "2 days ago", or the date beyond 30 days.
func ago(t, now time.Time) string {
	if t.IsZero() {
		return "unknown"
	}
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d/time.Minute))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d h ago", int(d/time.Hour))
	case d < 30*24*time.Hour:
		days := int(d / (24 * time.Hour))
		if days == 1 {
			return "1 day ago"
		}
		return fmt.Sprintf("%d days ago", days)
	}
	return t.UTC().Format("2006-01-02")
}

// initials returns up to two upper-case letters for an avatar.
func initials(name string) string {
	words := strings.Fields(name)
	var runes []rune
	switch {
	case len(words) >= 2:
		for _, word := range words[:2] {
			r, _ := utf8.DecodeRuneInString(word)
			runes = append(runes, r)
		}
	case len(words) == 1:
		for _, r := range words[0] {
			runes = append(runes, r)
			if len(runes) == 2 {
				break
			}
		}
	default:
		return "?"
	}
	return strings.ToUpper(string(runes))
}

// Segment is one piece of a highlighted file name.
type Segment struct {
	Text  string
	Match bool
}

// highlight splits name around case-insensitive matches of query. The
// template prints each segment with normal escaping, so no markup is built
// from the name. When lower-casing changes the byte length (some Unicode),
// the name is returned whole.
func highlight(name, query string) []Segment {
	query = strings.TrimSpace(query)
	lowerName, lowerQuery := strings.ToLower(name), strings.ToLower(query)
	if query == "" || len(lowerName) != len(name) || len(lowerQuery) != len(query) {
		return []Segment{{Text: name}}
	}
	var out []Segment
	rest := 0
	for {
		i := strings.Index(lowerName[rest:], lowerQuery)
		if i < 0 {
			break
		}
		start := rest + i
		if start > rest {
			out = append(out, Segment{Text: name[rest:start]})
		}
		out = append(out, Segment{Text: name[start : start+len(query)], Match: true})
		rest = start + len(query)
	}
	if rest < len(name) {
		out = append(out, Segment{Text: name[rest:]})
	}
	return out
}

func previewLines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

// KindShare is one segment of the dashboard's storage-by-type bar. X and
// Width are percentages of the bar.
type KindShare struct {
	Kind
	Count int
	Size  int64
	X     float64
	Width float64
}

func kindShares(objects []storage.Object) []KindShare {
	byLabel := map[string]*KindShare{}
	var total int64
	for _, object := range objects {
		kind := kindOf(object.Name, object.ContentType)
		share, ok := byLabel[kind.Label]
		if !ok {
			share = &KindShare{Kind: kind}
			byLabel[kind.Label] = share
		}
		share.Count++
		share.Size += object.Size
		total += object.Size
	}
	shares := make([]KindShare, 0, len(byLabel))
	for _, share := range byLabel {
		shares = append(shares, *share)
	}
	sort.Slice(shares, func(i, j int) bool {
		if shares[i].Size != shares[j].Size {
			return shares[i].Size > shares[j].Size
		}
		return shares[i].Label < shares[j].Label
	})

	// Raw widths by size (by count when every file is empty), at least 1% so
	// a small type stays visible, then scaled to fill exactly 100%.
	var sum float64
	for i := range shares {
		var width float64
		if total > 0 {
			width = float64(shares[i].Size) / float64(total) * 100
		} else {
			width = float64(shares[i].Count) / float64(len(objects)) * 100
		}
		shares[i].Width = max(width, 1)
		sum += shares[i].Width
	}
	x := 0.0
	for i := range shares {
		shares[i].Width = shares[i].Width / sum * 100
		shares[i].X = x
		x += shares[i].Width
	}
	return shares
}

// CSVCell is one table cell; Num right-aligns a numeric column.
type CSVCell struct {
	Text string
	Num  bool
}

// CSVPreview is a parsed CSV file for the detail page.
type CSVPreview struct {
	Notes  []string
	Header []CSVCell
	Rows   [][]CSVCell
	Shown  int
	Total  int
}

const maxCSVRows = 200

var numericCell = regexp.MustCompile(`^-?[0-9][0-9.,]*$`)

// parseCSV turns a text preview into a table. Leading "#" lines are kept as
// notes. It returns nil when the text is not a table of two or more columns,
// so the caller falls back to the text preview.
func parseCSV(text string, truncated bool) *CSVPreview {
	var notes []string
	rest := text
	for strings.HasPrefix(rest, "#") {
		line, after, found := strings.Cut(rest, "\n")
		notes = append(notes, strings.TrimSpace(strings.TrimPrefix(line, "#")))
		if !found {
			return nil
		}
		rest = after
	}
	if truncated {
		// The preview stops mid-file: drop the partial last record.
		if i := strings.LastIndexByte(rest, '\n'); i >= 0 {
			rest = rest[:i+1]
		}
	}
	headerLine, _, _ := strings.Cut(rest, "\n")
	reader := csv.NewReader(strings.NewReader(rest))
	if strings.Count(headerLine, ";") > strings.Count(headerLine, ",") {
		reader.Comma = ';'
	}
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	records, err := reader.ReadAll()
	if err != nil || len(records) == 0 || len(records[0]) < 2 {
		return nil
	}

	width := 0
	for _, record := range records {
		width = max(width, len(record))
	}
	body := records[1:]
	numeric := make([]bool, width)
	for col := range width {
		seen := false
		numeric[col] = true
		for _, record := range body {
			if col >= len(record) || strings.TrimSpace(record[col]) == "" {
				continue
			}
			seen = true
			if !numericCell.MatchString(strings.TrimSpace(record[col])) {
				numeric[col] = false
				break
			}
		}
		numeric[col] = numeric[col] && seen
	}
	row := func(record []string) []CSVCell {
		cells := make([]CSVCell, width)
		for col := range width {
			if col < len(record) {
				cells[col].Text = record[col]
			}
			cells[col].Num = numeric[col]
		}
		return cells
	}

	preview := &CSVPreview{Notes: notes, Header: row(records[0]), Total: len(body)}
	preview.Shown = min(len(body), maxCSVRows)
	for _, record := range body[:preview.Shown] {
		preview.Rows = append(preview.Rows, row(record))
	}
	return preview
}

func isCSVObject(object storage.Object) bool {
	return strings.EqualFold(path.Ext(object.Name), ".csv") ||
		strings.HasPrefix(strings.ToLower(object.ContentType), "text/csv")
}

var rasterExt = map[string]bool{"png": true, "jpg": true, "jpeg": true, "gif": true, "webp": true}

// looksLikeImage reports whether the object claims to be a raster image. The
// bytes still decide: see previewImage.
func looksLikeImage(object storage.Object) bool {
	contentType := strings.ToLower(object.ContentType)
	if strings.HasPrefix(contentType, "image/") && !strings.Contains(contentType, "svg") {
		return true
	}
	return rasterExt[strings.ToLower(strings.TrimPrefix(path.Ext(object.Name), "."))]
}

var rasterTypes = map[string]bool{"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true}

func slug(s string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(s)), " ", "-")
}

func pct(f float64) string {
	return strconv.FormatFloat(f, 'f', 2, 64)
}
