package main

import (
	"errors"
	"flag"
	"fmt"
	"go/parser"
	"go/scanner"
	"go/token"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

const (
	expectedSkillName = "go-latest-version"
	maxSkillLines     = 500
)

type summary struct {
	skillLines int
	filesLinks int
	links      int
	filesGo    int
	goBlocks   int
}

func main() {
	root := flag.String("root", ".", "repository root directory")
	flag.Parse()

	s, errs := runValidation(*root)
	if len(errs) > 0 {
		for _, err := range errs {
			fmt.Fprintf(os.Stderr, "FAIL: %v\n", err)
		}
		os.Exit(1)
	}

	fmt.Printf("OK: SKILL.md frontmatter valid (name=%s)\n", expectedSkillName)
	fmt.Printf("OK: SKILL.md line count %d (< %d)\n", s.skillLines, maxSkillLines)
	fmt.Printf("OK: verified %d internal markdown links across %d files\n", s.links, s.filesLinks)
	fmt.Printf("OK: verified %d Go code blocks across %d files\n", s.goBlocks, s.filesGo)
}

func runValidation(root string) (summary, []error) {
	var s summary
	var errs []error

	skillPath := filepath.Join(root, "SKILL.md")
	skillBytes, err := os.ReadFile(skillPath)
	if err != nil {
		return s, []error{fmt.Errorf("read SKILL.md: %w", err)}
	}
	skillContent := normalizeNewlines(string(skillBytes))

	if err := validateFrontmatter(skillContent); err != nil {
		errs = append(errs, err)
	}

	s.skillLines = countLines(skillContent)
	if s.skillLines >= maxSkillLines {
		errs = append(errs, fmt.Errorf("SKILL.md has %d lines; budget is < %d", s.skillLines, maxSkillLines))
	}

	mdFiles, err := collectMarkdownFiles(root)
	if err != nil {
		errs = append(errs, err)
		return s, errs
	}

	linkCount, linkErrs := validateLinks(root, mdFiles)
	s.filesLinks = len(mdFiles)
	s.links = linkCount
	errs = append(errs, linkErrs...)

	goFiles := collectGoCheckFiles(mdFiles)
	goCount, goErrs := validateGoBlocks(root, goFiles)
	s.filesGo = len(goFiles)
	s.goBlocks = goCount
	errs = append(errs, goErrs...)

	return s, errs
}

func collectMarkdownFiles(root string) ([]string, error) {
	files := []string{"README.md", "SKILL.md"}
	refDir := filepath.Join(root, "references")
	entries, err := os.ReadDir(refDir)
	if err != nil {
		return nil, fmt.Errorf("read references directory: %w", err)
	}
	var refs []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		refs = append(refs, filepath.Join("references", entry.Name()))
	}
	slices.Sort(refs)
	return append(files, refs...), nil
}

func collectGoCheckFiles(mdFiles []string) []string {
	var out []string
	for _, f := range mdFiles {
		if f == "SKILL.md" || strings.HasPrefix(f, "references"+string(filepath.Separator)) {
			out = append(out, f)
		}
	}
	return out
}

func normalizeNewlines(s string) string {
	return strings.ReplaceAll(s, "\r\n", "\n")
}

func countLines(s string) int {
	n := 0
	for range strings.Lines(s) {
		n++
	}
	return n
}

// --- Frontmatter validation ---

type frontmatter struct {
	scalars map[string]string
	maps    map[string]map[string]string
}

func validateFrontmatter(content string) error {
	fm, err := parseFrontmatter(content)
	if err != nil {
		return fmt.Errorf("SKILL.md frontmatter: %w", err)
	}

	var errs []error
	if name := strings.TrimSpace(fm.scalars["name"]); name != expectedSkillName {
		errs = append(errs, fmt.Errorf("SKILL.md frontmatter: name must be %q, got %q", expectedSkillName, name))
	}
	if strings.TrimSpace(fm.scalars["description"]) == "" {
		errs = append(errs, errors.New("SKILL.md frontmatter: description must be non-empty"))
	}
	if strings.TrimSpace(fm.scalars["license"]) == "" {
		errs = append(errs, errors.New("SKILL.md frontmatter: license must be non-empty"))
	}

	meta := fm.maps["metadata"]
	if len(meta) == 0 {
		errs = append(errs, errors.New("SKILL.md frontmatter: metadata mapping is required"))
	} else {
		if strings.TrimSpace(meta["version"]) == "" {
			errs = append(errs, errors.New("SKILL.md frontmatter: metadata.version must be non-empty"))
		}
		if strings.TrimSpace(meta["go-versions"]) == "" {
			errs = append(errs, errors.New("SKILL.md frontmatter: metadata.go-versions must be non-empty"))
		}
	}

	return errors.Join(errs...)
}

