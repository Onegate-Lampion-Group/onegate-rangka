package docs

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/google/uuid"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

// TiptapMark represents an inline formatting mark in ProseMirror/Tiptap JSON.
type TiptapMark struct {
	Type  string         `json:"type"`
	Attrs map[string]any `json:"attrs,omitempty"`
}

// TiptapNode represents a ProseMirror/Tiptap AST node.
type TiptapNode struct {
	Type    string         `json:"type"`
	Attrs   map[string]any `json:"attrs,omitempty"`
	Content []TiptapNode   `json:"content,omitempty"`
	Text    string         `json:"text,omitempty"`
	Marks   []TiptapMark   `json:"marks,omitempty"`
}

// DocBlock summarizes an identifiable document block for AI traceability and referencing.
type DocBlock struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Text     string `json:"text"`
	Level    int    `json:"level,omitempty"`
	Language string `json:"language,omitempty"`
}

var mdParser = goldmark.New(
	goldmark.WithExtensions(
		extension.Table,
		extension.Strikethrough,
	),
)

// MarkdownToTiptap converts Markdown text into Tiptap/ProseMirror JSON with UUID v4 block IDs.
func MarkdownToTiptap(md string) (json.RawMessage, error) {
	source := []byte(md)
	doc := mdParser.Parser().Parse(text.NewReader(source))

	root := TiptapNode{
		Type:    "doc",
		Content: convertBlockChildren(doc, source),
	}
	if root.Content == nil {
		root.Content = []TiptapNode{}
	}
	raw, err := json.Marshal(root)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(raw), nil
}

// MatchBlocksTwoPass preserves existing block IDs when re-importing Markdown into Tiptap JSON:
// Pass 1 matches blocks by exact "type::trimmedText" signature.
// Pass 2 matches remaining unmatched blocks by position and matching node type.
// Brand-new blocks receive fresh UUID v4 IDs.
func MatchBlocksTwoPass(oldDocJSON, newDocJSON json.RawMessage) (json.RawMessage, error) {
	if len(newDocJSON) == 0 {
		return json.RawMessage(`{"type":"doc","content":[]}`), nil
	}
	var newDoc TiptapNode
	if err := json.Unmarshal(newDocJSON, &newDoc); err != nil {
		return nil, err
	}
	if newDoc.Type == "" {
		newDoc.Type = "doc"
	}

	var oldDoc TiptapNode
	if len(oldDocJSON) > 0 {
		_ = json.Unmarshal(oldDocJSON, &oldDoc)
	}

	newDoc.Content = matchBlockSlices(oldDoc.Content, newDoc.Content)
	if newDoc.Content == nil {
		newDoc.Content = []TiptapNode{}
	}
	raw, err := json.Marshal(newDoc)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(raw), nil
}

func matchBlockSlices(oldBlocks, newBlocks []TiptapNode) []TiptapNode {
	if len(newBlocks) == 0 {
		return nil
	}
	out := make([]TiptapNode, len(newBlocks))
	copy(out, newBlocks)

	usedOld := make(map[int]bool, len(oldBlocks))
	matchedNew := make(map[int]bool, len(out))

	// Pass 1: Match by exact type + trimmed text signature for identifiable blocks.
	for ni := range out {
		newSig := tiptapBlockSignature(out[ni])
		for oi := range oldBlocks {
			if usedOld[oi] {
				continue
			}
			oldID := tiptapNodeID(oldBlocks[oi])
			if oldID == "" {
				continue
			}
			if tiptapBlockSignature(oldBlocks[oi]) == newSig {
				setTiptapNodeID(&out[ni], oldID)
				if len(out[ni].Content) > 0 && len(oldBlocks[oi].Content) > 0 && isContainerBlock(out[ni].Type) {
					out[ni].Content = matchBlockSlices(oldBlocks[oi].Content, out[ni].Content)
				}
				usedOld[oi] = true
				matchedNew[ni] = true
				break
			}
		}
	}

	// Pass 2: Match remaining blocks by position and type.
	for ni := range out {
		if matchedNew[ni] {
			continue
		}
		if ni < len(oldBlocks) && !usedOld[ni] && oldBlocks[ni].Type == out[ni].Type {
			oldID := tiptapNodeID(oldBlocks[ni])
			if oldID != "" {
				setTiptapNodeID(&out[ni], oldID)
				if len(out[ni].Content) > 0 && len(oldBlocks[ni].Content) > 0 && isContainerBlock(out[ni].Type) {
					out[ni].Content = matchBlockSlices(oldBlocks[ni].Content, out[ni].Content)
				}
				usedOld[ni] = true
				matchedNew[ni] = true
				continue
			}
			// Structural containers without own ID (e.g., bulletList, orderedList, tableRow, tableCell)
			// still align nested identifiable children (such as listItem or paragraph).
			if isContainerBlock(out[ni].Type) && len(out[ni].Content) > 0 && len(oldBlocks[ni].Content) > 0 {
				out[ni].Content = matchBlockSlices(oldBlocks[ni].Content, out[ni].Content)
				usedOld[ni] = true
				matchedNew[ni] = true
				continue
			}
		}

		// Fallback: ensure identifiable blocks receive a UUID.
		if isIdentifiableBlockType(out[ni].Type) && tiptapNodeID(out[ni]) == "" {
			setTiptapNodeID(&out[ni], uuid.NewString())
		}
		if isContainerBlock(out[ni].Type) && len(out[ni].Content) > 0 {
			ensureNestedIDs(out[ni].Content)
		}
	}

	return out
}

