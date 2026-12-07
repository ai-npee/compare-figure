package runner

import (
	"bytes"
	"fmt"
	"html"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type markdownImageRef struct {
	raw      string
	decoded  string
	line     int
	resolved string
}

// ResolveMarkdown resolves an image referenced by a Markdown source without
// changing the source document. It returns the selected absolute image path,
// the original Markdown reference, the image root used by the harness, and a
// small context window around the selected image.
func ResolveMarkdown(sourceMD, imageRef, original, imagesDir, contextText string) (resolvedOriginal, resolvedRef, resolvedImages, resolvedContext string, err error) {
	if sourceMD == "" {
		return original, imageRef, imagesDir, contextText, nil
	}

	mdPath, err := filepath.Abs(sourceMD)
	if err != nil {
		return "", "", "", "", fmt.Errorf("resolve source markdown: %w", err)
	}
	data, err := os.ReadFile(mdPath)
	if err != nil {
		return "", "", "", "", fmt.Errorf("read source markdown %q: %w", mdPath, err)
	}
	mdDir := filepath.Dir(mdPath)
	if imagesDir == "" {
		imagesDir = filepath.Join(mdDir, "images")
	} else if imagesDir, err = filepath.Abs(imagesDir); err != nil {
		return "", "", "", "", fmt.Errorf("resolve images directory: %w", err)
	}
	resolvedImages = imagesDir

	refs, lines := parseMarkdownImages(string(data))
	locals := make([]markdownImageRef, 0, len(refs))
	for _, ref := range refs {
		if isExternalImageRef(ref.decoded) {
			continue
		}
		candidate := resolveMarkdownImage(mdDir, imagesDir, ref.decoded)
		if candidate != "" {
			ref.resolved = candidate
			locals = append(locals, ref)
		}
	}
	// One file can be referenced more than once (a figure and a table of
	// contents entry, or one reference definition reused). Selection is about
	// distinct images, so repeated occurrences must not make an explicit
	// image-ref look ambiguous.
	locals = uniqueMarkdownImages(locals)

	requested := normalizeImageRef(imageRef)
	var selected *markdownImageRef
	if imageRef != "" {
		if isExternalImageRef(requested) {
			return "", "", resolvedImages, contextText, fmt.Errorf("image-ref %q is an external URL; only local Markdown images are supported", imageRef)
		}
		for i := range locals {
			if normalizeImageRef(locals[i].decoded) == requested {
				if selected != nil {
					return "", "", resolvedImages, contextText, fmt.Errorf("image-ref %q matches multiple local images", imageRef)
				}
				selected = &locals[i]
			}
		}
		if selected == nil {
			base := filepath.Base(filepath.FromSlash(requested))
			matches := make([]*markdownImageRef, 0, 2)
			for i := range locals {
				if filepath.Base(filepath.FromSlash(normalizeImageRef(locals[i].decoded))) == base {
					matches = append(matches, &locals[i])
				}
			}
			if len(matches) == 1 {
				selected = matches[0]
			} else if len(matches) > 1 {
				return "", "", resolvedImages, contextText, fmt.Errorf("image-ref %q matches duplicate basename %q; use the complete reference", imageRef, base)
			}
		}
		if selected == nil {
			return "", "", resolvedImages, contextText, fmt.Errorf("image-ref %q was not found as a local Markdown image", imageRef)
		}
	} else if original != "" {
		if isExternalImageRef(original) {
			return "", "", resolvedImages, contextText, fmt.Errorf("original %q is an external URL; only local Markdown images are supported", original)
		}
		wanted, e := filepath.Abs(original)
		if e != nil {
			return "", "", resolvedImages, contextText, fmt.Errorf("resolve original %q: %w", original, e)
		}
		wanted = realPath(wanted)
		for i := range locals {
			if realPath(locals[i].resolved) == wanted {
				selected = &locals[i]
				break
			}
		}
		if selected == nil {
			return "", "", resolvedImages, contextText, fmt.Errorf("original %q is not referenced by a local image in %s", original, mdPath)
		}
	} else {
		if len(locals) != 1 {
			if len(locals) == 0 {
				return "", "", resolvedImages, contextText, fmt.Errorf("Markdown contains no resolvable local images; specify image-ref")
			}
			return "", "", resolvedImages, contextText, fmt.Errorf("Markdown contains %d local images; specify image-ref", len(locals))
		}
		selected = &locals[0]
	}

	resolvedOriginal = selected.resolved
	resolvedRef = selected.raw
	start := selected.line - 20
	if start < 0 {
		start = 0
	}
	end := selected.line + 21
	if end > len(lines) {
		end = len(lines)
	}
	window := strings.Join(lines[start:end], "\n")
	resolvedContext = contextText
	if window != "" {
		if resolvedContext != "" {
			resolvedContext += "\n\n"
		}
		resolvedContext += window
	}
	return resolvedOriginal, resolvedRef, resolvedImages, resolvedContext, nil
}

// MarkdownImagePaths exposes only resolvable local references actually present
// in the source document; arbitrary paths outside the image roots stay blocked.
func MarkdownImagePaths(sourceMD, imagesDir string) (map[string]any, error) {
	path, err := filepath.Abs(sourceMD)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	refs, _ := parseMarkdownImages(string(data))
	out := map[string]any{}
	for _, ref := range refs {
		if isExternalImageRef(ref.decoded) {
			continue
		}
		if resolved := resolveMarkdownImage(filepath.Dir(path), imagesDir, ref.decoded); resolved != "" {
			out[strings.TrimPrefix(normalizeImageRef(ref.raw), "./")] = resolved
		}
	}
	return out, nil
}

func isExternalImageRef(ref string) bool {
	lower := strings.ToLower(strings.TrimSpace(ref))
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "data:")
}

