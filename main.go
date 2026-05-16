package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
)

const defaultDir = "issues"

func main() {
	if len(os.Args) < 2 {
		printHelp()
		os.Exit(1)
	}

	cmd := os.Args[1]
	args := os.Args[2:]

	switch cmd {
	case "list", "ls":
		runList(args)
	case "create", "new":
		runCreate(args)
	case "status", "set-status":
		runStatus(args)
	case "show", "view":
		runShow(args)
	case "help", "-h", "--help":
		printHelp()
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n\n", cmd)
		printHelp()
		os.Exit(1)
	}
}

func runList(args []string) {
	fs := flag.NewFlagSet("list", flag.ExitOnError)
	dir := fs.String("dir", defaultDir, "issues directory")
	status := fs.String("status", "", "filter by status (in-progress, completed)")
	tag := fs.String("tag", "", "filter by tag")
	parseFlagsInterspersed(fs, args)

	issues, err := LoadIssues(*dir)
	if err != nil {
		die("load issues: %v", err)
	}

	var filtered []*Issue
	for _, iss := range issues {
		if *status != "" && iss.Status != *status {
			continue
		}
		if *tag != "" && !containsString(iss.Tags, *tag) {
			continue
		}
		filtered = append(filtered, iss)
	}

	if len(filtered) == 0 {
		fmt.Println("no issues found")
		return
	}

	fmt.Printf("%-4s  %-12s  %-30s  %s\n", "ID", "STATUS", "NAME", "TAGS")
	fmt.Println(strings.Repeat("-", 70))
	for _, iss := range filtered {
		name := iss.Name
		if len(name) > 30 {
			name = name[:27] + "..."
		}
		fmt.Printf("%-4d  %-12s  %-30s  %s\n", iss.ID, iss.Status, name, strings.Join(iss.Tags, ", "))
	}
}

func runCreate(args []string) {
	fs := flag.NewFlagSet("create", flag.ExitOnError)
	dir := fs.String("dir", defaultDir, "issues directory")
	tags := fs.String("tags", "", "comma-separated tags")
	blockedBy := fs.String("blocked-by", "", "comma-separated issue IDs this issue is blocked by")
	body := fs.String("body", "", "issue body text")
	positionals := parseFlagsInterspersed(fs, args)

	name := strings.TrimSpace(strings.Join(positionals, " "))
	if name == "" {
		die("create: missing issue name (usage: issue-tracker create [flags] <name>)")
	}

	issues, err := LoadIssues(*dir)
	if err != nil {
		die("load issues: %v", err)
	}

	blockedIDs, err := parseIDList(*blockedBy)
	if err != nil {
		die("--blocked-by: %v", err)
	}
	for _, id := range blockedIDs {
		if !idExists(issues, id) {
			die("--blocked-by references unknown issue %d", id)
		}
	}

	iss := &Issue{
		ID:        NextID(issues),
		Name:      name,
		Status:    StatusInProgress,
		Tags:      parseTags(*tags),
		BlockedBy: blockedIDs,
		Body:      *body,
	}
	if err := iss.Save(*dir); err != nil {
		die("save issue: %v", err)
	}
	fmt.Printf("created issue #%d: %s\n", iss.ID, iss.Path)
}

func runStatus(args []string) {
	fs := flag.NewFlagSet("status", flag.ExitOnError)
	dir := fs.String("dir", defaultDir, "issues directory")
	rest := parseFlagsInterspersed(fs, args)
	if len(rest) != 2 {
		die("status: usage: issue-tracker status <id> <new-status>")
	}
	id, err := strconv.Atoi(rest[0])
	if err != nil {
		die("status: bad id %q", rest[0])
	}
	newStatus := rest[1]
	if !isValidStatus(newStatus) {
		die("status: invalid status %q (must be one of: %s)", newStatus, strings.Join(validStatuses, ", "))
	}

	issues, err := LoadIssues(*dir)
	if err != nil {
		die("load issues: %v", err)
	}
	iss := findByID(issues, id)
	if iss == nil {
		die("status: no issue with id %d", id)
	}
	iss.Status = newStatus
	if err := iss.Save(*dir); err != nil {
		die("save issue: %v", err)
	}
	fmt.Printf("issue #%d status set to %s\n", iss.ID, iss.Status)
}

