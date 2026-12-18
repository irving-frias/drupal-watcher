package adapters

import (
	"fmt"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// validateDrupalYamlSchema performs lightweight structural validation for
// well-known Drupal YAML files. It is intentionally conservative to avoid
// false positives; generic YAML files only receive syntax validation.
func validateDrupalYamlSchema(path string, data []byte) string {
	base := strings.ToLower(filepath.Base(path))
	kind := ""
	switch {
	case strings.HasSuffix(base, ".info.yml"):
		kind = "info"
	case strings.HasSuffix(base, ".recipe.yml"):
		kind = "recipe"
	case strings.HasSuffix(base, ".services.yml"):
		kind = "services"
	case strings.HasSuffix(base, ".libraries.yml"):
		kind = "libraries"
	case strings.HasSuffix(base, ".permissions.yml"):
		kind = "permissions"
	case strings.HasSuffix(base, ".breakpoints.yml"):
		kind = "breakpoints"
	}
	if kind == "" {
		return ""
	}

	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		// Syntax errors are reported by the YAML linter before this point.
		return ""
	}
	root, errMsg := drupalRootMapping(&doc)
	if errMsg != "" {
		return fmt.Sprintf("%s: %s", kind, errMsg)
	}

	switch kind {
	case "info":
		return validateInfoYaml(root)
	case "recipe":
		return validateRecipeYaml(root)
	case "services":
		return validateServicesYaml(root)
	case "libraries":
		return validateMappingValues(root, "library")
	case "permissions":
		return validatePermissionsYaml(root)
	case "breakpoints":
		return validateMappingValues(root, "breakpoint")
	}
	return ""
}

func drupalRootMapping(doc *yaml.Node) (*yaml.Node, string) {
	if doc == nil || doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 {
		return nil, "empty YAML document"
	}
	root := doc.Content[0]
	if root.Kind == yaml.ScalarNode && strings.TrimSpace(root.Value) == "" {
		return nil, "empty YAML document"
	}
	if root.Kind != yaml.MappingNode {
		return nil, "top-level value must be a mapping"
	}
	return root, ""
}

func yamlMapGet(m *yaml.Node, key string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

func yamlNonEmptyScalar(n *yaml.Node) (string, bool) {
	if n == nil || n.Kind != yaml.ScalarNode {
		return "", false
	}
	v := strings.TrimSpace(n.Value)
	return v, v != ""
}

func validateInfoYaml(root *yaml.Node) string {
	if _, ok := yamlNonEmptyScalar(yamlMapGet(root, "name")); !ok {
		return "info: missing or empty required key \"name\""
	}
	typ, ok := yamlNonEmptyScalar(yamlMapGet(root, "type"))
	if !ok {
		return "info: missing or empty required key \"type\""
	}
	switch strings.ToLower(typ) {
	case "module", "theme", "profile":
	default:
		return fmt.Sprintf("info: invalid type %q (expected module, theme, or profile)", typ)
	}
	return ""
}

func validateRecipeYaml(root *yaml.Node) string {
	if _, ok := yamlNonEmptyScalar(yamlMapGet(root, "name")); !ok {
		return "recipe: missing or empty required key \"name\""
	}
	typ, ok := yamlNonEmptyScalar(yamlMapGet(root, "type"))
	if !ok {
		return "recipe: missing or empty required key \"type\""
	}
	if !strings.EqualFold(typ, "recipe") {
		return fmt.Sprintf("recipe: invalid type %q (expected \"recipe\")", typ)
	}
	for _, key := range []string{"install", "recipes"} {
		v := yamlMapGet(root, key)
		if v == nil {
			continue
		}
		if v.Kind != yaml.SequenceNode {
			return fmt.Sprintf("recipe: %q must be a list", key)
		}
		for _, item := range v.Content {
			if _, ok := yamlNonEmptyScalar(item); !ok {
				return fmt.Sprintf("recipe: entries in %q must be non-empty strings", key)
			}
		}
	}
	for _, key := range []string{"config", "content"} {
		if v := yamlMapGet(root, key); v != nil && v.Kind != yaml.MappingNode {
			return fmt.Sprintf("recipe: %q must be a mapping", key)
		}
	}
	return ""
}

func validateServicesYaml(root *yaml.Node) string {
	services := yamlMapGet(root, "services")
	if services == nil {
		return ""
	}
	if services.Kind != yaml.MappingNode {
		return "services: \"services\" must be a mapping"
	}
	for i := 0; i+1 < len(services.Content); i += 2 {
		name := services.Content[i].Value
		svc := services.Content[i+1]
		if svc.Kind == yaml.ScalarNode && strings.TrimSpace(svc.Value) == "" {
			continue
		}
		if svc.Kind != yaml.MappingNode {
			return fmt.Sprintf("services: service %q must be a mapping", name)
		}
		if tags := yamlMapGet(svc, "tags"); tags != nil && tags.Kind != yaml.SequenceNode {
			return fmt.Sprintf("services: service %q tags must be a list", name)
		}
	}
	return ""
}

func validatePermissionsYaml(root *yaml.Node) string {
	for i := 0; i+1 < len(root.Content); i += 2 {
		name := root.Content[i].Value
		val := root.Content[i+1]
		if val.Kind != yaml.MappingNode {
			return fmt.Sprintf("permissions: %q must be a mapping", name)
		}
		if _, ok := yamlNonEmptyScalar(yamlMapGet(val, "title")); !ok {
			return fmt.Sprintf("permissions: %q is missing a non-empty \"title\"", name)
		}
	}
	return ""
}

func validateMappingValues(root *yaml.Node, label string) string {
	for i := 0; i+1 < len(root.Content); i += 2 {
		name := root.Content[i].Value
		val := root.Content[i+1]
		if val.Kind == yaml.ScalarNode && strings.TrimSpace(val.Value) == "" {
			continue
		}
		if val.Kind != yaml.MappingNode {
			return fmt.Sprintf("%s %q must be a mapping", label, name)
		}
	}
	return ""
}
