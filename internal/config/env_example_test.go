package config

import (
	"bufio"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// envReaders are the calls whose first argument names an environment variable.
var envReaders = map[string]bool{
	"getEnv": true, "getEnvInt": true, "getEnvInt64": true, "getEnvBool": true,
	"getEnvDuration": true, "getEnvSlice": true, "Getenv": true, "LookupEnv": true,
}

// configKeys returns every literal key config.go reads. A getEnv* call with a
// non-literal key fails the test: the guard cannot see a computed name.
func configKeys(t *testing.T) map[string]bool {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(srcDir, "config.go"), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	keys := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) == 0 {
			return true
		}
		var name string
		switch fn := call.Fun.(type) {
		case *ast.Ident:
			name = fn.Name
		case *ast.SelectorExpr:
			name = fn.Sel.Name
		}
		if !envReaders[name] {
			return true
		}
		lit, ok := call.Args[0].(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			if strings.HasPrefix(name, "getEnv") {
				t.Errorf("%s called with a non-literal key; the .env.example guard cannot check it", name)
			}
			return true
		}
		key, err := strconv.Unquote(lit.Value)
		if err != nil {
			t.Fatal(err)
		}
		keys[key] = true
		return true
	})
	return keys
}

// exampleKeys returns every key .env.example lists, set or commented out.
func exampleKeys(t *testing.T) map[string]bool {
	t.Helper()
	f, err := os.Open(filepath.Join(srcDir, "..", "..", ".env.example"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	re := regexp.MustCompile(`^#?\s*([A-Z][A-Z0-9_]*)=`)
	keys := map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if m := re.FindStringSubmatch(sc.Text()); m != nil {
			keys[m[1]] = true
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return keys
}

func missing(from, in map[string]bool) []string {
	var out []string
	for k := range from {
		if !in[k] {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func TestEnvExampleMatchesConfig(t *testing.T) {
	cfg, ex := configKeys(t), exampleKeys(t)
	if len(cfg) == 0 || len(ex) == 0 {
		t.Fatalf("parsed %d config keys and %d .env.example keys; the parser is broken", len(cfg), len(ex))
	}
	if m := missing(cfg, ex); len(m) > 0 {
		t.Errorf("config.go reads keys .env.example does not list: %v", m)
	}
	if m := missing(ex, cfg); len(m) > 0 {
		t.Errorf(".env.example lists keys config.go never reads: %v", m)
	}
}

// docKeys returns every key docs/configuration.md documents in a table row.
func docKeys(t *testing.T) map[string]bool {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(srcDir, "..", "..", "docs", "configuration.md"))
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile("(?m)^\\|\\s*`([A-Z][A-Z0-9_]*)`\\s*\\|")
	keys := map[string]bool{}
	for _, m := range re.FindAllStringSubmatch(string(b), -1) {
		keys[m[1]] = true
	}
	return keys
}

// docs/configuration.md is where an operator looks a setting up: every key
// config.go reads has a row there, and every row names a key it reads.
func TestConfigurationDocMatchesConfig(t *testing.T) {
	cfg, doc := configKeys(t), docKeys(t)
	if len(doc) == 0 {
		t.Fatal("parsed no keys from docs/configuration.md; the parser is broken")
	}
	if m := missing(cfg, doc); len(m) > 0 {
		t.Errorf("config.go reads keys docs/configuration.md does not document: %v", m)
	}
	if m := missing(doc, cfg); len(m) > 0 {
		t.Errorf("docs/configuration.md documents keys config.go never reads: %v", m)
	}
}