func normalizeImageRef(ref string) string {
	ref = strings.TrimSpace(ref)
	ref = strings.Trim(ref, "<>")
	if i := strings.IndexAny(ref, "?#"); i >= 0 {
		ref = ref[:i]
	}
	if decoded, err := url.PathUnescape(ref); err == nil {
		ref = decoded
	}
	return filepath.ToSlash(strings.ReplaceAll(ref, "\\", "/"))
}

func resolveMarkdownImage(mdDir, imagesDir, ref string) string {
	normalized := normalizeImageRef(ref)
	if normalized == "" || filepath.IsAbs(filepath.FromSlash(normalized)) {
		candidate := filepath.FromSlash(normalized)
		if fileExists(candidate) {
			return realPath(candidate)
		}
		return ""
	}
	candidates := []string{filepath.Join(mdDir, filepath.FromSlash(normalized))}
	if strings.HasPrefix(normalized, "images/") {
		candidates = append(candidates, filepath.Join(imagesDir, filepath.FromSlash(strings.TrimPrefix(normalized, "images/"))))
	}
	candidates = append(candidates, filepath.Join(imagesDir, filepath.FromSlash(normalized)))
	for _, candidate := range candidates {
		if fileExists(candidate) {
			return realPath(candidate)
		}
	}
	return ""
}

func fileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.Mode().IsRegular()
}

// markdownImageExtensions lists the destinations treated as pictures, so a
// plain Markdown link to one of these files is still a figure link.
var markdownImageExtensions = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".webp": true, ".gif": true, ".pdf": true,
}

func isMarkdownImageExt(ref string) bool {
	return markdownImageExtensions[strings.ToLower(filepath.Ext(normalizeImageRef(ref)))]
}

func uniqueMarkdownImages(refs []markdownImageRef) []markdownImageRef {
	seen := make(map[string]bool, len(refs))
	out := make([]markdownImageRef, 0, len(refs))
	for _, ref := range refs {
		if seen[ref.resolved] {
			continue
		}
		seen[ref.resolved] = true
		out = append(out, ref)
	}
	return out
}

