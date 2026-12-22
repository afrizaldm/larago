//go:build ignore

// Command scan is the dependency-free fallback for the local security gate.
// It scans the current files and git history for high-signal secrets and uses
// Go's AST parser for a small set of dangerous code patterns. Gitleaks and
// Semgrep are stronger layers when they are available; this fallback keeps the
// gate useful offline and on machines without either tool installed.
package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type finding struct {
	File string
	Line int
	Rule string
	Msg  string
}

func (f finding) String() string {
	if f.Line > 0 {
		return fmt.Sprintf("%s:%d: [%s] %s", f.File, f.Line, f.Rule, f.Msg)
	}
	return fmt.Sprintf("%s: [%s] %s", f.File, f.Rule, f.Msg)
}

type secretRule struct {
	ID      string
	Pattern *regexp.Regexp
	Generic bool
}

var secretRules = []secretRule{
	{
		ID:      "private-key",
		Pattern: regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY`),
	},
	{
		ID:      "aws-access-key-id",
		Pattern: regexp.MustCompile(`\b(?:AKIA|ASIA|AGPA|AIDA|AROA|AIPA|ANPA|ANVA)[0-9A-Z]{16}\b`),
	},
	{
		ID:      "github-token",
		Pattern: regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{36,}|github_pat_[A-Za-z0-9_]{20,})\b`),
	},
	{
		ID:      "slack-token",
		Pattern: regexp.MustCompile(`\bxox[abprs]-[A-Za-z0-9-]{10,}\b`),
	},
	{
		ID:      "google-api-key",
		Pattern: regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}\b`),
	},
	{
		ID:      "stripe-live-key",
		Pattern: regexp.MustCompile(`\b(?:sk|rk)_live_[0-9A-Za-z]{20,}\b`),
	},
	{
		ID:      "basic-auth-url",
		Pattern: regexp.MustCompile(`https?://[^/\s:@]+:[^/\s@]{8,}@`),
	},
	{
		ID: "generic-secret-assignment",
		Pattern: regexp.MustCompile(
			`(?i)\b[A-Z0-9_]*(?:SECRET|PASSWORD|PASSWD|TOKEN|API[_-]?KEY|ACCESS[_-]?KEY|PRIVATE[_-]?KEY|CLIENT[_-]?SECRET)[A-Z0-9_]*\b\s*[:=]\s*["']?([A-Za-z0-9_./+=-]{20,})["']?`),
		Generic: true,
	},
}

var placeholderValues = map[string]bool{
	"larago-local-secret":                    true,
	"random-production-secret-with-32-chars": true,
	"password":                               true,
	"secret123":                              true,
	"from-env-secret":                        true,
	"test-session-secret":                    true,
}

func main() {
	mode := flag.String("mode", "all", "scan mode: all, secrets, or patterns")
	root := flag.String("root", ".", "repository root")
	flag.Parse()

	if err := run(*root, *mode); err != nil {
		fmt.Fprintln(os.Stderr, "security scan error:", err)
		os.Exit(2)
	}
}

func run(root, mode string) error {
	if mode != "all" && mode != "secrets" && mode != "patterns" {
		return fmt.Errorf("unknown mode %q", mode)
	}

	files, err := listFiles(root)
	if err != nil {
		return err
	}

	var findings []finding
	if mode == "all" || mode == "secrets" {
		fileFindings, err := scanFilesForSecrets(root, files)
		if err != nil {
			return err
		}
		findings = append(findings, fileFindings...)

		historyFindings, err := scanHistoryForSecrets(root)
		if err != nil {
			return err
		}
		findings = append(findings, historyFindings...)
	}
	if mode == "all" || mode == "patterns" {
		patternFindings, err := scanPatterns(root, files)
		if err != nil {
			return err
		}
		findings = append(findings, patternFindings...)
	}

	sort.Slice(findings, func(i, j int) bool {
		if findings[i].File != findings[j].File {
			return findings[i].File < findings[j].File
		}
		if findings[i].Line != findings[j].Line {
			return findings[i].Line < findings[j].Line
		}
		return findings[i].Rule < findings[j].Rule
	})

	seen := make(map[string]bool)
	count := 0
	for _, f := range findings {
		key := fmt.Sprintf("%s:%d:%s", f.File, f.Line, f.Rule)
		if seen[key] {
			continue
		}
		seen[key] = true
		fmt.Println(f.String())
		count++
	}
	if count > 0 {
		os.Exit(1)
	}
	return nil
}