func parseFrontmatter(content string) (frontmatter, error) {
	fm := frontmatter{
		scalars: make(map[string]string),
		maps:    make(map[string]map[string]string),
	}

	lines := strings.Split(content, "\n")
	if len(lines) == 0 || strings.TrimRight(lines[0], " \t") != "---" {
		return fm, errors.New("missing opening '---' delimiter on line 1")
	}

	end := -1
	for i := 1; i < len(lines); i++ {
		trimmed := strings.TrimRight(lines[i], " \t")
		if trimmed == "---" || trimmed == "..." {
			end = i
			break
		}
	}
	if end == -1 {
		return fm, errors.New("missing closing '---' delimiter")
	}

	body := lines[1:end]
	for i := 0; i < len(body); {
		line := body[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			i++
			continue
		}
		if strings.HasPrefix(line, "\t") || leadingSpaces(line) != 0 {
			return fm, fmt.Errorf("line %d: unexpected indentation", i+2)
		}

		key, rawVal, ok := strings.Cut(line, ":")
		if !ok {
			return fm, fmt.Errorf("line %d: expected 'key: value'", i+2)
		}
		key = strings.TrimSpace(key)
		if key == "" {
			return fm, fmt.Errorf("line %d: empty key", i+2)
		}
		if _, dupScalar := fm.scalars[key]; dupScalar {
			return fm, fmt.Errorf("line %d: duplicate key %q", i+2, key)
		}
		if _, dupMap := fm.maps[key]; dupMap {
			return fm, fmt.Errorf("line %d: duplicate key %q", i+2, key)
		}

		valSpec := strings.TrimSpace(rawVal)
		i++

		if isBlockScalarIndicator(valSpec) {
			text, next := consumeBlockScalar(body, i, 0, valSpec)
			fm.scalars[key] = text
			i = next
			continue
		}

		if valSpec == "" || strings.HasPrefix(valSpec, "#") {
			sub := make(map[string]string)
			next, err := consumeNestedMap(body, i, sub)
			if err != nil {
				return fm, err
			}
			fm.maps[key] = sub
			i = next
			continue
		}

		val, err := parseYAMLScalar(valSpec)
		if err != nil {
			return fm, fmt.Errorf("line %d: key %q: %w", i+1, key, err)
		}
		fm.scalars[key] = val
	}

	return fm, nil
}

func leadingSpaces(s string) int {
	n := 0
	for n < len(s) && s[n] == ' ' {
		n++
	}
	return n
}

func isBlockScalarIndicator(s string) bool {
	s, _, _ = strings.Cut(s, "#")
	s = strings.TrimSpace(s)
	return slices.Contains([]string{">", ">-", ">+", "|", "|-", "|+"}, s)
}

func consumeBlockScalar(lines []string, start, parentIndent int, indicator string) (string, int) {
	folded := strings.HasPrefix(indicator, ">")
	var block []string
	blockIndent := -1
	i := start
	for i < len(lines) {
		line := lines[i]
		if strings.TrimSpace(line) == "" {
			block = append(block, "")
			i++
			continue
		}
		indent := leadingSpaces(line)
		if indent <= parentIndent {
			break
		}
		if blockIndent == -1 {
			blockIndent = indent
		}
		if indent < blockIndent {
			break
		}
		block = append(block, line[blockIndent:])
		i++
	}
	for len(block) > 0 && block[len(block)-1] == "" {
		block = block[:len(block)-1]
	}
	if !folded {
		return strings.Join(block, "\n"), i
	}
	var b strings.Builder
	for idx, l := range block {
		if idx > 0 {
			if l == "" || block[idx-1] == "" {
				b.WriteByte('\n')
			} else {
				b.WriteByte(' ')
			}
		}
		b.WriteString(l)
	}
	return b.String(), i
}