// parseMarkdownImages returns every picture referenced by a Markdown document,
// in document order. It accepts:
//
//   - inline images ![alt](path) and inline links to image files [text](path);
//   - reference images ![alt][id], ![alt][] and the shortcut ![id] resolved
//     from image-only [id]: path definitions;
//   - raw HTML <img src="..."> tags inside Markdown, including multi-line tags,
//     quoted or unquoted src and entities such as &amp;.
//
// Fenced code blocks, inline code, HTML comments and script/style/pre/
// textarea/template content are skipped. A picture nested in an image
// description or in a link label is reported once, so [![alt](path)](url)
// yields one reference. Balanced parentheses, angle-bracket destinations,
// optional titles, URL escapes and backslash escapes are preserved. The second
// result is the original document split into lines for context windows.
func parseMarkdownImages(markdown string) ([]markdownImageRef, []string) {
	markdown = strings.ReplaceAll(markdown, "\r\n", "\n")
	lines := strings.Split(markdown, "\n")
	masked := maskMarkdownNonContent(markdown)
	// Raw HTML tags are blanked before reference definitions are read, so
	// link-like text inside an attribute can neither define nor resolve an
	// image. Newlines survive masking, so every line number stays original.
	inlineLines := strings.Split(maskMarkdownHTMLTags(masked), "\n")
	definitions, definitionLines := markdownReferenceDefinitions(inlineLines)
	var refs []markdownImageRef
	for index, line := range inlineLines {
		if definitionLines[index] {
			continue
		}
		for _, raw := range markdownImageLineRefs(line, definitions) {
			if raw != "" {
				refs = append(refs, markdownImageRef{raw: raw, decoded: normalizeImageRef(raw), line: index})
			}
		}
	}
	refs = append(refs, markdownHTMLImageRefs(masked)...)
	sort.SliceStable(refs, func(i, j int) bool { return refs[i].line < refs[j].line })
	return uniqueMarkdownRefs(refs), lines
}

// uniqueMarkdownRefs drops exact duplicates (same line and destination) that
// the inline walker and the HTML scanner can both report.
func uniqueMarkdownRefs(refs []markdownImageRef) []markdownImageRef {
	if len(refs) < 2 {
		return refs
	}
	seen := make(map[string]bool, len(refs))
	out := make([]markdownImageRef, 0, len(refs))
	for _, ref := range refs {
		key := fmt.Sprintf("%d\x00%s", ref.line, ref.raw)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, ref)
	}
	return out
}

// maskMarkdownNonContent blanks fenced code blocks, HTML comments, raw
// script/style/pre/textarea/template blocks and inline code spans. Every
// newline is kept, so all offsets and line numbers stay those of the source.
func maskMarkdownNonContent(markdown string) string {
	masked := []byte(markdown)
	maskMarkdownFences(masked)
	maskMarkdownComments(masked)
	maskMarkdownHTMLBlocks(masked)
	maskMarkdownInlineCode(masked)
	return string(masked)
}

func blankMarkdownRange(masked []byte) {
	for i, ch := range masked {
		if ch != '\n' && ch != '\r' {
			masked[i] = ' '
		}
	}
}

// maskMarkdownFences blanks whole fenced code blocks opened by three or more
// backticks or tildes (indented up to three spaces) and closed by a fence of
// the same character at least as long. An unclosed fence runs to EOF, as in
// CommonMark.
func maskMarkdownFences(masked []byte) {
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
			if length, ok := markdownFenceClose(content, fenceChar); ok && length >= fenceLen {
				inFence = false
			}
		} else if char, length, ok := markdownFenceOpen(content); ok {
			inFence, fenceChar, fenceLen = true, char, length
			blank = true
		}
		if blank {
			blankMarkdownRange(masked[lineStart:lineEnd])
		}
		if lineEnd >= len(masked) {
			break
		}
		lineStart = lineEnd + 1
	}
}

func markdownFenceOpen(content []byte) (byte, int, bool) {
	char, length := markdownFencePrefix(content)
	if length < 3 {
		return 0, 0, false
	}
	// A backtick info string must not contain backticks (CommonMark).
	if char == '`' && bytes.IndexByte(content[length:], '`') >= 0 {
		return 0, 0, false
	}
	return char, length, true
}