func listFiles(root string) ([]string, error) {
	cmd := exec.Command("git", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	cmd.Dir = root
	out, err := cmd.Output()
	if err == nil {
		var files []string
		for _, raw := range bytes.Split(out, []byte{0}) {
			if len(raw) == 0 {
				continue
			}
			rel := filepath.ToSlash(string(raw))
			info, statErr := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
			if statErr != nil || info.IsDir() {
				continue
			}
			files = append(files, rel)
		}
		sort.Strings(files)
		return files, nil
	}

	var files []string
	skipDirs := map[string]bool{".git": true, ".codegraph": true, "node_modules": true}
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

func readTextFile(full string) ([]byte, bool, error) {
	info, err := os.Stat(full)
	if err != nil {
		return nil, false, err
	}
	if info.Size() > 20<<20 {
		return nil, false, nil
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return nil, false, err
	}
	head := data
	if len(head) > 8192 {
		head = head[:8192]
	}
	if bytes.IndexByte(head, 0) >= 0 {
		return nil, false, nil
	}
	return data, true, nil
}

func scanFilesForSecrets(root string, files []string) ([]finding, error) {
	var out []finding
	for _, rel := range files {
		full := filepath.Join(root, filepath.FromSlash(rel))
		data, ok, err := readTextFile(full)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		if !ok {
			continue
		}
		lines := strings.Split(string(data), "\n")
		for i, line := range lines {
			for _, f := range scanLineForSecrets(rel, line) {
				f.Line = i + 1
				out = append(out, f)
			}
		}
	}
	return out, nil
}

func scanLineForSecrets(rel, line string) []finding {
	var out []finding
	if len(line) > 20000 {
		line = line[:20000]
	}
	for _, rule := range secretRules {
		if rule.Generic {
			if !genericSecretsAllowed(rel) {
				continue
			}
			for _, match := range rule.Pattern.FindAllStringSubmatch(line, -1) {
				if len(match) < 2 || !looksLikeRealSecret(match[1]) {
					continue
				}
				out = append(out, finding{
					File: rel,
					Rule: rule.ID,
					Msg:  "possible secret assignment in file (value redacted)",
				})
				break
			}
			continue
		}
		if rule.Pattern.MatchString(line) {
			out = append(out, finding{
				File: rel,
				Rule: rule.ID,
				Msg:  "possible secret or credential in file (value redacted)",
			})
		}
	}
	return out
}

func genericSecretsAllowed(rel string) bool {
	base := filepath.Base(rel)
	if strings.HasSuffix(base, "_test.go") {
		return false
	}
	return true
}

func looksLikeRealSecret(value string) bool {
	if len(value) < 20 {
		return false
	}
	lower := strings.ToLower(value)
	if placeholderValues[lower] {
		return false
	}
	for _, placeholder := range []string{
		"example", "placeholder", "changeme", "change-me", "change_me",
		"dummy", "your-", "your_", "sample", "redacted",
	} {
		if strings.Contains(lower, placeholder) {
			return false
		}
	}
	unique := make(map[rune]struct{})
	for _, r := range value {
		unique[r] = struct{}{}
	}
	if len(unique) < 8 {
		return false
	}
	return shannonEntropy(value) >= 3.0
}

func shannonEntropy(s string) float64 {
	counts := make(map[rune]int)
	total := 0
	for _, r := range s {
		counts[r]++
		total++
	}
	if total == 0 {
		return 0
	}
	var entropy float64
	for _, count := range counts {
		p := float64(count) / float64(total)
		entropy -= p * math.Log2(p)
	}
	return entropy
}

func scanHistoryForSecrets(root string) ([]finding, error) {
	check := exec.Command("git", "rev-parse", "--git-dir")
	check.Dir = root
	if err := check.Run(); err != nil {
		return nil, nil
	}

	cmd := exec.Command("git", "log", "--all", "-p", "--no-color", "--no-ext-diff", "--unified=0")
	cmd.Dir = root
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}

	var out []finding
	seen := make(map[string]bool)
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)

	currentCommit := "history"
	currentFile := ""
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case strings.HasPrefix(line, "commit "):
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				currentCommit = fields[1]
				if len(currentCommit) > 12 {
					currentCommit = currentCommit[:12]
				}
			}
			currentFile = ""
		case strings.HasPrefix(line, "+++ b/"):
			currentFile = strings.TrimPrefix(line, "+++ b/")
		case strings.HasPrefix(line, "+++ /dev/null"):
			currentFile = ""
		case strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++"):
			if currentFile == "" {
				continue
			}
			for _, f := range scanLineForSecrets(currentFile, strings.TrimPrefix(line, "+")) {
				f.File = "git:" + currentCommit + ":" + currentFile
				key := f.File + ":" + f.Rule
				if seen[key] {
					continue
				}
				seen[key] = true
				out = append(out, f)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		_ = cmd.Wait()
		return nil, err
	}
	if err := cmd.Wait(); err != nil {
		return nil, fmt.Errorf("git history scan failed: %w", err)
	}
	return out, nil
}

