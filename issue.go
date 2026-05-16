package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	StatusInProgress = "in-progress"
	StatusCompleted  = "completed"
)

var validStatuses = []string{StatusInProgress, StatusCompleted}

type Issue struct {
	ID        int
	Name      string
	Status    string
	Tags      []string
	BlockedBy []int
	Body      string
	Path      string
}

func isValidStatus(s string) bool {
	for _, v := range validStatuses {
		if v == s {
			return true
		}
	}
	return false
}

var slugRegex = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(name string) string {
	s := strings.ToLower(name)
	s = slugRegex.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		s = "issue"
	}
	return s
}

func ensureDir(dir string) error {
	return os.MkdirAll(dir, 0o755)
}

// LoadIssues reads every *.md file in dir whose name starts with an integer ID.
func LoadIssues(dir string) ([]*Issue, error) {
	if err := ensureDir(dir); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var issues []*Issue
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		iss, err := LoadIssue(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "warning: skipping %s: %v\n", e.Name(), err)
			continue
		}
		issues = append(issues, iss)
	}
	sort.Slice(issues, func(i, j int) bool { return issues[i].ID < issues[j].ID })
	return issues, nil
}

func LoadIssue(path string) (*Issue, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)

	if !scanner.Scan() || strings.TrimSpace(scanner.Text()) != "---" {
		return nil, fmt.Errorf("missing frontmatter opener")
	}

	iss := &Issue{Path: path}
	inFrontmatter := true
	var body strings.Builder
	for scanner.Scan() {
		line := scanner.Text()
		if inFrontmatter {
			if strings.TrimSpace(line) == "---" {
				inFrontmatter = false
				continue
			}
			if err := applyFrontmatterLine(iss, line); err != nil {
				return nil, err
			}
			continue
		}
		body.WriteString(line)
		body.WriteString("\n")
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if inFrontmatter {
		return nil, fmt.Errorf("missing frontmatter closer")
	}
	iss.Body = strings.TrimRight(body.String(), "\n")
	if iss.ID == 0 {
		return nil, fmt.Errorf("missing id")
	}
	if iss.Name == "" {
		return nil, fmt.Errorf("missing name")
	}
	if iss.Status == "" {
		return nil, fmt.Errorf("missing status")
	}
	return iss, nil
}

func applyFrontmatterLine(iss *Issue, line string) error {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return nil
	}
	idx := strings.Index(line, ":")
	if idx == -1 {
		return fmt.Errorf("bad frontmatter line: %q", line)
	}
	key := strings.TrimSpace(line[:idx])
	value := strings.TrimSpace(line[idx+1:])
	switch key {
	case "id":
		n, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("bad id %q: %w", value, err)
		}
		iss.ID = n
	case "name":
		iss.Name = unquote(value)
	case "status":
		iss.Status = unquote(value)
	case "tags":
		iss.Tags = parseStringList(value)
	case "blocked_by":
		ints, err := parseIntList(value)
		if err != nil {
			return fmt.Errorf("bad blocked_by: %w", err)
		}
		iss.BlockedBy = ints
	default:
		return fmt.Errorf("unknown frontmatter key %q", key)
	}
	return nil
}

func unquote(s string) string {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}
	return s
}

func parseStringList(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" || s == "[]" {
		return nil
	}
	s = strings.TrimPrefix(s, "[")
	s = strings.TrimSuffix(s, "]")
	parts := strings.Split(s, ",")
	var out []string
	for _, p := range parts {
		v := strings.TrimSpace(p)
		if v == "" {
			continue
		}
		out = append(out, unquote(v))
	}
	return out
}

func parseIntList(s string) ([]int, error) {
	parts := parseStringList(s)
	var out []int
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil, fmt.Errorf("not an integer: %q", p)
		}
		out = append(out, n)
	}
	return out, nil
}

func formatStringList(items []string) string {
	if len(items) == 0 {
		return "[]"
	}
	return "[" + strings.Join(items, ", ") + "]"
}

func formatIntList(items []int) string {
	if len(items) == 0 {
		return "[]"
	}
	parts := make([]string, len(items))
	for i, n := range items {
		parts[i] = strconv.Itoa(n)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func (i *Issue) Filename() string {
	return fmt.Sprintf("%d-%s.md", i.ID, slugify(i.Name))
}

func (i *Issue) Render() string {
	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "id: %d\n", i.ID)
	fmt.Fprintf(&b, "name: %s\n", i.Name)
	fmt.Fprintf(&b, "status: %s\n", i.Status)
	fmt.Fprintf(&b, "tags: %s\n", formatStringList(i.Tags))
	fmt.Fprintf(&b, "blocked_by: %s\n", formatIntList(i.BlockedBy))
	b.WriteString("---\n")
	if i.Body != "" {
		b.WriteString("\n")
		b.WriteString(i.Body)
		if !strings.HasSuffix(i.Body, "\n") {
			b.WriteString("\n")
		}
	}
	return b.String()
}

// Save writes the issue to its Path (or to dir/Filename() if Path is empty).
func (i *Issue) Save(dir string) error {
	if err := ensureDir(dir); err != nil {
		return err
	}
	if i.Path == "" {
		i.Path = filepath.Join(dir, i.Filename())
	}
	return os.WriteFile(i.Path, []byte(i.Render()), 0o644)
}

func NextID(issues []*Issue) int {
	max := 0
	for _, iss := range issues {
		if iss.ID > max {
			max = iss.ID
		}
	}
	return max + 1
}