func markdownFenceClose(content []byte, fenceChar byte) (int, bool) {
	char, length := markdownFencePrefix(content)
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

func markdownFencePrefix(content []byte) (byte, int) {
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

// maskMarkdownComments blanks <!-- ... --> comments. An unterminated comment is
// not treated as a comment.
func maskMarkdownComments(masked []byte) {
	for pos := 0; pos < len(masked); {
		start := bytes.Index(masked[pos:], []byte("<!--"))
		if start < 0 {
			return
		}
		start += pos
		end := bytes.Index(masked[start+4:], []byte("-->"))
		if end < 0 {
			return
		}
		end += start + 4 + 3
		blankMarkdownRange(masked[start:end])
		pos = end
	}
}

var markdownHTMLBlockPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?is)<script\b[^>]*>.*?</script\s*>`),
	regexp.MustCompile(`(?is)<style\b[^>]*>.*?</style\s*>`),
	regexp.MustCompile(`(?is)<pre\b[^>]*>.*?</pre\s*>`),
	regexp.MustCompile(`(?is)<textarea\b[^>]*>.*?</textarea\s*>`),
	regexp.MustCompile(`(?is)<template\b[^>]*>.*?</template\s*>`),
}

func maskMarkdownHTMLBlocks(masked []byte) {
	text := string(masked)
	for _, pattern := range markdownHTMLBlockPatterns {
		for _, location := range pattern.FindAllStringIndex(text, -1) {
			blankMarkdownRange(masked[location[0]:location[1]])
		}
	}
}

// maskMarkdownInlineCode blanks code spans delimited by runs of backticks. A
// span may continue on the following line; newlines are preserved. A backtick
// run without a matching run of the same length stays literal, and
// backslash-escaped backticks do not open a span.
func maskMarkdownInlineCode(masked []byte) {
	for pos := 0; pos < len(masked); {
		if masked[pos] != '`' {
			pos++
			continue
		}
		if markdownEscapedByte(masked, pos) {
			pos++
			continue
		}
		run := 1
		for pos+run < len(masked) && masked[pos+run] == '`' {
			run++
		}
		if close := markdownBacktickRun(masked, pos+run, run); close >= 0 {
			blankMarkdownRange(masked[pos : close+run])
			pos = close + run
			continue
		}
		pos += run
	}
}

func markdownBacktickRun(masked []byte, from, length int) int {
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

func markdownEscapedByte(masked []byte, index int) bool {
	count := 0
	for i := index - 1; i >= 0 && masked[i] == '\\'; i-- {
		count++
	}
	return count%2 == 1
}

// maskMarkdownHTMLTags blanks raw HTML tags before the inline Markdown walk.
// Tags are found with the same quote-aware scanner as the HTML image pass, so
// link-like text inside an attribute value (or a ">" inside a quoted value)
// cannot define, resolve or hide a picture. Newlines inside multi-line tags are
// preserved.
func maskMarkdownHTMLTags(text string) string {
	masked := []byte(text)
	for pos := 0; pos < len(text); {
		relative := strings.IndexByte(text[pos:], '<')
		if relative < 0 {
			break
		}
		start := pos + relative
		end := markdownHTMLTagStart(text, start)
		if end < 0 {
			pos = start + 1
			continue
		}
		blankMarkdownRange(masked[start : end+1])
		pos = end + 1
	}
	return string(masked)
}

// markdownHTMLTagStart reports whether text[start] begins a real HTML tag and
// returns the index of its closing ">". An angle-bracket link destination such
// as <images/book/figure.png> is not a tag: after the name the next byte must
// start the attribute list, a self-closing slash or the tag end.
func markdownHTMLTagStart(text string, start int) int {
	i := start + 1
	if i >= len(text) {
		return -1
	}
	if text[i] == '/' {
		i++
	}
	if i >= len(text) || !markdownHTMLLetter(text[i]) {
		return -1
	}
	for i < len(text) && markdownHTMLNameByte(text[i]) {
		i++
	}
	if i < len(text) && text[i] != '>' && text[i] != '/' && !isMarkdownSpace(text[i]) {
		return -1
	}
	if i < len(text) && text[i] == '/' {
		j := i + 1
		if j < len(text) && text[j] != '>' && !isMarkdownSpace(text[j]) {
			return -1
		}
	}
	return markdownHTMLTagEnd(text, start)
}

var markdownReferenceDefinitionPattern = regexp.MustCompile(`^ {0,3}\[([^\]\n]+)\]:[ \t]*(.*)$`)

// markdownReferenceDefinitions collects image-only [label]: destination
// definitions. Every definition line is recorded so it is skipped as body
// text; non-image destinations (for example .md chapters) never resolve to a
// picture.
func markdownReferenceDefinitions(lines []string) (map[string]string, map[int]bool) {
	definitions := map[string]string{}
	definitionLines := map[int]bool{}
	for index, line := range lines {
		match := markdownReferenceDefinitionPattern.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		label := markdownNormalizeLabel(match[1])
		if label == "" {
			continue
		}
		definitionLines[index] = true
		destination, ok := markdownDefinitionDestination(match[2])
		if !ok {
			continue
		}
		if _, exists := definitions[label]; exists {
			continue
		}
		if isMarkdownImageExt(destination) {
			definitions[label] = destination
		}
	}
	return definitions, definitionLines
}

// markdownDefinitionDestination reads the destination of a link definition,
// stopping at whitespace outside an angle-bracket or balanced-parentheses form
// and ignoring an optional title.
func markdownDefinitionDestination(rest string) (string, bool) {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return "", false
	}
	if rest[0] == '<' {
		end := markdownEscapedIndex(rest, 1, '>')
		if end < 0 {
			return "", false
		}
		destination := markdownUnescape(rest[1:end])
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
			if depth == 0 && isMarkdownSpace(ch) {
				destination := markdownUnescape(rest[:i])
				return destination, destination != ""
			}
		}
	}
	if depth != 0 {
		return "", false
	}
	destination := markdownUnescape(rest)
	return destination, destination != ""
}

