package laravelmodel

const (
	richTextTable        = "table"
	richTextTableRow     = "tableRow"
	richTextTableHeader  = "tableHeader"
	richTextTableCell    = "tableCell"
	richTextCodeBlock    = "codeBlock"
	richTextMaxTableCols = 12
)

func richTextArticleShape(parent, node string) (richTextNodeShape, bool) {
	switch {
	case parent == richTextDoc && node == richTextTable,
		parent == richTextTable && node == richTextTableRow,
		parent == richTextTableRow && (node == richTextTableHeader || node == richTextTableCell):
		return richTextNodeShape{content: true, requireChildren: true}, true
	case (parent == richTextTableCell || parent == richTextTableHeader) && node == richTextParagraph,
		parent == richTextDoc && node == richTextCodeBlock:
		return richTextNodeShape{content: true}, true
	case parent == richTextCodeBlock && node == richTextText:
		return richTextNodeShape{text: true}, true
	default:
		return richTextNodeShape{}, false
	}
}

// The editor uses a simple rectangle: no spans, at most one header row,
// and no mixing header and data cells within a row.
func validRichTextTable(rows []richTextNode) bool {
	cols := len(rows[0].Content) // Shape validation already requires rows and cells.
	if cols > richTextMaxTableCols {
		return false
	}
	for i, row := range rows {
		if len(row.Content) != cols {
			return false
		}
		cellType := richTextTableCell
		if i == 0 {
			cellType = row.Content[0].Type
		}
		for _, cell := range row.Content {
			if cell.Type != cellType {
				return false
			}
		}
	}
	return true
}
