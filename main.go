package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// ANSI colors
const (
	ColorReset  = "\033[0m"
	ColorBold   = "\033[1m"
	ColorDim    = "\033[2m"
	ColorDir    = "\033[1;36m"
	ColorFile   = "\033[0;37m"
	ColorSize   = "\033[0;33m"
	ColorEllipsis = "\033[2;37m"
)

type Node struct {
	Name      string  `json:"name"`
	Path      string  `json:"path"`
	IsDir     bool    `json:"is_dir"`
	Size      int64   `json:"size"`
	SizeHuman string  `json:"size_human"`
	ModTime   string  `json:"mod_time"`
	Children  []*Node `json:"children,omitempty"`
	Ellipsis  bool    `json:"ellipsis,omitempty"`
}

type Config struct {
	Root      string
	Output    string
	Depth     int
	Ignore    []string
	NoIgnore  bool
	NoColor   bool
	MaxFiles  int
	Focus     string
}

func main() {
	cfg := parseFlags()

	root, err := filepath.Abs(cfg.Root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error resolving root: %v\n", err)
		os.Exit(1)
	}
	cfg.Root = root

	if cfg.Focus != "" {
		focusAbs, err := filepath.Abs(filepath.Join(cfg.Root, cfg.Focus))
		if err == nil {
			cfg.Focus = focusAbs
		}
	}

	ignoreMatchers := buildIgnoreMatchers(cfg)

	tree := buildTree(cfg.Root, cfg.Root, 0, cfg, ignoreMatchers)
	if tree == nil {
		fmt.Fprintf(os.Stderr, "Error: could not read directory %s\n", cfg.Root)
		os.Exit(1)
	}

	if cfg.Focus != "" {
		tree = applyFocus(tree, cfg.Focus, cfg.Root)
	}

	if cfg.Output != "" {
		output := struct {
			Root        string    `json:"root"`
			GeneratedAt string    `json:"generated_at"`
			Focus       string    `json:"focus,omitempty"`
			Tree        *Node     `json:"tree"`
		}{
			Root:        cfg.Root,
			GeneratedAt: time.Now().Format(time.RFC3339),
			Focus:       cfg.Focus,
			Tree:        tree,
		}
		data, err := json.MarshalIndent(output, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error marshaling JSON: %v\n", err)
			os.Exit(1)
		}
		if err := os.WriteFile(cfg.Output, data, 0644); err != nil {
			fmt.Fprintf(os.Stderr, "Error writing output: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("JSON saved to %s\n", cfg.Output)
	}

	renderTree(tree, "", true, cfg.NoColor)
}

func parseFlags() Config {
	var cfg Config
	flag.StringVar(&cfg.Output, "o", "", "Export JSON to file")
	flag.StringVar(&cfg.Output, "output", "", "Export JSON to file")
	flag.IntVar(&cfg.Depth, "d", -1, "Max scan depth")
	flag.IntVar(&cfg.Depth, "depth", -1, "Max scan depth")
	flag.BoolVar(&cfg.NoIgnore, "no-ignore", false, "Do not read .gitignore")
	flag.BoolVar(&cfg.NoColor, "no-color", false, "Disable colored output")
	flag.IntVar(&cfg.MaxFiles, "L", 30, "Max entries per directory before folding")
	flag.IntVar(&cfg.MaxFiles, "max-files", 30, "Max entries per directory before folding")
	flag.StringVar(&cfg.Focus, "f", "", "Focus path: show only path from root to target + its subtree")
	flag.StringVar(&cfg.Focus, "focus", "", "Focus path: show only path from root to target + its subtree")

	var ignoreList stringSlice
	flag.Var(&ignoreList, "i", "Extra ignore pattern (can be used multiple times)")
	flag.Var(&ignoreList, "ignore", "Extra ignore pattern (can be used multiple times)")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s [dir] [options]\n\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "A simple server directory tree viewer.\n\n")
		fmt.Fprintf(os.Stderr, "Options:\n")
		flag.PrintDefaults()
	}

	flag.Parse()

	if len(flag.Args()) > 0 {
		cfg.Root = flag.Args()[0]
	} else {
		cfg.Root = "."
	}
	cfg.Ignore = ignoreList
	return cfg
}