func ensureNestedIDs(nodes []TiptapNode) {
	for i := range nodes {
		if isIdentifiableBlockType(nodes[i].Type) && tiptapNodeID(nodes[i]) == "" {
			setTiptapNodeID(&nodes[i], uuid.NewString())
		}
		if len(nodes[i].Content) > 0 {
			ensureNestedIDs(nodes[i].Content)
		}
	}
}

func isIdentifiableBlockType(nodeType string) bool {
	switch nodeType {
	case "heading", "paragraph", "listItem", "codeBlock", "blockquote", "table":
		return true
	default:
		return false
	}
}

func isContainerBlock(nodeType string) bool {
	switch nodeType {
	case "bulletList", "orderedList", "listItem", "blockquote", "table", "tableRow", "tableHeader", "tableCell":
		return true
	default:
		return false
	}
}

func tiptapNodeID(n TiptapNode) string {
	if n.Attrs == nil {
		return ""
	}
	id, _ := n.Attrs["id"].(string)
	return id
}

func setTiptapNodeID(n *TiptapNode, id string) {
	if n.Attrs == nil {
		n.Attrs = make(map[string]any)
	}
	n.Attrs["id"] = id
}

func tiptapBlockSignature(n TiptapNode) string {
	return n.Type + "::" + strings.TrimSpace(tiptapNodeText(n))
}

func tiptapNodeText(n TiptapNode) string {
	if n.Text != "" {
		return n.Text
	}
	var sb strings.Builder
	for _, ch := range n.Content {
		sb.WriteString(tiptapNodeText(ch))
	}
	return sb.String()
}

// ExtractBlocks returns an ordered list of all blocks carrying an attrs.id in contentJSON.
func ExtractBlocks(contentJSON json.RawMessage) []DocBlock {
	if len(contentJSON) == 0 {
		return []DocBlock{}
	}
	var root TiptapNode
	if err := json.Unmarshal(contentJSON, &root); err != nil {
		return []DocBlock{}
	}
	out := make([]DocBlock, 0)
	collectDocBlocks(root, &out)
	return out
}

func collectDocBlocks(n TiptapNode, out *[]DocBlock) {
	if id := tiptapNodeID(n); id != "" {
		blk := DocBlock{
			ID:   id,
			Type: n.Type,
			Text: strings.TrimSpace(tiptapNodeText(n)),
		}
		if lvl, ok := n.Attrs["level"].(float64); ok {
			blk.Level = int(lvl)
		}
		if lang, ok := n.Attrs["language"].(string); ok {
			blk.Language = lang
		}
		*out = append(*out, blk)
	}
	for _, ch := range n.Content {
		collectDocBlocks(ch, out)
	}
}

// ExtractPlainText returns readable plain text joined from top-level Tiptap blocks.
func ExtractPlainText(contentJSON json.RawMessage) string {
	if len(contentJSON) == 0 {
		return ""
	}
	var root TiptapNode
	if err := json.Unmarshal(contentJSON, &root); err != nil {
		return ""
	}
	parts := make([]string, 0, len(root.Content))
	for _, ch := range root.Content {
		txt := strings.TrimSpace(tiptapNodeText(ch))
		if txt != "" {
			parts = append(parts, txt)
		}
	}
	return strings.Join(parts, "\n\n")
}

func convertBlockChildren(parent ast.Node, source []byte) []TiptapNode {
	var out []TiptapNode
	for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
		nodes := convertBlockNode(child, source)
		out = append(out, nodes...)
	}
	return out
}

