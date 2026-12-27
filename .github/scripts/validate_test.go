package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateFrontmatter(t *testing.T) {
	valid := `---
name: go-latest-version
description: >
  Enforces modern Go standards.
license: Apache-2.0
metadata:
  author: FumingPower3925
  version: "2.0"
  go-versions: "1.22, 1.23, 1.24, 1.25, 1.26, 1.27"
---
# Body
`
	if err := validateFrontmatter(valid); err != nil {
		t.Fatalf("expected valid frontmatter, got %v", err)
	}

	cases := []struct {
		name string
		doc  string
	}{
		{
			name: "wrong name",
			doc:  strings.Replace(valid, "go-latest-version", "other-skill", 1),
		},
		{
			name: "missing description",
			doc:  "---\nname: go-latest-version\nlicense: Apache-2.0\nmetadata:\n  version: \"2.0\"\n  go-versions: \"1.27\"\n---\n",
		},
		{
			name: "missing license",
			doc:  "---\nname: go-latest-version\ndescription: ok\nmetadata:\n  version: \"2.0\"\n  go-versions: \"1.27\"\n---\n",
		},
		{
			name: "missing metadata version",
			doc:  "---\nname: go-latest-version\ndescription: ok\nlicense: Apache-2.0\nmetadata:\n  go-versions: \"1.27\"\n---\n",
		},
		{
			name: "missing metadata go-versions",
			doc:  "---\nname: go-latest-version\ndescription: ok\nlicense: Apache-2.0\nmetadata:\n  version: \"2.0\"\n---\n",
		},
		{
			name: "missing closing delimiter",
			doc:  "---\nname: go-latest-version\n",
		},
		{
			name: "unclosed quote",
			doc:  "---\nname: go-latest-version\ndescription: \"oops\nlicense: Apache-2.0\nmetadata:\n  version: \"2.0\"\n  go-versions: \"1.27\"\n---\n",
		},
		{
			name: "tab indentation",
			doc:  "---\nname: go-latest-version\ndescription: ok\nlicense: Apache-2.0\nmetadata:\n\tversion: \"2.0\"\n\tgo-versions: \"1.27\"\n---\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateFrontmatter(tc.doc); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

func TestGithubSlug(t *testing.T) {
	cases := []struct {
		heading string
		want    string
	}{
		{"Function type inference everywhere", "function-type-inference-everywhere"},
		{"HTTP routing (1.22+)", "http-routing-122"},
		{"Structured logging (1.24+ .. 1.26+)", "structured-logging-124--126"},
		{"Toolchain", "toolchain"},
		{"Platforms and toolchain support", "platforms-and-toolchain-support"},
	}
	for _, tc := range cases {
		if got := githubSlug(tc.heading); got != tc.want {
			t.Errorf("githubSlug(%q) = %q, want %q", tc.heading, got, tc.want)
		}
	}
}

func TestValidateLinks(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "references"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(rel, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, rel), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	write("README.md", "[ext](https://example.com) [skill](SKILL.md)\n`[ignored](missing.md)`\n")
	write("SKILL.md", "# Title\n\n## HTTP routing (1.22+)\n\n[ref](references/A.md#section-one)\n")
	write("references/A.md", "# A\n\n## Section One\n\n[back](../SKILL.md#http-routing-122)\n")

	count, errs := validateLinks(dir, []string{"README.md", "SKILL.md", filepath.Join("references", "A.md")})
	if len(errs) > 0 {
		t.Fatalf("unexpected link errors: %v", errs)
	}
	if count != 3 {
		t.Fatalf("expected 3 checked links, got %d", count)
	}

	write("SKILL.md", "# Title\n\n[missing](references/NOPE.md)\n[bad-anchor](references/A.md#nonexistent)\n[empty](#)\n")
	_, errs = validateLinks(dir, []string{"SKILL.md"})
	if len(errs) != 3 {
		t.Fatalf("expected 3 link errors, got %d: %v", len(errs), errs)
	}
}

func TestLineCountAndUnclosedFence(t *testing.T) {
	if got := countLines(strings.Repeat("line\n", 500)); got != 500 {
		t.Fatalf("countLines = %d, want 500", got)
	}
	if _, err := extractGoCodeBlocks("test.md", "```go\nx := 1\n"); err == nil {
		t.Fatal("expected error for unclosed code fence, got nil")
	}
}

func TestVerifyGoSnippet(t *testing.T) {
	validSnippets := []struct {
		name string
		code string
	}{
		{
			name: "generic method with usage",
			code: "type List[E any] []E\nfunc (l List[E]) Apply[F any](f func(E) F) List[F] { return nil }\nnames := List[int]{1}.Apply(f)\n",
		},
		{
			name: "import plus statements",
			code: "import \"uuid\"\nid := uuid.New()\n",
		},
		{
			name: "ellipsis placeholders",
			code: "func f() {\n\tfor v := range xs { ... }\n\t...\n}\n",
		},
		{
			name: "comma-separated expression list",
			code: "maps.All(m), maps.Keys(m), maps.Values(m)\n",
		},
		{
			name: "variadic ellipsis preserved",
			code: "logger.Info(\"req\", slog.GroupAttrs(\"http\", attrs...))\n",
		},
	}

	for _, tc := range validSnippets {
		t.Run("valid/"+tc.name, func(t *testing.T) {
			if err := verifyGoSnippet("test.md", 1, tc.code); err != nil {
				t.Fatalf("expected valid snippet, got %v", err)
			}
		})
	}

	invalidSnippets := []struct {
		name string
		code string
	}{
		{
			name: "unclosed paren",
			code: "x := foo(1, 2\n",
		},
		{
			name: "incomplete expression",
			code: "x := 1 +\n",
		},
		{
			name: "broken func signature",
			code: "func bad(a int { return }\n",
		},
		{
			name: "malformed comma list",
			code: "maps.All(m), , maps.Keys(m)\n",
		},
	}

	for _, tc := range invalidSnippets {
		t.Run("invalid/"+tc.name, func(t *testing.T) {
			if err := verifyGoSnippet("test.md", 1, tc.code); err == nil {
				t.Fatalf("expected syntax error for %s, got nil", tc.name)
			}
		})
	}
}

func TestRunValidationOnRepo(t *testing.T) {
	s, errs := runValidation(filepath.Join("..", ".."))
	if len(errs) > 0 {
		t.Fatalf("repo validation failed: %v", errs)
	}
	if s.skillLines <= 0 || s.skillLines >= maxSkillLines {
		t.Fatalf("unexpected SKILL.md line count: %d", s.skillLines)
	}
	if s.links == 0 {
		t.Fatal("expected internal links to be checked")
	}
	if s.goBlocks == 0 {
		t.Fatal("expected Go code blocks to be checked")
	}
}