type stringSlice []string

func (s *stringSlice) String() string { return strings.Join(*s, ", ") }
func (s *stringSlice) Set(value string) error {
	*s = append(*s, value)
	return nil
}

// ---- ignore matching ----

type IgnoreMatcher struct {
	patterns []string
}

func buildIgnoreMatchers(cfg Config) []*IgnoreMatcher {
	var matchers []*IgnoreMatcher
	if !cfg.NoIgnore {
		walkUpAndCollectMatchers(cfg.Root, &matchers)
	}
	if len(cfg.Ignore) > 0 {
		matchers = append(matchers, &IgnoreMatcher{patterns: cfg.Ignore})
	}
	return matchers
}

func walkUpAndCollectMatchers(start string, matchers *[]*IgnoreMatcher) {
	// Collect .gitignore from root down to start path
	// Actually we want every directory along the path from filesystem root to start
	// to apply its .gitignore rules appropriately.
	// Simplification: collect all .gitignore files on the path and in subdirectories during walk.
}

func readGitignore(dir string) *IgnoreMatcher {
	path := filepath.Join(dir, ".gitignore")
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()

	var patterns []string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		patterns = append(patterns, line)
	}
	if len(patterns) == 0 {
		return nil
	}
	return &IgnoreMatcher{patterns: patterns}
}

func (m *IgnoreMatcher) Match(name string, isDir bool) bool {
	if m == nil {
		return false
	}
	for _, p := range m.patterns {
		if matchGitignorePattern(p, name, isDir) {
			return true
		}
	}
	return false
}

func matchGitignorePattern(pattern, name string, isDir bool) bool {
	// Very simplified gitignore matching covering common cases.
	negate := false
	if strings.HasPrefix(pattern, "!") {
		negate = true
		pattern = pattern[1:]
	}
	// We only handle positive patterns here; full negation support is complex.
	if negate {
		return false
	}

	// directory-only marker
	dirOnly := false
	if strings.HasSuffix(pattern, "/") {
		dirOnly = true
		pattern = strings.TrimSuffix(pattern, "/")
	}
	if dirOnly && !isDir {
		return false
	}

	// anchored patterns
	anchored := false
	if strings.HasPrefix(pattern, "/") {
		anchored = true
		pattern = pattern[1:]
	}

	if anchored {
		// exact or prefix match from root segment
		if matched, _ := filepath.Match(pattern, name); matched {
			return true
		}
		if strings.HasPrefix(name, pattern+string(filepath.Separator)) {
			return true
		}
		return false
	}

	// unanchored: match any path component or full name
	segments := strings.Split(name, string(filepath.Separator))
	for _, seg := range segments {
		if matched, _ := filepath.Match(pattern, seg); matched {
			return true
		}
		// handle patterns like *.log
		if strings.Contains(pattern, "*") || strings.Contains(pattern, "?") {
			if matched, _ := filepath.Match(pattern, seg); matched {
				return true
			}
		}
	}
	if matched, _ := filepath.Match(pattern, name); matched {
		return true
	}
	if strings.HasPrefix(name, pattern+string(filepath.Separator)) {
		return true
	}
	return false
}

// ---- tree building ----

