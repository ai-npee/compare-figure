package drawing

// Markdown picture-reference scanning for image_context.
//
// The runner resolves the source Markdown before a session starts, so a
// reference-style figure or an HTML <img> passes preflight. image_context has
// to report the same pictures with line numbers, but drawing cannot import
// runner: runner already imports drawing, and the reverse import would be a
// cycle. This file therefore keeps a small, filesystem-free copy of the
// Markdown scanning rules used by the runner's parser. It only reports
// references that stay inside the document's relative image space: external
// URLs, data: URIs and absolute paths are skipped, and imagePath() still
// enforces the real file boundary when the model asks to view one of them.

import (
	"bytes"
	"html"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// imageRef is one picture reference found in the Markdown source. path is the
// destination exactly as written (used for display and matching); decoded is
// the normalized local path (URL-unescaped, forward slashes); line is 0-based.
type imageRef struct {
	path    string
	decoded string
	line    int
}

// parseImageRefs returns every picture referenced by a Markdown document, in
// document order. It accepts:
//
//   - inline images ![alt](path) and inline links to image files [text](path);
//   - full-reference ![alt][id], collapsed ![alt][] and shortcut ![id] forms
//     resolved from image-only [id]: path definitions;
//   - raw HTML <img src="..."> tags, including multi-line tags, double, single
//     and unquoted attribute values, and entities such as &amp;.
//
// Fenced code blocks, inline code, HTML comments and script/style/pre/
// textarea/template content are skipped. Balanced parentheses, angle-bracket
// destinations, optional titles, URL escapes and backslash escapes are
// preserved. A picture nested in an image description or in a link label is
// reported once, so [![alt](path)](url) yields one reference.
func parseImageRefs(markdown string) []imageRef {
	markdown = strings.ReplaceAll(markdown, "\r\n", "\n")
	masked := maskImageNonContent(markdown)
	// Raw HTML tags are blanked before reference definitions are read, so
	// link-like text inside an attribute can neither define nor resolve an
	// image. Newlines survive masking, so every line number stays original.
	inline := maskImageHTMLTags(masked)
	lines := strings.Split(inline, "\n")
	definitions, definitionLines := imageReferenceDefinitions(lines)
	refs := make([]imageRef, 0, 8)
	for index, line := range lines {
		if definitionLines[index] {
			continue
		}
		for _, raw := range imageLineRefs(line, definitions) {
			if ref, ok := newImageRef(raw, index); ok {
				refs = append(refs, ref)
			}
		}
	}
	refs = append(refs, imageHTMLRefs(masked)...)
	sort.SliceStable(refs, func(i, j int) bool { return refs[i].line < refs[j].line })
	return uniqueImageRefs(refs)
}

// imageExtensions lists the destinations image_context treats as pictures. A
// PDF is a document, not a figure: view_pdf handles it.
var imageExtensions = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true}

func newImageRef(raw string, line int) (imageRef, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || isExternalImageDestination(raw) {
		return imageRef{}, false
	}
	decoded := normalizeLocalImageRef(raw)
	if !isLocalImagePath(decoded) {
		return imageRef{}, false
	}
	return imageRef{path: raw, decoded: decoded, line: line}, true
}

func isExternalImageDestination(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "data:") || strings.HasPrefix(lower, "//")
}

func isLocalImagePath(decoded string) bool {
	if decoded == "" || filepath.IsAbs(filepath.FromSlash(decoded)) || strings.Contains(decoded, ":") {
		return false
	}
	return imageExtensions[strings.ToLower(filepath.Ext(decoded))]
}

// uniqueImageRefs drops exact duplicates (same line and destination) that the
// inline walker and the HTML scanner can both report.
func uniqueImageRefs(refs []imageRef) []imageRef {
	if len(refs) < 2 {
		return refs
	}
	seen := make(map[string]bool, len(refs))
	out := make([]imageRef, 0, len(refs))
	for _, ref := range refs {
		key := strconv.Itoa(ref.line) + "\x00" + ref.path
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, ref)
	}
	return out
}