func convertBlockNode(n ast.Node, source []byte) []TiptapNode {
	switch node := n.(type) {
	case *ast.Heading:
		return []TiptapNode{{
			Type: "heading",
			Attrs: map[string]any{
				"id":    uuid.NewString(),
				"level": node.Level,
			},
			Content: convertInlineChildren(node, source, nil),
		}}

	case *ast.Paragraph:
		return []TiptapNode{{
			Type:    "paragraph",
			Attrs:   map[string]any{"id": uuid.NewString()},
			Content: convertInlineChildren(node, source, nil),
		}}

	case *ast.TextBlock:
		// Goldmark emits TextBlock inside tight list items; ProseMirror expects paragraph.
		return []TiptapNode{{
			Type:    "paragraph",
			Attrs:   map[string]any{"id": uuid.NewString()},
			Content: convertInlineChildren(node, source, nil),
		}}

	case *ast.List:
		items := convertBlockChildren(node, source)
		if node.IsOrdered() {
			start := node.Start
			if start <= 0 {
				start = 1
			}
			return []TiptapNode{{
				Type:    "orderedList",
				Attrs:   map[string]any{"start": start},
				Content: items,
			}}
		}
		return []TiptapNode{{
			Type:    "bulletList",
			Content: items,
		}}

	case *ast.ListItem:
		children := convertBlockChildren(node, source)
		if len(children) == 0 {
			children = []TiptapNode{{
				Type:  "paragraph",
				Attrs: map[string]any{"id": uuid.NewString()},
			}}
		}
		return []TiptapNode{{
			Type:    "listItem",
			Attrs:   map[string]any{"id": uuid.NewString()},
			Content: children,
		}}

	case *ast.Blockquote:
		children := convertBlockChildren(node, source)
		if len(children) == 0 {
			children = []TiptapNode{{
				Type:  "paragraph",
				Attrs: map[string]any{"id": uuid.NewString()},
			}}
		}
		return []TiptapNode{{
			Type:    "blockquote",
			Attrs:   map[string]any{"id": uuid.NewString()},
			Content: children,
		}}

	case *ast.FencedCodeBlock:
		attrs := map[string]any{"id": uuid.NewString()}
		if lang := strings.TrimSpace(string(node.Language(source))); lang != "" {
			attrs["language"] = lang
		}
		code := collectCodeLines(node.Lines(), source)
		var content []TiptapNode
		if code != "" {
			content = []TiptapNode{{Type: "text", Text: code}}
		}
		return []TiptapNode{{
			Type:    "codeBlock",
			Attrs:   attrs,
			Content: content,
		}}

	case *ast.CodeBlock:
		code := collectCodeLines(node.Lines(), source)
		var content []TiptapNode
		if code != "" {
			content = []TiptapNode{{Type: "text", Text: code}}
		}
		return []TiptapNode{{
			Type:    "codeBlock",
			Attrs:   map[string]any{"id": uuid.NewString()},
			Content: content,
		}}

	case *ast.ThematicBreak:
		return []TiptapNode{{
			Type: "horizontalRule",
		}}

	case *extast.Table:
		rows := make([]TiptapNode, 0)
		for rowNode := node.FirstChild(); rowNode != nil; rowNode = rowNode.NextSibling() {
			switch r := rowNode.(type) {
			case *extast.TableHeader:
				rows = append(rows, convertTableRow(r, "tableHeader", source))
			case *extast.TableRow:
				rows = append(rows, convertTableRow(r, "tableCell", source))
			}
		}
		return []TiptapNode{{
			Type:    "table",
			Attrs:   map[string]any{"id": uuid.NewString()},
			Content: rows,
		}}

	case *ast.HTMLBlock:
		txt := strings.TrimSpace(collectCodeLines(node.Lines(), source))
		if txt == "" {
			return nil
		}
		return []TiptapNode{{
			Type:    "paragraph",
			Attrs:   map[string]any{"id": uuid.NewString()},
			Content: []TiptapNode{{Type: "text", Text: txt}},
		}}

	default:
		return convertBlockChildren(n, source)
	}
}

func convertTableRow(row ast.Node, cellType string, source []byte) TiptapNode {
	cells := make([]TiptapNode, 0)
	for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
		inline := convertInlineChildren(cell, source, nil)
		cells = append(cells, TiptapNode{
			Type: cellType,
			Content: []TiptapNode{{
				Type:    "paragraph",
				Attrs:   map[string]any{"id": uuid.NewString()},
				Content: inline,
			}},
		})
	}
	return TiptapNode{
		Type:    "tableRow",
		Content: cells,
	}
}

func collectCodeLines(lines interface{ Len() int; At(int) text.Segment }, source []byte) string {
	var buf bytes.Buffer
	for i := 0; i < lines.Len(); i++ {
		seg := lines.At(i)
		buf.Write(seg.Value(source))
	}
	return strings.TrimSuffix(buf.String(), "\n")
}

func convertInlineChildren(parent ast.Node, source []byte, activeMarks []TiptapMark) []TiptapNode {
	var out []TiptapNode
	for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
		nodes := convertInlineNode(child, source, activeMarks)
		for _, nd := range nodes {
			out = appendInlineNode(out, nd)
		}
	}
	return out
}

