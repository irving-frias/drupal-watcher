package config

import "testing"

func TestCommandsNeedMigration(t *testing.T) {
	cases := []struct {
		name string
		cmds map[string]string
		want bool
	}{
		{"nil map", nil, false},
		{"already current", map[string]string{".html.twig": "cc render", ".module": "cr"}, false},
		{"cc twig", map[string]string{".html.twig": "cc twig"}, true},
		{"cc bin twig", map[string]string{".html.twig": "cc bin twig"}, true},
		{"cc all", map[string]string{".module": "cc all"}, true},
		{"unknown command", map[string]string{".module": "cc custom"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := commandsNeedMigration(tc.cmds); got != tc.want {
				t.Errorf("commandsNeedMigration(%v) = %v, want %v", tc.cmds, got, tc.want)
			}
		})
	}
}

func TestMigrateCommands(t *testing.T) {
	if got := migrateCommands(nil); got != nil {
		t.Errorf("expected nil map, got %v", got)
	}
	cmds := map[string]string{
		".html.twig": "cc twig",
		".other":     "cc bin twig",
		".module":    "cc all",
		".custom":    "cc registry",
	}
	migrated := migrateCommands(cmds)
	want := map[string]string{
		".html.twig": "cc render",
		".other":     "cc render",
		".module":    "cr",
		".custom":    "cc registry",
	}
	for key, expected := range want {
		if got := migrated[key]; got != expected {
			t.Errorf("migrated[%q] = %q, want %q", key, got, expected)
		}
	}
}