// imageRefPosition locates the requested image among the parsed references.
// It accepts the destination as written, its decoded form, and the same
// normalized suffix/basename fallbacks the previous regexp matcher used. An
// ambiguous basename reports -1 instead of guessing.
func imageRefPosition(refs []imageRef, target string) int {
	if target == "" {
		return -1
	}
	for i, ref := range refs {
		if ref.path == target || ref.decoded == target {
			return i
		}
	}
	norm := strings.TrimPrefix(normalizeLocalImageRef(target), "images/")
	if norm == "" {
		return -1
	}
	hits := []int{}
	for i, ref := range refs {
		path := strings.TrimPrefix(ref.decoded, "images/")
		if strings.Contains(norm, "/") {
			if path == norm || strings.HasSuffix(path, "/"+norm) {
				hits = append(hits, i)
			}
		} else if filepath.Base(ref.decoded) == norm {
			hits = append(hits, i)
		}
	}
	if len(hits) == 1 {
		return hits[0]
	}
	return -1
}

// maskImageNonContent blanks fenced code blocks, HTML comments, raw
// script/style/pre/textarea/template blocks and inline code spans. Every
// newline is kept, so all offsets and line numbers stay those of the source.
func maskImageNonContent(markdown string) string {
	masked := maskImageFences(markdown)
	masked = imageCommentPattern.ReplaceAllStringFunc(masked, blankImageRange)
	for _, pattern := range imageHTMLBlockPatterns {
		masked = pattern.ReplaceAllStringFunc(masked, blankImageRange)
	}
	return maskImageInlineCode(masked)
}

var imageCommentPattern = regexp.MustCompile(`(?s)<!--.*?-->`)

var imageHTMLBlockPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?is)<script\b[^>]*>.*?</script\s*>`),
	regexp.MustCompile(`(?is)<style\b[^>]*>.*?</style\s*>`),
	regexp.MustCompile(`(?is)<pre\b[^>]*>.*?</pre\s*>`),
	regexp.MustCompile(`(?is)<textarea\b[^>]*>.*?</textarea\s*>`),
	regexp.MustCompile(`(?is)<template\b[^>]*>.*?</template\s*>`),
}

func blankImageRange(text string) string {
	masked := []byte(text)
	blankImageBytes(masked)
	return string(masked)
}

func blankImageBytes(masked []byte) {
	for i, ch := range masked {
		if ch != '\n' && ch != '\r' {
			masked[i] = ' '
		}
	}
}

// maskImageFences blanks whole fenced code blocks opened by three or more
// backticks or tildes (indented up to three spaces) and closed by a fence of
// the same character at least as long. An unclosed fence runs to EOF, as in
// CommonMark.
func maskImageFences(markdown string) string {
	masked := []byte(markdown)
	lineStart, inFence := 0, false
	var fenceChar byte
	fenceLen := 0
	for lineStart <= len(masked) {
		lineEnd := bytes.IndexByte(masked[lineStart:], '\n')
		if lineEnd < 0 {
			lineEnd = len(masked)
		} else {
			lineEnd += lineStart
		}
		line := masked[lineStart:lineEnd]
		indent := 0
		for indent < len(line) && indent < 3 && line[indent] == ' ' {
			indent++
		}
		content := line[indent:]
		blank := false
		if inFence {
			blank = true
			if length, ok := imageFenceClose(content, fenceChar); ok && length >= fenceLen {
				inFence = false
			}
		} else if char, length, ok := imageFenceOpen(content); ok {
			inFence, fenceChar, fenceLen = true, char, length
			blank = true
		}
		if blank {
			blankImageBytes(masked[lineStart:lineEnd])
		}
		if lineEnd >= len(masked) {
			break
		}
		lineStart = lineEnd + 1
	}
	return string(masked)
}

func imageFenceOpen(content []byte) (byte, int, bool) {
	char, length := imageFencePrefix(content)
	if length < 3 {
		return 0, 0, false
	}
	// A backtick info string must not contain backticks (CommonMark).
	if char == '`' && bytes.IndexByte(content[length:], '`') >= 0 {
		return 0, 0, false
	}
	return char, length, true
}

func imageFenceClose(content []byte, fenceChar byte) (int, bool) {
	char, length := imageFencePrefix(content)
	if length < 3 || char != fenceChar {
		return 0, false
	}
	for _, ch := range content[length:] {
		if ch != ' ' && ch != '\t' {
			return 0, false
		}
	}
	return length, true
}

func imageFencePrefix(content []byte) (byte, int) {
	if len(content) == 0 {
		return 0, 0
	}
	char := content[0]
	if char != '`' && char != '~' {
		return 0, 0
	}
	length := 0
	for length < len(content) && content[length] == char {
		length++
	}
	return char, length
}