func buildTree(root, current string, depth int, cfg Config, parentMatchers []*IgnoreMatcher) *Node {
	info, err := os.Stat(current)
	if err != nil {
		return nil
	}

	rel, _ := filepath.Rel(root, current)
	if rel == "." {
		rel = ""
	}

	node := &Node{
		Name:      info.Name(),
		Path:      rel,
		IsDir:     info.IsDir(),
		Size:      info.Size(),
		SizeHuman: humanSize(info.Size()),
		ModTime:   info.ModTime().UTC().Format(time.RFC3339),
	}

	if !info.IsDir() {
		return node
	}

	if cfg.Depth >= 0 && depth >= cfg.Depth {
		return node
	}

	// read local .gitignore
	localMatcher := readGitignore(current)
	allMatchers := append([]*IgnoreMatcher{}, parentMatchers...)
	if localMatcher != nil {
		allMatchers = append(allMatchers, localMatcher)
	}

	entries, err := os.ReadDir(current)
	if err != nil {
		return node
	}

	var children []*Node
	for _, entry := range entries {
		name := entry.Name()
		if name == ".git" {
			continue
		}

		ignored := false
		childRel := filepath.Join(rel, name)
		if childRel == "" {
			childRel = name
		}
		for _, m := range allMatchers {
			if m.Match(childRel, entry.IsDir()) || m.Match(name, entry.IsDir()) {
				ignored = true
				break
			}
		}
		if ignored {
			continue
		}

		childPath := filepath.Join(current, name)
		child := buildTree(root, childPath, depth+1, cfg, allMatchers)
		if child != nil {
			children = append(children, child)
			node.Size += child.Size
		}
	}

	node.SizeHuman = humanSize(node.Size)

	// sort: dirs first, then by name
	sort.Slice(children, func(i, j int) bool {
		if children[i].IsDir != children[j].IsDir {
			return children[i].IsDir
		}
		return strings.ToLower(children[i].Name) < strings.ToLower(children[j].Name)
	})

	// apply max-files folding
	if cfg.MaxFiles > 0 && len(children) > cfg.MaxFiles {
		shown := cfg.MaxFiles - 1 // reserve 1 slot for ellipsis
		if shown < 1 {
			shown = 1
		}
		kept := children[:shown]
		ellipsisNode := &Node{
			Name:     fmt.Sprintf("... and %d more", len(children)-shown),
			IsDir:    false,
			Ellipsis: true,
		}
		children = append(kept, ellipsisNode)
	}

	node.Children = children
	return node
}

// ---- focus ----

func applyFocus(tree *Node, focusAbs, root string) *Node {
	focusRel, err := filepath.Rel(root, focusAbs)
	if err != nil {
		return tree
	}
	focusParts := splitPath(focusRel)
	if len(focusParts) == 0 {
		return tree
	}

	return pruneToFocus(tree, focusParts, 0)
}

func pruneToFocus(node *Node, focusParts []string, idx int) *Node {
	if idx >= len(focusParts) {
		// reached focus node, keep entire subtree
		return node
	}

	target := focusParts[idx]
	var newChildren []*Node
	for _, child := range node.Children {
		if child.Ellipsis {
			continue
		}
		if child.Name == target {
			pruned := pruneToFocus(child, focusParts, idx+1)
			if pruned != nil {
				newChildren = append(newChildren, pruned)
			}
		} else {
			// sibling: collapse to placeholder
			placeholder := &Node{
				Name:   fmt.Sprintf("[%s]", child.Name),
				IsDir:  child.IsDir,
				Size:   child.Size,
				SizeHuman: child.SizeHuman,
			}
			newChildren = append(newChildren, placeholder)
		}
	}
	node.Children = newChildren
	return node
}

func splitPath(p string) []string {
	p = filepath.ToSlash(p)
	parts := strings.Split(p, "/")
	var res []string
	for _, part := range parts {
		if part != "" && part != "." {
			res = append(res, part)
		}
	}
	return res
}

// ---- rendering ----

func renderTree(node *Node, prefix string, isLast bool, noColor bool) {
	if node == nil {
		return
	}

	connector := "├── "
	if isLast {
		connector = "└── "
	}

	if noColor {
		fmt.Printf("%s%s%s", prefix, connector, node.Name)
	} else {
		color := ColorFile
		if node.IsDir {
			color = ColorDir
		}
		if node.Ellipsis {
			color = ColorEllipsis
		}
		fmt.Printf("%s%s%s%s%s", prefix, connector, color, node.Name, ColorReset)
	}

	if !node.IsDir && !node.Ellipsis && node.Size > 0 {
		if noColor {
			fmt.Printf("  (%s)", node.SizeHuman)
		} else {
			fmt.Printf("  %s(%s)%s", ColorSize, node.SizeHuman, ColorReset)
		}
	}
	if node.IsDir && !noColor {
		fmt.Printf("  %s(%s)%s", ColorSize, node.SizeHuman, ColorReset)
	}

	fmt.Println()

	if len(node.Children) == 0 {
		return
	}

	extension := "│   "
	if isLast {
		extension = "    "
	}

	for i, child := range node.Children {
		last := i == len(node.Children)-1
		renderTree(child, prefix+extension, last, noColor)
	}
}

// ---- helpers ----

func humanSize(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}