// markdownEscapedIndex finds the first unescaped instance of ch at or after
// from.
func markdownEscapedIndex(text string, from int, ch byte) int {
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

func markdownUnescape(text string) string {
	if !strings.Contains(text, "\\") {
		return text
	}
	var out strings.Builder
	out.Grow(len(text))
	for i := 0; i < len(text); i++ {
		if text[i] == '\\' && i+1 < len(text) && markdownEscapable(text[i+1]) {
			i++
		}
		out.WriteByte(text[i])
	}
	return out.String()
}

func markdownEscapable(ch byte) bool {
	switch ch {
	case '!', '"', '#', '$', '%', '&', '\'', '(', ')', '*', '+', ',', '-', '.', '/', ':', ';', '<', '=', '>', '?', '@', '[', '\\', ']', '^', '_', '`', '{', '|', '}', '~':
		return true
	}
	return false
}

// markdownNormalizeLabel folds a link label for definition lookup.
func markdownNormalizeLabel(label string) string {
	return strings.Join(strings.Fields(strings.ToLower(label)), " ")
}

func isMarkdownSpace(ch byte) bool {
	return ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n'
}

// markdownImageLineRefs walks one masked line and returns the destinations of
// every picture it references, mirroring the order used by the Web importer:
// the enclosing link or image first, then pictures nested in its label.
func markdownImageLineRefs(line string, definitions map[string]string) []string {
	var out []string
	var walk func(start, end int)
	walk = func(start, end int) {
		for i := start; i < end; {
			if line[i] == '\\' {
				i += 2
				continue
			}
			if line[i] == '!' && i+1 < end && line[i+1] == '[' {
				if close := markdownMatchBracket(line, i+1, end); close >= 0 {
					raw, next := markdownResolveReference(line, i+2, close, definitions, end)
					if raw != "" {
						out = append(out, raw)
					}
					walk(i+2, close)
					i = max(next, i+2)
					continue
				}
			}
			if line[i] == '[' {
				if close := markdownMatchBracket(line, i, end); close >= 0 {
					raw, next := markdownResolveReference(line, i+1, close, definitions, end)
					if raw != "" && isMarkdownImageExt(raw) {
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

// markdownMatchBracket returns the index of the "]" closing the "[" at open.
func markdownMatchBracket(line string, open, end int) int {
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

// markdownResolveReference resolves the inline, full-reference, collapsed and
// shortcut forms after the closing bracket of a label. It returns the
// destination and the position after the consumed syntax.
func markdownResolveReference(line string, contentStart, close int, definitions map[string]string, end int) (string, int) {
	after := close + 1
	if after < end && line[after] == '(' {
		if destination, next, ok := markdownInlineDestination(line, after+1); ok && next <= end {
			return destination, next
		}
		return "", after
	}
	if after < end && line[after] == '[' {
		if close2 := markdownMatchBracket(line, after, end); close2 >= 0 {
			label := line[after+1 : close2]
			if strings.TrimSpace(label) == "" {
				label = line[contentStart:close]
			}
			return definitions[markdownNormalizeLabel(label)], close2 + 1
		}
		return "", after
	}
	return definitions[markdownNormalizeLabel(line[contentStart:close])], after
}

// markdownInlineDestination parses "(destination "title")" after the opening
// parenthesis. Balanced parentheses, angle-bracket destinations, backslash
// escapes and the optional title are handled as in CommonMark.
func markdownInlineDestination(line string, start int) (string, int, bool) {
	i := start
	for i < len(line) && isMarkdownSpace(line[i]) {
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
			if depth == 0 && isMarkdownSpace(ch) {
				break
			}
			destination.WriteByte(ch)
			i++
		}
	}
	for i < len(line) && isMarkdownSpace(line[i]) {
		i++
	}
	if i < len(line) && (line[i] == '"' || line[i] == '\'') {
		quote := line[i]
		end := markdownEscapedIndex(line, i+1, quote)
		if end < 0 {
			return "", 0, false
		}
		i = end + 1
		for i < len(line) && isMarkdownSpace(line[i]) {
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
		for i < len(line) && isMarkdownSpace(line[i]) {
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

// htmlBlockContainers hide their contents from the HTML image scan even when
// the block was not blanked by the regexp pass (for example an unclosed tag).
var htmlBlockContainers = map[string]bool{"script": true, "style": true, "pre": true, "textarea": true, "template": true, "title": true}

// markdownHTMLImageRefs scans raw HTML tags inside a Markdown document for
// <img src="...">. Only the src attribute is read: srcset, CSS images and other
// attributes are not interpreted. Comments, code and script/style content are
// already blanked by the caller.
func markdownHTMLImageRefs(masked string) []markdownImageRef {
	var out []markdownImageRef
	lower := strings.ToLower(masked)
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
		end := markdownHTMLTagEnd(masked, start)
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
		for nameEnd < len(trimmed) && markdownHTMLNameByte(trimmed[nameEnd]) {
			nameEnd++
		}
		tag := strings.ToLower(trimmed[:nameEnd])
		if tag == "" {
			continue
		}
		if htmlBlockContainers[tag] {
			closing := strings.Index(lower[pos:], "</"+tag)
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
		if rest != "" && !isMarkdownSpace(rest[0]) {
			// Something like <imgx ...>: not an img tag.
			continue
		}
		if raw, ok := markdownHTMLAttribute(rest, "src"); ok {
			raw = strings.TrimSpace(html.UnescapeString(raw))
			if raw != "" {
				line += strings.Count(masked[counted:start], "\n")
				counted = start
				out = append(out, markdownImageRef{raw: raw, decoded: normalizeImageRef(raw), line: line})
			}
		}
	}
	return out
}

// markdownHTMLTagEnd returns the index of the ">" closing the tag at start, or
// -1 when the text does not start a tag. Quoted attribute values may contain
// ">" and newlines.
func markdownHTMLTagEnd(text string, start int) int {
	i := start + 1
	if i >= len(text) {
		return -1
	}
	if text[i] == '/' {
		i++
	}
	if i >= len(text) || !markdownHTMLLetter(text[i]) {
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

func markdownHTMLLetter(ch byte) bool {
	return ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z'
}

func markdownHTMLNameByte(ch byte) bool {
	return markdownHTMLLetter(ch) || ch >= '0' && ch <= '9' || ch == '-' || ch == ':'
}

// markdownHTMLAttribute returns the first value of the named attribute in a tag
// body. Attribute scanning respects quotes, so text inside another attribute's
// value cannot be mistaken for src.
func markdownHTMLAttribute(body, wanted string) (string, bool) {
	i := 0
	for i < len(body) && !isMarkdownSpace(body[i]) && body[i] != '/' && body[i] != '>' {
		i++
	}
	for i < len(body) {
		for i < len(body) && (isMarkdownSpace(body[i]) || body[i] == '/') {
			i++
		}
		if i >= len(body) {
			break
		}
		start := i
		for i < len(body) && !isMarkdownSpace(body[i]) && body[i] != '=' && body[i] != '/' && body[i] != '>' {
			i++
		}
		name := strings.ToLower(body[start:i])
		for i < len(body) && isMarkdownSpace(body[i]) {
			i++
		}
		if i >= len(body) || body[i] != '=' {
			if start == i {
				i++
			}
			continue
		}
		i++
		for i < len(body) && isMarkdownSpace(body[i]) {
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
			for i < len(body) && !isMarkdownSpace(body[i]) && body[i] != '>' {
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