// maskImageInlineCode blanks code spans delimited by runs of backticks. A span
// may continue on the following line; newlines are preserved. A backtick run
// without a matching run of the same length stays literal, and
// backslash-escaped backticks do not open a span.
func maskImageInlineCode(markdown string) string {
	masked := []byte(markdown)
	for pos := 0; pos < len(masked); {
		if masked[pos] != '`' {
			pos++
			continue
		}
		if imageEscapedAt(masked, pos) {
			pos++
			continue
		}
		run := 1
		for pos+run < len(masked) && masked[pos+run] == '`' {
			run++
		}
		if close := imageBacktickRun(masked, pos+run, run); close >= 0 {
			blankImageBytes(masked[pos : close+run])
			pos = close + run
			continue
		}
		pos += run
	}
	return string(masked)
}

func imageBacktickRun(masked []byte, from, length int) int {
	for pos := from; pos < len(masked); {
		if masked[pos] != '`' {
			pos++
			continue
		}
		run := 0
		for pos+run < len(masked) && masked[pos+run] == '`' {
			run++
		}
		if run == length {
			return pos
		}
		pos += run
	}
	return -1
}

func imageEscapedAt(masked []byte, index int) bool {
	count := 0
	for i := index - 1; i >= 0 && masked[i] == '\\'; i-- {
		count++
	}
	return count%2 == 1
}

// maskImageHTMLTags blanks raw HTML tags before the inline Markdown walk. Tags
// are found with the same quote-aware scanner as the HTML image pass, so
// link-like text inside an attribute value (or a ">" inside a quoted value)
// cannot define, resolve or hide a picture. Newlines inside multi-line tags are
// preserved.
func maskImageHTMLTags(text string) string {
	masked := []byte(text)
	for pos := 0; pos < len(text); {
		relative := strings.IndexByte(text[pos:], '<')
		if relative < 0 {
			break
		}
		start := pos + relative
		end := imageHTMLTagStart(text, start)
		if end < 0 {
			pos = start + 1
			continue
		}
		blankImageBytes(masked[start : end+1])
		pos = end + 1
	}
	return string(masked)
}

// imageHTMLTagStart reports whether text[start] begins a real HTML tag and
// returns the index of its closing ">". An angle-bracket link destination such
// as <images/book/figure.png> is not a tag: after the name the next byte must
// start the attribute list, a self-closing slash or the tag end.
func imageHTMLTagStart(text string, start int) int {
	i := start + 1
	if i >= len(text) {
		return -1
	}
	if text[i] == '/' {
		i++
	}
	if i >= len(text) || !imageHTMLLetter(text[i]) {
		return -1
	}
	for i < len(text) && imageHTMLNameByte(text[i]) {
		i++
	}
	if i < len(text) && text[i] != '>' && text[i] != '/' && !isImageSpace(text[i]) {
		return -1
	}
	if i < len(text) && text[i] == '/' {
		j := i + 1
		if j < len(text) && text[j] != '>' && !isImageSpace(text[j]) {
			return -1
		}
	}
	return imageHTMLTagEnd(text, start)
}

var imageReferenceDefinitionPattern = regexp.MustCompile(`^ {0,3}\[([^\]\n]+)\]:[ \t]*(.*)$`)

// imageReferenceDefinitions collects image-only [label]: destination
// definitions. Every definition line is recorded so it is skipped as body
// text; non-image destinations (for example .md chapters) never resolve to a
// picture.
func imageReferenceDefinitions(lines []string) (map[string]string, map[int]bool) {
	definitions := map[string]string{}
	definitionLines := map[int]bool{}
	for index, line := range lines {
		match := imageReferenceDefinitionPattern.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		label := imageNormalizeLabel(match[1])
		if label == "" {
			continue
		}
		definitionLines[index] = true
		destination, ok := imageDefinitionDestination(match[2])
		if !ok {
			continue
		}
		if _, exists := definitions[label]; exists {
			continue
		}
		if _, image := newImageRef(destination, index); image {
			definitions[label] = destination
		}
	}
	return definitions, definitionLines
}

