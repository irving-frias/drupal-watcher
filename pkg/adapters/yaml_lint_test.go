package adapters_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irving-frias/drupal-watcher/pkg/adapters"
)

func TestYamlLintChecker_ValidYAML(t *testing.T) {
	checker := adapters.NewYamlLintChecker()

	dir := t.TempDir()
	file := filepath.Join(dir, "test.yml")
	if err := os.WriteFile(file, []byte("key: value\nlist:\n  - one\n  - two\n"), 0644); err != nil {
		t.Fatal(err)
	}

	result := checker.Lint(file)
	if result != nil {
		t.Errorf("expected nil for valid YAML, got %v", result)
	}
}

func TestYamlLintChecker_ValidYAML_YamlExtension(t *testing.T) {
	checker := adapters.NewYamlLintChecker()

	dir := t.TempDir()
	file := filepath.Join(dir, "test.yaml")
	if err := os.WriteFile(file, []byte("foo: bar\n"), 0644); err != nil {
		t.Fatal(err)
	}

	result := checker.Lint(file)
	if result != nil {
		t.Errorf("expected nil for valid YAML, got %v", result)
	}
}

func TestYamlLintChecker_InvalidYAML(t *testing.T) {
	checker := adapters.NewYamlLintChecker()

	dir := t.TempDir()
	file := filepath.Join(dir, "invalid.yml")
	if err := os.WriteFile(file, []byte("key: [value\n"), 0644); err != nil {
		t.Fatal(err)
	}

	result := checker.Lint(file)
	if result == nil {
		t.Fatal("expected lint error for invalid YAML (unmatched bracket)")
	}
	if result.File != file {
		t.Errorf("expected file %s, got %s", file, result.File)
	}
	if result.Error == "" {
		t.Error("expected non-empty error message")
	}
}

func TestYamlLintChecker_NonExistentFile(t *testing.T) {
	checker := adapters.NewYamlLintChecker()
	result := checker.Lint("/nonexistent/config.yml")
	if result == nil {
		t.Fatal("expected lint error for nonexistent file")
	}
}

func TestYamlLintChecker_DrupalSchema(t *testing.T) {
	checker := adapters.NewYamlLintChecker()
	cases := []struct {
		name        string
		file        string
		content     string
		wantErrPart string
	}{
		{
			name:    "valid info file",
			file:    "my_module.info.yml",
			content: "name: My Module\ntype: module\ndescription: Test\n",
		},
		{
			name:        "info missing type",
			file:        "my_module.info.yml",
			content:     "name: My Module\n",
			wantErrPart: "type",
		},
		{
			name:        "info invalid type",
			file:        "my_module.info.yml",
			content:     "name: My Module\ntype: plugin\n",
			wantErrPart: "invalid type",
		},
		{
			name:    "valid recipe file",
			file:    "example.recipe.yml",
			content: "name: Example\ntype: Recipe\ninstall:\n  - node\nconfig:\n  import:\n    node: '*'\n",
		},
		{
			name:        "recipe invalid type",
			file:        "example.recipe.yml",
			content:     "name: Example\ntype: module\n",
			wantErrPart: "expected \"recipe\"",
		},
		{
			name:        "recipe install not a list",
			file:        "example.recipe.yml",
			content:     "name: Example\ntype: recipe\ninstall: node\n",
			wantErrPart: "\"install\" must be a list",
		},
		{
			name:    "valid services file",
			file:    "my_module.services.yml",
			content: "services:\n  my_module.event_subscriber:\n    class: Drupal\\my_module\\EventSubscriber\\Foo\n    tags:\n      - { name: event_subscriber }\n",
		},
		{
			name:        "services not a mapping",
			file:        "my_module.services.yml",
			content:     "services:\n  - foo\n",
			wantErrPart: "\"services\" must be a mapping",
		},
		{
			name:        "service definition not a mapping",
			file:        "my_module.services.yml",
			content:     "services:\n  my_module.foo: bar\n",
			wantErrPart: "must be a mapping",
		},
		{
			name:    "valid libraries file",
			file:    "my_module.libraries.yml",
			content: "my_library:\n  version: 1.x\n  css:\n    theme:\n      css/style.css: {}\n",
		},
		{
			name:        "library not a mapping",
			file:        "my_module.libraries.yml",
			content:     "my_library: css/style.css\n",
			wantErrPart: "must be a mapping",
		},
		{
			name:    "valid permissions file",
			file:    "my_module.permissions.yml",
			content: "administer my module:\n  title: 'Administer my module'\n",
		},
		{
			name:        "permission missing title",
			file:        "my_module.permissions.yml",
			content:     "administer my module:\n  description: 'No title'\n",
			wantErrPart: "title",
		},
		{
			name:        "empty drupal yaml file",
			file:        "my_module.info.yml",
			content:     "",
			wantErrPart: "empty YAML document",
		},
	}

	dir := t.TempDir()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(dir, tc.file)
			if err := os.WriteFile(path, []byte(tc.content), 0644); err != nil {
				t.Fatal(err)
			}
			result := checker.Lint(path)
			if tc.wantErrPart == "" {
				if result != nil {
					t.Fatalf("expected no lint error, got %v", result)
				}
				return
			}
			if result == nil {
				t.Fatalf("expected lint error containing %q, got nil", tc.wantErrPart)
			}
			if !strings.Contains(result.Error, tc.wantErrPart) {
				t.Fatalf("expected error containing %q, got %q", tc.wantErrPart, result.Error)
			}
		})
	}
}