var sqlMethods = map[string]bool{
	"Raw":    true,
	"Exec":   true,
	"Where":  true,
	"Or":     true,
	"Not":    true,
	"Order":  true,
	"Select": true,
	"Having": true,
	"Joins":  true,
	"Pluck":  true,
}

type astScanner struct {
	fset     *token.FileSet
	rel      string
	imports  map[string]string
	findings []finding
}

func scanPatterns(root string, files []string) ([]finding, error) {
	var out []finding
	for _, rel := range files {
		if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") {
			continue
		}
		full := filepath.Join(root, filepath.FromSlash(rel))
		src, err := os.ReadFile(full)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, full, src, parser.SkipObjectResolution)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", rel, err)
		}

		s := &astScanner{
			fset:    fset,
			rel:     rel,
			imports: make(map[string]string),
		}
		s.collectImports(file)
		s.checkImports(file)
		ast.Inspect(file, s.visit)
		out = append(out, s.findings...)
	}
	return out, nil
}

func (s *astScanner) add(pos token.Pos, rule, msg string) {
	p := s.fset.Position(pos)
	s.findings = append(s.findings, finding{
		File: s.rel,
		Line: p.Line,
		Rule: rule,
		Msg:  msg,
	})
}

func (s *astScanner) collectImports(file *ast.File) {
	for _, imp := range file.Imports {
		importPath, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		name := path.Base(importPath)
		if imp.Name != nil {
			name = imp.Name.Name
		}
		if name == "_" || name == "." {
			continue
		}
		s.imports[name] = importPath
	}
}

func (s *astScanner) checkImports(file *ast.File) {
	for _, imp := range file.Imports {
		importPath, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		switch importPath {
		case "crypto/md5", "crypto/sha1", "crypto/des", "crypto/rc4":
			s.add(imp.Pos(), "go-weak-crypto", "weak cryptographic primitive import; use AES-GCM, SHA-256 or stronger")
		case "math/rand", "math/rand/v2":
			s.add(imp.Pos(), "go-math-rand", "predictable random source; use crypto/rand for tokens, keys or session values")
		case "unsafe":
			s.add(imp.Pos(), "go-unsafe", "unsafe bypasses Go memory safety; justify and isolate it in a reviewed change")
		}
	}
}