func consumeNestedMap(lines []string, start int, dst map[string]string) (int, error) {
	mapIndent := -1
	i := start
	for i < len(lines) {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			i++
			continue
		}
		if strings.HasPrefix(line, "\t") {
			return i, fmt.Errorf("line %d: tab indentation is not allowed in YAML", i+2)
		}
		indent := leadingSpaces(line)
		if indent == 0 {
			break
		}
		if indent < len(line) && line[indent] == '\t' {
			return i, fmt.Errorf("line %d: tab indentation is not allowed in YAML", i+2)
		}
		if mapIndent == -1 {
			mapIndent = indent
		}
		if indent != mapIndent {
			return i, fmt.Errorf("line %d: inconsistent nested indentation", i+2)
		}
		k, rawVal, ok := strings.Cut(trimmed, ":")
		if !ok {
			return i, fmt.Errorf("line %d: expected 'key: value' in mapping", i+2)
		}
		k = strings.TrimSpace(k)
		if k == "" {
			return i, fmt.Errorf("line %d: empty key in mapping", i+2)
		}
		if _, exists := dst[k]; exists {
			return i, fmt.Errorf("line %d: duplicate nested key %q", i+2, k)
		}
		valSpec := strings.TrimSpace(rawVal)
		i++
		if isBlockScalarIndicator(valSpec) {
			text, next := consumeBlockScalar(lines, i, mapIndent, valSpec)
			dst[k] = text
			i = next
			continue
		}
		val, err := parseYAMLScalar(valSpec)
		if err != nil {
			return i, fmt.Errorf("line %d: key %q: %w", i+1, k, err)
		}
		dst[k] = val
	}
	return i, nil
}

func parseYAMLScalar(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	if s[0] == '"' {
		var b strings.Builder
		escaped := false
		for i := 1; i < len(s); i++ {
			c := s[i]
			if escaped {
				switch c {
				case 'n':
					b.WriteByte('\n')
				case 't':
					b.WriteByte('\t')
				case '\\', '"':
					b.WriteByte(c)
				default:
					b.WriteByte('\\')
					b.WriteByte(c)
				}
				escaped = false
				continue
			}
			if c == '\\' {
				escaped = true
				continue
			}
			if c == '"' {
				rest := strings.TrimSpace(s[i+1:])
				if rest != "" && !strings.HasPrefix(rest, "#") {
					return "", fmt.Errorf("unexpected trailing content %q", rest)
				}
				return b.String(), nil
			}
			b.WriteByte(c)
		}
		return "", errors.New("unclosed double-quoted scalar")
	}
	if s[0] == '\'' {
		var b strings.Builder
		for i := 1; i < len(s); i++ {
			if s[i] == '\'' {
				if i+1 < len(s) && s[i+1] == '\'' {
					b.WriteByte('\'')
					i++
					continue
				}
				rest := strings.TrimSpace(s[i+1:])
				if rest != "" && !strings.HasPrefix(rest, "#") {
					return "", fmt.Errorf("unexpected trailing content %q", rest)
				}
				return b.String(), nil
			}
			b.WriteByte(s[i])
		}
		return "", errors.New("unclosed single-quoted scalar")
	}

	// Plain scalar: strip inline comment preceded by whitespace.
	for i := range len(s) {
		if s[i] == '#' && (i == 0 || s[i-1] == ' ' || s[i-1] == '\t') {
			return strings.TrimSpace(s[:i]), nil
		}
	}
	return s, nil
}

// --- Markdown link and anchor validation ---

type mdLink struct {
	line   int
	target string
}