func convertInlineNode(n ast.Node, source []byte, activeMarks []TiptapMark) []TiptapNode {
	switch node := n.(type) {
	case *ast.Text:
		var out []TiptapNode
		val := string(node.Segment.Value(source))
		if val != "" {
			out = append(out, makeTextNode(val, activeMarks))
		}
		if node.HardLineBreak() {
			out = append(out, TiptapNode{Type: "hardBreak"})
		} else if node.SoftLineBreak() {
			out = append(out, makeTextNode(" ", activeMarks))
		}
		return out

	case *ast.String:
		val := string(node.Value)
		if val == "" {
			return nil
		}
		return []TiptapNode{makeTextNode(val, activeMarks)}

	case *ast.Emphasis:
		markType := "italic"
		if node.Level >= 2 {
			markType = "bold"
		}
		nextMarks := appendMark(activeMarks, TiptapMark{Type: markType})
		return convertInlineChildren(node, source, nextMarks)

	case *extast.Strikethrough:
		nextMarks := appendMark(activeMarks, TiptapMark{Type: "strike"})
		return convertInlineChildren(node, source, nextMarks)

	case *ast.CodeSpan:
		txt := extractGoldmarkInlineText(node, source)
		if txt == "" {
			return nil
		}
		nextMarks := appendMark(activeMarks, TiptapMark{Type: "code"})
		return []TiptapNode{makeTextNode(txt, nextMarks)}

	case *ast.Link:
		attrs := map[string]any{"href": string(node.Destination)}
		if len(node.Title) > 0 {
			attrs["title"] = string(node.Title)
		}
		nextMarks := appendMark(activeMarks, TiptapMark{Type: "link", Attrs: attrs})
		return convertInlineChildren(node, source, nextMarks)

	case *ast.AutoLink:
		urlStr := string(node.URL(source))
		label := string(node.Label(source))
		if label == "" {
			label = urlStr
		}
		nextMarks := appendMark(activeMarks, TiptapMark{
			Type:  "link",
			Attrs: map[string]any{"href": urlStr},
		})
		return []TiptapNode{makeTextNode(label, nextMarks)}

	case *ast.Image:
		alt := extractGoldmarkInlineText(node, source)
		dest := string(node.Destination)
		if alt == "" {
			alt = dest
		}
		if dest != "" {
			nextMarks := appendMark(activeMarks, TiptapMark{
				Type:  "link",
				Attrs: map[string]any{"href": dest},
			})
			return []TiptapNode{makeTextNode(alt, nextMarks)}
		}
		return []TiptapNode{makeTextNode(alt, activeMarks)}

	case *ast.RawHTML:
		var sb strings.Builder
		for i := 0; i < node.Segments.Len(); i++ {
			seg := node.Segments.At(i)
			sb.Write(seg.Value(source))
		}
		if sb.Len() == 0 {
			return nil
		}
		return []TiptapNode{makeTextNode(sb.String(), activeMarks)}

	default:
		return convertInlineChildren(n, source, activeMarks)
	}
}

func extractGoldmarkInlineText(n ast.Node, source []byte) string {
	var sb strings.Builder
	for child := n.FirstChild(); child != nil; child = child.NextSibling() {
		switch c := child.(type) {
		case *ast.Text:
			sb.Write(c.Segment.Value(source))
		case *ast.String:
			sb.Write(c.Value)
		default:
			sb.WriteString(extractGoldmarkInlineText(c, source))
		}
	}
	return sb.String()
}

func makeTextNode(val string, marks []TiptapMark) TiptapNode {
	var cloned []TiptapMark
	if len(marks) > 0 {
		cloned = make([]TiptapMark, len(marks))
		copy(cloned, marks)
	}
	return TiptapNode{
		Type:  "text",
		Text:  val,
		Marks: cloned,
	}
}

func appendMark(marks []TiptapMark, next TiptapMark) []TiptapMark {
	out := make([]TiptapMark, len(marks)+1)
	copy(out, marks)
	out[len(marks)] = next
	return out
}

func appendInlineNode(list []TiptapNode, node TiptapNode) []TiptapNode {
	if node.Type == "text" && len(list) > 0 {
		last := &list[len(list)-1]
		if last.Type == "text" && marksEqual(last.Marks, node.Marks) {
			last.Text += node.Text
			return list
		}
	}
	return append(list, node)
}

func marksEqual(a, b []TiptapMark) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Type != b[i].Type {
			return false
		}
		if len(a[i].Attrs) != len(b[i].Attrs) {
			return false
		}
		for k, v := range a[i].Attrs {
			if bv, ok := b[i].Attrs[k]; !ok || bv != v {
				return false
			}
		}
	}
	return true
}