func (s *astScanner) visit(node ast.Node) bool {
	switch n := node.(type) {
	case *ast.CompositeLit:
		for _, elt := range n.Elts {
			kv, ok := elt.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			key, ok := kv.Key.(*ast.Ident)
			if !ok || key.Name != "InsecureSkipVerify" {
				continue
			}
			if isIdent(kv.Value, "true") {
				s.add(kv.Pos(), "go-insecure-skip-verify", "TLS certificate verification is disabled; configure a trusted CA instead")
			}
		}
	case *ast.AssignStmt:
		for i, lhs := range n.Lhs {
			sel, ok := lhs.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "InsecureSkipVerify" {
				continue
			}
			if i < len(n.Rhs) && isIdent(n.Rhs[i], "true") {
				s.add(sel.Pos(), "go-insecure-skip-verify", "TLS certificate verification is disabled; configure a trusted CA instead")
			}
		}
	case *ast.CallExpr:
		s.checkCall(n)
	}
	return true
}

func (s *astScanner) checkCall(call *ast.CallExpr) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return
	}

	if pkgIdent, ok := sel.X.(*ast.Ident); ok {
		if importPath, isImport := s.imports[pkgIdent.Name]; isImport {
			switch importPath {
			case "os/exec":
				s.checkExec(call, sel.Sel.Name)
			case "os":
				s.checkFileMode(call, sel.Sel.Name)
			}
			if sqlMethods[sel.Sel.Name] {
				return
			}
		}
	}

	if sqlMethods[sel.Sel.Name] && len(call.Args) > 0 {
		if _, literal := stringLiteral(call.Args[0]); !literal {
			s.add(call.Pos(), "go-gorm-dynamic-query",
				"GORM query clause is not a string literal; use a constant clause with ? placeholders")
		}
	}
}

func (s *astScanner) checkExec(call *ast.CallExpr, name string) {
	cmdIndex := -1
	switch name {
	case "Command":
		cmdIndex = 0
	case "CommandContext":
		cmdIndex = 1
	default:
		return
	}
	if len(call.Args) <= cmdIndex {
		return
	}

	cmd, literal := stringLiteral(call.Args[cmdIndex])
	if !literal {
		s.add(call.Pos(), "go-exec-dynamic-command",
			"exec program is not a string literal; use a constant program and pass values as separate arguments")
		return
	}
	if !isShell(cmd) {
		return
	}
	for _, arg := range call.Args[cmdIndex+1:] {
		if _, ok := stringLiteral(arg); !ok {
			s.add(call.Pos(), "go-exec-shell-dynamic",
				"shell invocation receives a non-literal argument; run the program directly without a shell")
			return
		}
	}
}

func (s *astScanner) checkFileMode(call *ast.CallExpr, name string) {
	modeIndex := -1
	switch name {
	case "WriteFile", "OpenFile":
		modeIndex = 2
	case "Mkdir", "MkdirAll", "Chmod":
		modeIndex = 1
	default:
		return
	}
	if len(call.Args) <= modeIndex {
		return
	}
	lit, ok := call.Args[modeIndex].(*ast.BasicLit)
	if !ok || lit.Kind != token.INT {
		return
	}
	mode, err := strconv.ParseUint(lit.Value, 0, 32)
	if err != nil {
		return
	}
	if mode&0o002 != 0 {
		s.add(call.Pos(), "go-world-writable-file", "file or directory mode is world-writable; remove the other-write bit")
	}
}

func stringLiteral(expr ast.Expr) (string, bool) {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	value, err := strconv.Unquote(lit.Value)
	if err != nil {
		return "", false
	}
	return value, true
}

func isIdent(expr ast.Expr, name string) bool {
	id, ok := expr.(*ast.Ident)
	return ok && id.Name == name
}

func isShell(cmd string) bool {
	base := strings.ToLower(path.Base(strings.ReplaceAll(cmd, "\\", "/")))
	base = strings.TrimSuffix(base, ".exe")
	switch base {
	case "sh", "bash", "zsh", "dash", "cmd", "powershell", "pwsh":
		return true
	}
	return false
}