// imageDefinitionDestination reads the destination of a link definition,
// stopping at whitespace outside an angle-bracket or balanced-parentheses form
// and ignoring an optional title.
func imageDefinitionDestination(rest string) (string, bool) {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return "", false
	}
	if rest[0] == '<' {
		end := imageEscapedIndex(rest, 1, '>')
		if end < 0 {
			return "", false
		}
		destination := imageUnescape(rest[1:end])
		return destination, destination != ""
	}
	depth := 0
	for i := 0; i < len(rest); i++ {
		switch ch := rest[i]; ch {
		case '\\':
			i++
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 && isImageSpace(ch) {
				destination := imageUnescape(rest[:i])
				return destination, destination != ""
			}
		}
	}
	if depth != 0 {
		return "", false
	}
	destination := imageUnescape(rest)
	return destination, destination != ""
}

// imageEscapedIndex finds the first unescaped instance of ch at or after from.
func imageEscapedIndex(text string, from int, ch byte) int {
	for i := from; i < len(text); i++ {
		if text[i] == '\\' {
			i++
			continue
		}
		if text[i] == ch {
			return i
		}
	}
	return -1
}

func imageUnescape(text string) string {
	if !strings.Contains(text, "\\") {
		return text
	}
	var out strings.Builder
	out.Grow(len(text))
	for i := 0; i < len(text); i++ {
		if text[i] == '\\' && i+1 < len(text) && imageEscapable(text[i+1]) {
			i++
		}
		out.WriteByte(text[i])
	}
	return out.String()
}

func imageEscapable(ch byte) bool {
	switch ch {
	case '!', '"', '#', '$', '%', '&', '\'', '(', ')', '*', '+', ',', '-', '.', '/', ':', ';', '<', '=', '>', '?', '@', '[', '\\', ']', '^', '_', '`', '{', '|', '}', '~':
		return true
	}
	return false
}

// imageNormalizeLabel folds a link label for definition lookup.
func imageNormalizeLabel(label string) string {
	return strings.Join(strings.Fields(strings.ToLower(label)), " ")
}

func isImageSpace(ch byte) bool {
	return ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n'
}

// imageLineRefs walks one masked line and returns the destinations of every
// picture it references: the enclosing link or image first, then pictures
// nested in its label.
func imageLineRefs(line string, definitions map[string]string) []string {
	var out []string
	var walk func(start, end int)
	walk = func(start, end int) {
		for i := start; i < end; {
			if line[i] == '\\' {
				i += 2
				continue
			}
			if line[i] == '!' && i+1 < end && line[i+1] == '[' {
				if close := imageMatchBracket(line, i+1, end); close >= 0 {
					raw, next := imageResolveReference(line, i+2, close, definitions, end)
					if raw != "" {
						out = append(out, raw)
					}
					walk(i+2, close)
					i = max(next, i+2)
					continue
				}
			}
			if line[i] == '[' {
				if close := imageMatchBracket(line, i, end); close >= 0 {
					raw, next := imageResolveReference(line, i+1, close, definitions, end)
					if raw != "" {
						out = append(out, raw)
					}
					walk(i+1, close)
					i = max(next, close+1)
					continue
				}
			}
			i++
		}
	}
	walk(0, len(line))
	return out
}