func runShow(args []string) {
	fs := flag.NewFlagSet("show", flag.ExitOnError)
	dir := fs.String("dir", defaultDir, "issues directory")
	rest := parseFlagsInterspersed(fs, args)
	if len(rest) != 1 {
		die("show: usage: issue-tracker show <id>")
	}
	id, err := strconv.Atoi(rest[0])
	if err != nil {
		die("show: bad id %q", rest[0])
	}
	issues, err := LoadIssues(*dir)
	if err != nil {
		die("load issues: %v", err)
	}
	iss := findByID(issues, id)
	if iss == nil {
		die("show: no issue with id %d", id)
	}
	fmt.Printf("ID:         %d\n", iss.ID)
	fmt.Printf("Name:       %s\n", iss.Name)
	fmt.Printf("Status:     %s\n", iss.Status)
	fmt.Printf("Tags:       %s\n", strings.Join(iss.Tags, ", "))
	fmt.Printf("Blocked by: %s\n", joinInts(iss.BlockedBy))
	fmt.Printf("File:       %s\n", iss.Path)
	if iss.Body != "" {
		fmt.Println()
		fmt.Println(iss.Body)
	}
}

func printHelp() {
	fmt.Print(`issue-tracker - a tiny markdown-backed issue tracker

USAGE:
  issue-tracker <command> [flags] [args]

COMMANDS:
  list                      List issues (alias: ls)
    --dir <path>            Issues directory (default: ./issues)
    --status <status>       Filter by status (in-progress, completed)
    --tag <tag>             Filter by tag

  create <name>             Create a new issue (alias: new)
    --dir <path>            Issues directory (default: ./issues)
    --tags <a,b,c>          Comma-separated tags
    --blocked-by <1,2,3>    Comma-separated IDs this issue waits on
    --body <text>           Issue body

  status <id> <status>      Set an issue's status (alias: set-status)
    --dir <path>            Issues directory (default: ./issues)

  show <id>                 Show full details for an issue (alias: view)
    --dir <path>            Issues directory (default: ./issues)

  help                      Print this help

STATUSES:
  in-progress, completed

ISSUE FILE FORMAT:
  Markdown file named "<id>-<slug>.md" with YAML-like frontmatter:

    ---
    id: 1
    name: Example issue
    status: in-progress
    tags: [bug, urgent]
    blocked_by: [2, 3]
    ---

    Optional body text in markdown.
`)
}

// parseFlagsInterspersed parses flags from args while collecting positional
// arguments that may appear before, between, or after flags. The stdlib flag
// package stops at the first non-flag token; this wraps it to keep going.
func parseFlagsInterspersed(fs *flag.FlagSet, args []string) []string {
	var positionals []string
	for len(args) > 0 {
		if err := fs.Parse(args); err != nil {
			os.Exit(2)
		}
		args = fs.Args()
		if len(args) > 0 {
			positionals = append(positionals, args[0])
			args = args[1:]
		}
	}
	return positionals
}

func die(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "error: "+format+"\n", args...)
	os.Exit(1)
}

func parseTags(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	var out []string
	for _, p := range parts {
		v := strings.TrimSpace(p)
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

func parseIDList(s string) ([]int, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	parts := strings.Split(s, ",")
	var out []int
	for _, p := range parts {
		v := strings.TrimSpace(p)
		if v == "" {
			continue
		}
		n, err := strconv.Atoi(v)
		if err != nil {
			return nil, fmt.Errorf("not an integer: %q", v)
		}
		out = append(out, n)
	}
	return out, nil
}

func containsString(haystack []string, needle string) bool {
	for _, h := range haystack {
		if h == needle {
			return true
		}
	}
	return false
}

func findByID(issues []*Issue, id int) *Issue {
	for _, iss := range issues {
		if iss.ID == id {
			return iss
		}
	}
	return nil
}

func idExists(issues []*Issue, id int) bool {
	return findByID(issues, id) != nil
}

func joinInts(ids []int) string {
	if len(ids) == 0 {
		return ""
	}
	parts := make([]string, len(ids))
	for i, n := range ids {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, ", ")
}