func validateLinks(root string, files []string) (int, []error) {
	headingCache := make(map[string]map[string]struct{})
	loadHeadings := func(relPath string) (map[string]struct{}, error) {
		if h, ok := headingCache[relPath]; ok {
			return h, nil
		}
		data, err := os.ReadFile(filepath.Join(root, relPath))
		if err != nil {
			return nil, err
		}
		h := extractHeadingAnchors(normalizeNewlines(string(data)))
		headingCache[relPath] = h
		return h, nil
	}

	var errs []error
	checked := 0
	for _, relFile := range files {
		data, err := os.ReadFile(filepath.Join(root, relFile))
		if err != nil {
			errs = append(errs, fmt.Errorf("read %s: %w", relFile, err))
			continue
		}
		content := normalizeNewlines(string(data))
		headingCache[relFile] = extractHeadingAnchors(content)

		for _, link := range extractMarkdownLinks(content) {
			if isExternalTarget(link.target) {
				continue
			}
			checked++
			if err := verifyInternalLink(root, relFile, link, loadHeadings); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return checked, errs
}

func verifyInternalLink(
	root, sourceFile string,
	link mdLink,
	loadHeadings func(string) (map[string]struct{}, error),
) error {
	pathPart, fragment, hasFragment := strings.Cut(link.target, "#")
	pathPart, _, _ = strings.Cut(pathPart, "?")
	if unescaped, err := url.PathUnescape(pathPart); err == nil {
		pathPart = unescaped
	}

	if pathPart == "" && fragment == "" {
		return fmt.Errorf("%s:%d: empty link target %q", sourceFile, link.line, link.target)
	}

	targetRel := sourceFile
	if pathPart != "" {
		if strings.HasPrefix(pathPart, "/") {
			return fmt.Errorf("%s:%d: absolute link path %q is not a valid relative target", sourceFile, link.line, link.target)
		}
		targetRel = filepath.Clean(filepath.Join(filepath.Dir(sourceFile), pathPart))
		if targetRel == ".." || strings.HasPrefix(targetRel, ".."+string(filepath.Separator)) {
			return fmt.Errorf("%s:%d: link target %q escapes repository root", sourceFile, link.line, link.target)
		}
		if _, err := os.Stat(filepath.Join(root, targetRel)); err != nil {
			return fmt.Errorf("%s:%d: broken link target %q (%s does not exist)", sourceFile, link.line, link.target, targetRel)
		}
	}

	if hasFragment && fragment != "" && strings.HasSuffix(strings.ToLower(targetRel), ".md") {
		if unescaped, err := url.PathUnescape(fragment); err == nil {
			fragment = unescaped
		}
		anchors, err := loadHeadings(targetRel)
		if err != nil {
			return fmt.Errorf("%s:%d: read link target %s: %w", sourceFile, link.line, targetRel, err)
		}
		if _, ok := anchors[strings.ToLower(fragment)]; !ok {
			return fmt.Errorf("%s:%d: broken anchor %q in %s", sourceFile, link.line, link.target, targetRel)
		}
	}
	return nil
}

func isExternalTarget(target string) bool {
	lower := strings.ToLower(target)
	for _, prefix := range []string{"http://", "https://", "mailto:", "tel:", "ftp://", "data:"} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

func extractHeadingAnchors(content string) map[string]struct{} {
	anchors := make(map[string]struct{})
	counts := make(map[string]int)

	for _, line := range nonCodeLines(content) {
		heading, ok := parseATXHeading(line.text)
		if !ok {
			continue
		}
		base := githubSlug(heading)
		if base == "" {
			continue
		}
		slug := base
		if n := counts[base]; n > 0 {
			slug = fmt.Sprintf("%s-%d", base, n)
		}
		counts[base]++
		anchors[slug] = struct{}{}
	}
	return anchors
}

func parseATXHeading(line string) (string, bool) {
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > 3 {
		return "", false
	}
	hashes := 0
	for hashes < len(trimmed) && trimmed[hashes] == '#' {
		hashes++
	}
	if hashes == 0 || hashes > 6 {
		return "", false
	}
	rest := trimmed[hashes:]
	if rest != "" && rest[0] != ' ' && rest[0] != '\t' {
		return "", false
	}
	rest = strings.TrimSpace(rest)
	// Strip optional closing ATX hashes preceded by space/tab.
	if stripped := strings.TrimRight(rest, "#"); len(stripped) < len(rest) {
		if stripped == "" || stripped[len(stripped)-1] == ' ' || stripped[len(stripped)-1] == '\t' {
			rest = strings.TrimSpace(stripped)
		}
	}
	return rest, true
}

func githubSlug(heading string) string {
	plain := stripInlineMarkdown(heading)
	var b strings.Builder
	for _, r := range strings.ToLower(plain) {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r), r == '-', r == '_':
			b.WriteRune(r)
		case r == ' ':
			b.WriteByte('-')
		}
	}
	return b.String()
}

func stripInlineMarkdown(s string) string {
	// Replace inline links [label](url) with label, and drop backticks/emphasis markers.
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == '`' {
			i++
			continue
		}
		if s[i] == '[' {
			if closeIdx := strings.IndexByte(s[i+1:], ']'); closeIdx >= 0 {
				after := i + 1 + closeIdx + 1
				if after < len(s) && s[after] == '(' {
					if parenEnd := strings.IndexByte(s[after+1:], ')'); parenEnd >= 0 {
						b.WriteString(s[i+1 : i+1+closeIdx])
						i = after + 1 + parenEnd + 1
						continue
					}
				}
			}
		}
		if s[i] == '*' {
			i++
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

func extractMarkdownLinks(content string) []mdLink {
	var links []mdLink
	for _, line := range nonCodeLines(content) {
		masked := maskInlineCode(line.text)
		links = append(links, scanInlineLinks(masked, line.num)...)
		if refTarget, ok := parseReferenceLinkDef(masked); ok {
			links = append(links, mdLink{line: line.num, target: refTarget})
		}
	}
	return links
}

func maskInlineCode(s string) string {
	buf := []byte(s)
	for i := 0; i < len(buf); {
		if buf[i] != '`' {
			i++
			continue
		}
		ticks := 0
		for i+ticks < len(buf) && buf[i+ticks] == '`' {
			ticks++
		}
		delim := strings.Repeat("`", ticks)
		end := strings.Index(string(buf[i+ticks:]), delim)
		if end < 0 {
			i += ticks
			continue
		}
		spanEnd := i + ticks + end + ticks
		for j := i; j < spanEnd; j++ {
			buf[j] = ' '
		}
		i = spanEnd
	}
	return string(buf)
}

func scanInlineLinks(line string, lineNum int) []mdLink {
	var links []mdLink
	for i := 0; i < len(line); {
		if line[i] != '[' || (i > 0 && line[i-1] == '\\') {
			i++
			continue
		}
		closeBracket := findMatchingBracket(line, i)
		if closeBracket < 0 || closeBracket+1 >= len(line) || line[closeBracket+1] != '(' {
			i++
			continue
		}
		target, closeParen, ok := parseLinkDestination(line, closeBracket+1)
		if !ok {
			i = closeBracket + 1
			continue
		}
		if target != "" {
			links = append(links, mdLink{line: lineNum, target: target})
		}
		i = closeParen + 1
	}
	return links
}

func findMatchingBracket(s string, open int) int {
	depth := 0
	for i := open; i < len(s); i++ {
		if s[i] == '\\' {
			i++
			continue
		}
		switch s[i] {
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

func parseLinkDestination(s string, openParen int) (string, int, bool) {
	i := openParen + 1
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	if i >= len(s) {
		return "", -1, false
	}
	if s[i] == '<' {
		endAngle := strings.IndexByte(s[i+1:], '>')
		if endAngle < 0 {
			return "", -1, false
		}
		target := s[i+1 : i+1+endAngle]
		closeParen := strings.IndexByte(s[i+1+endAngle+1:], ')')
		if closeParen < 0 {
			return "", -1, false
		}
		return strings.TrimSpace(target), i + 1 + endAngle + 1 + closeParen, true
	}

	start := i
	parenDepth := 1
	endTarget := -1
	for i < len(s) {
		c := s[i]
		if c == '\\' && i+1 < len(s) {
			i += 2
			continue
		}
		if c == '(' {
			parenDepth++
		} else if c == ')' {
			parenDepth--
			if parenDepth == 0 {
				if endTarget == -1 {
					endTarget = i
				}
				return strings.TrimSpace(s[start:endTarget]), i, true
			}
		} else if (c == ' ' || c == '\t') && endTarget == -1 {
			endTarget = i
		}
		i++
	}
	return "", -1, false
}

func parseReferenceLinkDef(line string) (string, bool) {
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > 3 || !strings.HasPrefix(trimmed, "[") {
		return "", false
	}
	closeIdx := strings.Index(trimmed, "]:")
	if closeIdx <= 1 {
		return "", false
	}
	rest := strings.TrimSpace(trimmed[closeIdx+2:])
	if rest == "" {
		return "", false
	}
	if strings.HasPrefix(rest, "<") {
		if target, _, ok := strings.Cut(rest[1:], ">"); ok {
			return strings.TrimSpace(target), true
		}
		return "", false
	}
	target, _, _ := strings.Cut(rest, " ")
	target, _, _ = strings.Cut(target, "\t")
	return strings.TrimSpace(target), target != ""
}

type numberedLine struct {
	num  int
	text string
}

func nonCodeLines(content string) []numberedLine {
	lines := strings.Split(content, "\n")
	start := 0
	if len(lines) > 0 && strings.TrimRight(lines[0], " \t") == "---" {
		for i := 1; i < len(lines); i++ {
			t := strings.TrimRight(lines[i], " \t")
			if t == "---" || t == "..." {
				start = i + 1
				break
			}
		}
	}

	var out []numberedLine
	var fenceChar byte
	fenceLen := 0
	for i := start; i < len(lines); i++ {
		line := lines[i]
		if fc, fl, _, ok := parseFenceOpen(line); fenceLen == 0 && ok {
			fenceChar = fc
			fenceLen = fl
			continue
		}
		if fenceLen > 0 {
			if isFenceClose(line, fenceChar, fenceLen) {
				fenceChar = 0
				fenceLen = 0
			}
			continue
		}
		out = append(out, numberedLine{num: i + 1, text: line})
	}
	return out
}

func parseFenceOpen(line string) (char byte, length int, info string, ok bool) {
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > 3 || len(trimmed) < 3 {
		return 0, 0, "", false
	}
	c := trimmed[0]
	if c != '`' && c != '~' {
		return 0, 0, "", false
	}
	n := 0
	for n < len(trimmed) && trimmed[n] == c {
		n++
	}
	if n < 3 {
		return 0, 0, "", false
	}
	info = strings.TrimSpace(trimmed[n:])
	if c == '`' && strings.ContainsRune(info, '`') {
		return 0, 0, "", false
	}
	return c, n, info, true
}

func isFenceClose(line string, fenceChar byte, fenceLen int) bool {
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > 3 {
		return false
	}
	n := 0
	for n < len(trimmed) && trimmed[n] == fenceChar {
		n++
	}
	if n < fenceLen {
		return false
	}
	return strings.TrimSpace(trimmed[n:]) == ""
}

// --- Go fenced code block syntax validation ---

type codeBlock struct {
	lang      string
	startLine int
	code      string
}

func validateGoBlocks(root string, files []string) (int, []error) {
	var errs []error
	total := 0
	for _, relFile := range files {
		data, err := os.ReadFile(filepath.Join(root, relFile))
		if err != nil {
			errs = append(errs, fmt.Errorf("read %s: %w", relFile, err))
			continue
		}
		blocks, err := extractGoCodeBlocks(relFile, normalizeNewlines(string(data)))
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, blk := range blocks {
			total++
			if err := verifyGoSnippet(relFile, blk.startLine, blk.code); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return total, errs
}

func extractGoCodeBlocks(file, content string) ([]codeBlock, error) {
	lines := strings.Split(content, "\n")
	var blocks []codeBlock

	var fenceChar byte
	fenceLen := 0
	fenceOpenLine := 0
	var current codeBlock
	var body []string

	for i, line := range lines {
		if fenceLen == 0 {
			if fc, fl, info, ok := parseFenceOpen(line); ok {
				fenceChar = fc
				fenceLen = fl
				fenceOpenLine = i + 1
				lang := ""
				if fields := strings.Fields(info); len(fields) > 0 {
					lang = strings.ToLower(fields[0])
				}
				current = codeBlock{lang: lang, startLine: i + 2}
				body = nil
			}
			continue
		}
		if isFenceClose(line, fenceChar, fenceLen) {
			if current.lang == "go" {
				current.code = strings.Join(body, "\n")
				blocks = append(blocks, current)
			}
			fenceChar = 0
			fenceLen = 0
			continue
		}
		body = append(body, line)
	}
	if fenceLen != 0 {
		return nil, fmt.Errorf("%s:%d: unclosed code fence", file, fenceOpenLine)
	}
	return blocks, nil
}

func verifyGoSnippet(file string, startLine int, raw string) error {
	src := normalizeSnippetEllipses(raw)
	if strings.TrimSpace(src) == "" {
		return nil
	}

	if startsWithPackage(src) {
		if err := parseGoSource(file, src); err != nil {
			return fmt.Errorf("%s:%d: Go syntax error: %w", file, startLine, err)
		}
		return nil
	}

	// Attempt 1: package-level declarations.
	pkgErr := parseGoSource(file, "package snippet\n"+src+"\n")
	if pkgErr == nil {
		return nil
	}

	// Attempt 2: function-body statements.
	stmtErr := parseGoSource(file, "package snippet\nfunc _() {\n"+src+"\n}\n")
	if stmtErr == nil {
		return nil
	}

	// Attempt 3: mixed declarations (imports, funcs, types) and statements.
	imports, decls, stmts, ok := partitionTopLevelItems(src)
	if ok {
		if parseGoSource(file, assembleMixed(imports, decls, stmts)) == nil {
			return nil
		}

		// Attempt 4: documentation cheat-sheet lines containing comma-separated expressions.
		if rewritten, changed := wrapExprListItems(stmts); changed {
			if parseGoSource(file, assembleMixed(imports, decls, rewritten)) == nil {
				return nil
			}
		}
	}

	reportErr := stmtErr
	if startsWithDecl(src) {
		reportErr = pkgErr
	}
	return fmt.Errorf("%s:%d: Go syntax error: %w", file, startLine, reportErr)
}

func parseGoSource(filename, src string) error {
	fset := token.NewFileSet()
	_, err := parser.ParseFile(fset, filename, src, parser.SkipObjectResolution)
	return err
}

func firstToken(src string) token.Token {
	fset := token.NewFileSet()
	file := fset.AddFile("", fset.Base(), len(src))
	var s scanner.Scanner
	s.Init(file, []byte(src), nil, 0)
	_, tok, _ := s.Scan()
	return tok
}

func startsWithPackage(src string) bool {
	return firstToken(src) == token.PACKAGE
}

func startsWithDecl(src string) bool {
	switch firstToken(src) {
	case token.IMPORT, token.FUNC, token.TYPE, token.VAR, token.CONST:
		return true
	}
	return false
}

// normalizeSnippetEllipses replaces prose ellipsis placeholders (`...` on its own line
// and `{ ... }` empty-body placeholders) while leaving Go variadic `...` intact.
func normalizeSnippetEllipses(src string) string {
	lines := strings.Split(src, "\n")
	for i, line := range lines {
		if strings.TrimSpace(line) == "..." {
			lines[i] = "// ..."
		}
	}
	joined := strings.Join(lines, "\n")
	return replaceBraceEllipses(joined)
}

func replaceBraceEllipses(src string) string {
	fset := token.NewFileSet()
	file := fset.AddFile("", fset.Base(), len(src))
	var s scanner.Scanner
	s.Init(file, []byte(src), nil, 0)

	type tokInfo struct {
		pos token.Pos
		tok token.Token
	}
	var toks []tokInfo
	for {
		pos, tok, _ := s.Scan()
		if tok == token.EOF {
			break
		}
		toks = append(toks, tokInfo{pos: pos, tok: tok})
	}

	type span struct{ start, end int }
	var spans []span
	for i := 0; i+2 < len(toks); i++ {
		if toks[i].tok == token.LBRACE &&
			toks[i+1].tok == token.ELLIPSIS &&
			toks[i+2].tok == token.RBRACE {
			start := file.Offset(toks[i].pos)
			end := file.Offset(toks[i+2].pos) + 1
			spans = append(spans, span{start: start, end: end})
			i += 2
		}
	}
	if len(spans) == 0 {
		return src
	}

	var b strings.Builder
	prev := 0
	for _, sp := range spans {
		b.WriteString(src[prev:sp.start])
		b.WriteString("{}")
		prev = sp.end
	}
	b.WriteString(src[prev:])
	return b.String()
}

type snippetItem struct {
	text string
	toks []scannedToken
}

type scannedToken struct {
	tok   token.Token
	depth int
}

func partitionTopLevelItems(src string) (imports, decls []string, stmts []snippetItem, ok bool) {
	fset := token.NewFileSet()
	file := fset.AddFile("", fset.Base(), len(src))
	var s scanner.Scanner
	scanErrors := 0
	s.Init(file, []byte(src), func(token.Position, string) { scanErrors++ }, 0)

	type rawTok struct {
		offset int
		tok    token.Token
		lit    string
	}
	var toks []rawTok
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}
		toks = append(toks, rawTok{offset: file.Offset(pos), tok: tok, lit: lit})
	}
	if scanErrors > 0 {
		return nil, nil, nil, false
	}

	var items []snippetItem
	depth := 0
	itemStart := 0
	var curToks []scannedToken

	flush := func(endOffset int) {
		if len(curToks) == 0 {
			itemStart = endOffset
			return
		}
		text := strings.TrimSpace(src[itemStart:endOffset])
		if text != "" {
			items = append(items, snippetItem{text: text, toks: curToks})
		}
		curToks = nil
		itemStart = endOffset
	}

	for _, rt := range toks {
		if rt.tok == token.SEMICOLON && depth == 0 {
			endOffset := rt.offset
			if rt.lit == ";" {
				endOffset++
			}
			flush(endOffset)
			continue
		}
		switch rt.tok {
		case token.LPAREN, token.LBRACE, token.LBRACK:
			curToks = append(curToks, scannedToken{tok: rt.tok, depth: depth})
			depth++
		case token.RPAREN, token.RBRACE, token.RBRACK:
			depth--
			if depth < 0 {
				return nil, nil, nil, false
			}
			curToks = append(curToks, scannedToken{tok: rt.tok, depth: depth})
		default:
			curToks = append(curToks, scannedToken{tok: rt.tok, depth: depth})
		}
	}
	if depth != 0 {
		return nil, nil, nil, false
	}
	flush(len(src))

	for _, item := range items {
		switch classifyItem(item.toks) {
		case itemImport:
			imports = append(imports, item.text)
		case itemDecl:
			decls = append(decls, item.text)
		default:
			stmts = append(stmts, item)
		}
	}
	return imports, decls, stmts, true
}

type itemKind int

const (
	itemStmt itemKind = iota
	itemImport
	itemDecl
)

func classifyItem(toks []scannedToken) itemKind {
	if len(toks) == 0 {
		return itemStmt
	}
	switch toks[0].tok {
	case token.IMPORT:
		return itemImport
	case token.TYPE, token.VAR, token.CONST:
		return itemDecl
	case token.FUNC:
		if isFuncDecl(toks) {
			return itemDecl
		}
	}
	return itemStmt
}

func isFuncDecl(toks []scannedToken) bool {
	if len(toks) < 2 || toks[0].tok != token.FUNC {
		return false
	}
	if toks[1].tok == token.IDENT {
		return true
	}
	if toks[1].tok != token.LPAREN {
		return false
	}
	// Method declaration: `func (<recv>) Name(` or `func (<recv>) Name[...](`.
	for i := 2; i < len(toks); i++ {
		if toks[i].tok == token.RPAREN && toks[i].depth == 0 {
			if i+2 < len(toks) && toks[i+1].tok == token.IDENT &&
				(toks[i+2].tok == token.LPAREN || toks[i+2].tok == token.LBRACK) &&
				toks[len(toks)-1].tok != token.RPAREN {
				return true
			}
			return false
		}
	}
	return false
}

func wrapExprListItems(stmts []snippetItem) ([]snippetItem, bool) {
	out := make([]snippetItem, len(stmts))
	changed := false
	for i, item := range stmts {
		if isCommaExprList(item.toks) {
			out[i] = snippetItem{text: "_ = []any{" + item.text + "}"}
			changed = true
		} else {
			out[i] = item
		}
	}
	return out, changed
}

func isCommaExprList(toks []scannedToken) bool {
	hasComma := false
	for _, t := range toks {
		if t.depth != 0 {
			continue
		}
		switch t.tok {
		case token.COMMA:
			hasComma = true
		case token.DEFINE, token.ASSIGN, token.ADD_ASSIGN, token.SUB_ASSIGN,
			token.MUL_ASSIGN, token.QUO_ASSIGN, token.REM_ASSIGN,
			token.AND_ASSIGN, token.OR_ASSIGN, token.XOR_ASSIGN,
			token.SHL_ASSIGN, token.SHR_ASSIGN, token.AND_NOT_ASSIGN,
			token.ARROW, token.COLON,
			token.FOR, token.IF, token.SWITCH, token.SELECT, token.RETURN,
			token.GO, token.DEFER, token.VAR, token.CONST, token.TYPE,
			token.FUNC, token.CASE, token.DEFAULT, token.BREAK, token.CONTINUE,
			token.GOTO, token.FALLTHROUGH, token.RANGE:
			return false
		}
	}
	return hasComma
}

func assembleMixed(imports, decls []string, stmts []snippetItem) string {
	var b strings.Builder
	b.WriteString("package snippet\n")
	for _, imp := range imports {
		b.WriteString(imp)
		b.WriteByte('\n')
	}
	for _, decl := range decls {
		b.WriteString(decl)
		b.WriteByte('\n')
	}
	if len(stmts) > 0 {
		b.WriteString("func _() {\n")
		for _, stmt := range stmts {
			b.WriteString(stmt.text)
			b.WriteByte('\n')
		}
		b.WriteString("}\n")
	}
	return b.String()
}