// imageMatchBracket returns the index of the "]" closing the "[" at open.
func imageMatchBracket(line string, open, end int) int {
	depth := 0
	for i := open; i < end; i++ {
		switch line[i] {
		case '\\':
			i++
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// imageResolveReference resolves the inline, full-reference, collapsed and
// shortcut forms after the closing bracket of a label. It returns the
// destination and the position after the consumed syntax.
func imageResolveReference(line string, contentStart, close int, definitions map[string]string, end int) (string, int) {
	after := close + 1
	if after < end && line[after] == '(' {
		if destination, next, ok := imageInlineDestination(line, after+1); ok && next <= end {
			return destination, next
		}
		return "", after
	}
	if after < end && line[after] == '[' {
		if close2 := imageMatchBracket(line, after, end); close2 >= 0 {
			label := line[after+1 : close2]
			if strings.TrimSpace(label) == "" {
				label = line[contentStart:close]
			}
			return definitions[imageNormalizeLabel(label)], close2 + 1
		}
		return "", after
	}
	return definitions[imageNormalizeLabel(line[contentStart:close])], after
}

// imageInlineDestination parses "(destination "title")" after the opening
// parenthesis. Balanced parentheses, angle-bracket destinations, backslash
// escapes and the optional title are handled as in CommonMark.
func imageInlineDestination(line string, start int) (string, int, bool) {
	i := start
	for i < len(line) && isImageSpace(line[i]) {
		i++
	}
	if i >= len(line) {
		return "", 0, false
	}
	var destination strings.Builder
	if line[i] == '<' {
		i++
		closed := false
		for i < len(line) {
			if line[i] == '\\' && i+1 < len(line) {
				destination.WriteByte(line[i+1])
				i += 2
				continue
			}
			if line[i] == '>' {
				i++
				closed = true
				break
			}
			destination.WriteByte(line[i])
			i++
		}
		if !closed {
			return "", 0, false
		}
	} else {
		depth := 0
		for i < len(line) {
			ch := line[i]
			if ch == '\\' && i+1 < len(line) {
				destination.WriteByte(line[i+1])
				i += 2
				continue
			}
			if ch == '(' {
				depth++
				destination.WriteByte(ch)
				i++
				continue
			}
			if ch == ')' {
				if depth == 0 {
					break
				}
				depth--
				destination.WriteByte(ch)
				i++
				continue
			}
			if depth == 0 && isImageSpace(ch) {
				break
			}
			destination.WriteByte(ch)
			i++
		}
	}
	for i < len(line) && isImageSpace(line[i]) {
		i++
	}
	if i < len(line) && (line[i] == '"' || line[i] == '\'') {
		quote := line[i]
		end := imageEscapedIndex(line, i+1, quote)
		if end < 0 {
			return "", 0, false
		}
		i = end + 1
		for i < len(line) && isImageSpace(line[i]) {
			i++
		}
	} else if i < len(line) && line[i] == '(' {
		depth := 1
		i++
		for i < len(line) && depth > 0 {
			switch line[i] {
			case '\\':
				i++
			case '(':
				depth++
			case ')':
				depth--
			}
			i++
		}
		if depth != 0 {
			return "", 0, false
		}
		for i < len(line) && isImageSpace(line[i]) {
			i++
		}
	}
	if i >= len(line) || line[i] != ')' {
		return "", 0, false
	}
	text := strings.TrimSpace(destination.String())
	if text == "" {
		return "", 0, false
	}
	return text, i + 1, true
}

// imageHTMLBlockContainers hide their contents from the HTML image scan even
// when the block was not blanked by the regexp pass (for example an unclosed
// tag).
var imageHTMLBlockContainers = map[string]bool{"script": true, "style": true, "pre": true, "textarea": true, "template": true, "title": true}

// imageHTMLRefs scans raw HTML tags inside a Markdown document for
// <img src="...">. Only the src attribute is read: srcset, CSS images and other
// attributes are not interpreted. Comments, code and script/style content are
// already blanked by the caller.
func imageHTMLRefs(masked string) []imageRef {
	var out []imageRef
	line, counted := 0, 0
	for pos := 0; pos < len(masked); {
		relative := strings.IndexByte(masked[pos:], '<')
		if relative < 0 {
			break
		}
		start := pos + relative
		if strings.HasPrefix(masked[start:], "<!--") {
			end := strings.Index(masked[start+4:], "-->")
			if end < 0 {
				break
			}
			pos = start + 4 + end + 3
			continue
		}
		end := imageHTMLTagEnd(masked, start)
		if end < 0 {
			pos = start + 1
			continue
		}
		body := masked[start+1 : end]
		pos = end + 1
		trimmed := strings.TrimSpace(body)
		if trimmed == "" || strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "!") || strings.HasPrefix(trimmed, "?") {
			continue
		}
		nameEnd := 0
		for nameEnd < len(trimmed) && imageHTMLNameByte(trimmed[nameEnd]) {
			nameEnd++
		}
		tag := strings.ToLower(trimmed[:nameEnd])
		if tag == "" {
			continue
		}
		if imageHTMLBlockContainers[tag] {
			closing := imageIndexFold(masked[pos:], "</"+tag)
			if closing < 0 {
				break
			}
			closeEnd := strings.IndexByte(masked[pos+closing:], '>')
			if closeEnd < 0 {
				break
			}
			pos += closing + closeEnd + 1
			continue
		}
		if tag != "img" {
			continue
		}
		rest := trimmed[nameEnd:]
		if rest != "" && !isImageSpace(rest[0]) {
			// Something like <imgx ...>: not an img tag.
			continue
		}
		if raw, ok := imageHTMLAttribute(rest, "src"); ok {
			raw = strings.TrimSpace(html.UnescapeString(raw))
			line += strings.Count(masked[counted:start], "\n")
			counted = start
			if ref, ok := newImageRef(raw, line); ok {
				out = append(out, ref)
			}
		}
	}
	return out
}

// imageIndexFold finds an ASCII needle case-insensitively without changing the
// byte length of the searched text, so offsets stay valid for the source.
func imageIndexFold(text, needle string) int {
	for i := 0; i+len(needle) <= len(text); i++ {
		match := true
		for j := 0; j < len(needle); j++ {
			ch := text[i+j]
			if ch >= 'A' && ch <= 'Z' {
				ch += 'a' - 'A'
			}
			if ch != needle[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

// imageHTMLTagEnd returns the index of the ">" closing the tag at start, or -1
// when the text does not start a tag. Quoted attribute values may contain ">"
// and newlines.
func imageHTMLTagEnd(text string, start int) int {
	i := start + 1
	if i >= len(text) {
		return -1
	}
	if text[i] == '/' {
		i++
	}
	if i >= len(text) || !imageHTMLLetter(text[i]) {
		return -1
	}
	for i < len(text) {
		switch text[i] {
		case '"', '\'':
			quote := text[i]
			i++
			for i < len(text) && text[i] != quote {
				i++
			}
			if i >= len(text) {
				return -1
			}
			i++
		case '>':
			return i
		case '<':
			return -1
		default:
			i++
		}
	}
	return -1
}

func imageHTMLLetter(ch byte) bool {
	return ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z'
}

func imageHTMLNameByte(ch byte) bool {
	return imageHTMLLetter(ch) || ch >= '0' && ch <= '9' || ch == '-' || ch == ':'
}

// imageHTMLAttribute returns the first value of the named attribute in a tag
// body. Attribute scanning respects quotes, so text inside another attribute's
// value cannot be mistaken for src.
func imageHTMLAttribute(body, wanted string) (string, bool) {
	i := 0
	for i < len(body) && !isImageSpace(body[i]) && body[i] != '/' && body[i] != '>' {
		i++
	}
	for i < len(body) {
		for i < len(body) && (isImageSpace(body[i]) || body[i] == '/') {
			i++
		}
		if i >= len(body) {
			break
		}
		start := i
		for i < len(body) && !isImageSpace(body[i]) && body[i] != '=' && body[i] != '/' && body[i] != '>' {
			i++
		}
		name := strings.ToLower(body[start:i])
		for i < len(body) && isImageSpace(body[i]) {
			i++
		}
		if i >= len(body) || body[i] != '=' {
			if start == i {
				i++
			}
			continue
		}
		i++
		for i < len(body) && isImageSpace(body[i]) {
			i++
		}
		var value string
		if i < len(body) && (body[i] == '"' || body[i] == '\'') {
			quote := body[i]
			i++
			valueStart := i
			for i < len(body) && body[i] != quote {
				i++
			}
			value = body[valueStart:i]
			if i < len(body) {
				i++
			}
		} else {
			valueStart := i
			for i < len(body) && !isImageSpace(body[i]) && body[i] != '>' {
				i++
			}
			value = body[valueStart:i]
		}
		if name == wanted {
			return value, true
		}
	}
	return "", false
}
