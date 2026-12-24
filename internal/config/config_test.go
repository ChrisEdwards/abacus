package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestInitialize(t *testing.T) {
	reset()
	t.Cleanup(reset)

	tmp := t.TempDir()

	if err := Initialize(WithWorkingDir(tmp)); err != nil {
		t.Fatalf("Initialize returned error: %v", err)
	}
	// Second call should no-op and still return nil.
	if err := Initialize(); err != nil {
		t.Fatalf("Initialize should be idempotent: %v", err)
	}
}

func TestDefaults(t *testing.T) {
	reset()
	t.Cleanup(reset)

	tmp := t.TempDir()
	userCfg := filepath.Join(tmp, "user.yaml")

	if err := Initialize(WithWorkingDir(tmp), WithUserConfig(userCfg)); err != nil {
		t.Fatalf("Initialize returned error: %v", err)
	}

	if got := GetInt(KeyAutoRefreshSeconds); got != DefaultAutoRefreshSeconds {
		t.Fatalf("expected default %s to be %ds, got %d", KeyAutoRefreshSeconds, DefaultAutoRefreshSeconds, got)
	}
	if got := GetString(KeyOutputFormat); got != "rich" {
		t.Fatalf("expected default %s to be rich, got %q", KeyOutputFormat, got)
	}
	if got := GetBool(KeyTreeShowPriority); !got {
		t.Fatalf("expected default %s to be true, got %t", KeyTreeShowPriority, got)
	}
	if got := GetBool(KeyTreeShowColumns); !got {
		t.Fatalf("expected default %s to be true, got %t", KeyTreeShowColumns, got)
	}
	if got := GetBool(KeyTreeColumnsLastUpdated); !got {
		t.Fatalf("expected default %s to be true, got %t", KeyTreeColumnsLastUpdated, got)
	}
	if got := GetBool(KeyTreeColumnsComments); !got {
		t.Fatalf("expected default %s to be true, got %t", KeyTreeColumnsComments, got)
	}
}

func TestConfigFile(t *testing.T) {
	reset()
	t.Cleanup(reset)

	tmp := t.TempDir()
	projectDir := filepath.Join(tmp, "repo")
	mustMkdir(t, filepath.Join(projectDir, ".abacus"))
	projectCfg := filepath.Join(projectDir, ".abacus", "config.yaml")
	writeFile(t, projectCfg, `
auto-refresh-seconds: 10
output:
  format: project
`)

	userCfg := filepath.Join(tmp, "user.yaml")
	writeFile(t, userCfg, `
auto-refresh-seconds: 1
output:
  format: user
`)

	if err := Initialize(
		WithWorkingDir(projectDir),
		WithUserConfig(userCfg),
	); err != nil {
		t.Fatalf("Initialize returned error: %v", err)
	}

	if got := GetString(KeyOutputFormat); got != "project" {
		t.Fatalf("expected project config to win for %s, got %q", KeyOutputFormat, got)
	}
	if got := GetInt(KeyAutoRefreshSeconds); got != 10 {
		t.Fatalf("expected project auto-refresh seconds of 10, got %d", got)
	}
}

func TestTreeConfigNestedKeys(t *testing.T) {
	reset()
	t.Cleanup(reset)

	tmp := t.TempDir()
	projectDir := filepath.Join(tmp, "repo")
	mustMkdir(t, filepath.Join(projectDir, ".abacus"))
	projectCfg := filepath.Join(projectDir, ".abacus", "config.yaml")
	writeFile(t, projectCfg, `
tree:
  showPriority: false
  showColumns: false
  columns:
    lastUpdated: false
    comments: false
`)

	if err := Initialize(
		WithWorkingDir(projectDir),
		WithProjectConfig(projectCfg),
	); err != nil {
		t.Fatalf("Initialize returned error: %v", err)
	}

	if got := GetBool(KeyTreeShowPriority); got {
		t.Fatalf("expected %s to load false from config, got true", KeyTreeShowPriority)
	}
	if got := GetBool(KeyTreeShowColumns); got {
		t.Fatalf("expected %s to load false from config, got true", KeyTreeShowColumns)
	}
	if got := GetBool(KeyTreeColumnsLastUpdated); got {
		t.Fatalf("expected %s to load false from config, got true", KeyTreeColumnsLastUpdated)
	}
	if got := GetBool(KeyTreeColumnsComments); got {
		t.Fatalf("expected %s to load false from config, got true", KeyTreeColumnsComments)
	}
}

func TestEnvironmentBinding(t *testing.T) {
	reset()
	t.Cleanup(reset)

	tmp := t.TempDir()
	t.Setenv("AB_OUTPUT_FORMAT", "plain")
	t.Setenv("AB_AUTO_REFRESH_SECONDS", "12")

	if err := Initialize(WithWorkingDir(tmp)); err != nil {
		t.Fatalf("Initialize returned error: %v", err)
	}

	if got := GetString(KeyOutputFormat); got != "plain" {
		t.Fatalf("expected env override for %s, got %q", KeyOutputFormat, got)
	}
	if got := GetInt(KeyAutoRefreshSeconds); got != 12 {
		t.Fatalf("expected env override for %s, got %d", KeyAutoRefreshSeconds, got)
	}
}

func TestLegacyAutoRefreshKeys(t *testing.T) {
	reset()
	t.Cleanup(reset)

	tmp := t.TempDir()
	projectDir := filepath.Join(tmp, "repo")
	mustMkdir(t, filepath.Join(projectDir, ".abacus"))
	projectCfg := filepath.Join(projectDir, ".abacus", "config.yaml")
	writeFile(t, projectCfg, `
refresh-interval: 750ms
auto-refresh: true
`)

	t.Setenv("AB_NO_AUTO_REFRESH", "true")

	if err := Initialize(
		WithWorkingDir(projectDir),
		WithProjectConfig(projectCfg),
	); err != nil {
		t.Fatalf("Initialize returned error: %v", err)
	}

	if got := GetInt(KeyAutoRefreshSeconds); got != 0 {
		t.Fatalf("expected legacy no-auto-refresh env to disable auto refresh, got %d", got)
	}

	reset()

	t.Setenv("AB_REFRESH_INTERVAL", "1900ms")
	t.Setenv("AB_NO_AUTO_REFRESH", "")
	if err := Initialize(WithWorkingDir(tmp)); err != nil {
		t.Fatalf("Initialize returned error: %v", err)
	}
	if got := GetInt(KeyAutoRefreshSeconds); got != 2 {
		t.Fatalf("expected legacy refresh-interval env to map to 2 seconds, got %d", got)
	}
}

func TestConfigPrecedence(t *testing.T) {
	reset()
	t.Cleanup(reset)

	tmp := t.TempDir()
	projectDir := filepath.Join(tmp, "repo")
	mustMkdir(t, filepath.Join(projectDir, ".abacus"))
	projectCfg := filepath.Join(projectDir, ".abacus", "config.yaml")
	writeFile(t, projectCfg, `
output:
  format: project
auto-refresh-seconds: 5
`)

	t.Setenv("AB_AUTO_REFRESH_SECONDS", "7")

	if err := Initialize(
		WithWorkingDir(projectDir),
		WithProjectConfig(projectCfg),
	); err != nil {
		t.Fatalf("Initialize returned error: %v", err)
	}

	if got := GetInt(KeyAutoRefreshSeconds); got != 7 {
		t.Fatalf("expected env override for %s=7, got %d", KeyAutoRefreshSeconds, got)
	}

	overrides := map[string]any{
		KeyAutoRefreshSeconds: 11,
	}
	if err := ApplyOverrides(overrides); err != nil {
		t.Fatalf("ApplyOverrides returned error: %v", err)
	}

	if got := GetInt(KeyAutoRefreshSeconds); got != 11 {
		t.Fatalf("expected CLI override to update %s to 11, got %d", KeyAutoRefreshSeconds, got)
	}
}

func TestSetUpdatesValue(t *testing.T) {
	reset()
	t.Cleanup(reset)

	tmp := t.TempDir()
	if err := Initialize(WithWorkingDir(tmp)); err != nil {
		t.Fatalf("Initialize returned error: %v", err)
	}

	want := 42
	if err := Set(KeyAutoRefreshSeconds, want); err != nil {
		t.Fatalf("Set returned error: %v", err)
	}

	if got := GetInt(KeyAutoRefreshSeconds); got != want {
		t.Fatalf("expected Set to update %s to %d, got %d", KeyAutoRefreshSeconds, want, got)
	}

	if err := Set(KeyTreeShowColumns, false); err != nil {
		t.Fatalf("Set returned error for %s: %v", KeyTreeShowColumns, err)
	}
	if got := GetBool(KeyTreeShowColumns); got {
		t.Fatalf("expected Set to update %s to false, got true", KeyTreeShowColumns)
	}
}

func TestFindsAncestorProjectConfig(t *testing.T) {
	reset()
	t.Cleanup(reset)

	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	deep := filepath.Join(repo, "a", "b", "c")
	mustMkdir(t, filepath.Join(repo, ".abacus"))
	mustMkdir(t, deep)

	projectCfg := filepath.Join(repo, ".abacus", "config.yaml")
	writeFile(t, projectCfg, `
output:
  format: ancestor
`)

	if err := Initialize(
		WithWorkingDir(deep),
		WithUserConfig(filepath.Join(tmp, "user.yaml")),
	); err != nil {
		t.Fatalf("Initialize returned error: %v", err)
	}

	if got := GetString(KeyOutputFormat); got != "ancestor" {
		t.Fatalf("expected ancestor config discovery, got %q", got)
	}
}

func mustMkdir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
}

func writeFile(t *testing.T, path, contents string) {
	t.Helper()
	mustMkdir(t, filepath.Dir(path))
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatalf("write file %s: %v", path, err)
	}
}

func TestThemeDefault(t *testing.T) {
	reset()
	t.Cleanup(reset)

	tmp := t.TempDir()
	userCfg := filepath.Join(tmp, "user.yaml")

	if err := Initialize(WithWorkingDir(tmp), WithUserConfig(userCfg)); err != nil {
		t.Fatalf("Initialize returned error: %v", err)
	}

	if got := GetString(KeyTheme); got != "tokyonight" {
		t.Fatalf("expected default theme to be tokyonight, got %q", got)
	}
}

func TestSaveThemeToUserConfig(t *testing.T) {
	reset()
	t.Cleanup(reset)

	tmp := t.TempDir()
	userDir := filepath.Join(tmp, ".abacus")
	userCfg := filepath.Join(userDir, "config.yaml")

	// Initialize with no project config - creates empty working dir
	workDir := filepath.Join(tmp, "work")
	mustMkdir(t, workDir)

	// Change to work dir so SaveTheme finds no project config
	oldWd, _ := os.Getwd()
	_ = os.Chdir(workDir)
	defer func() { _ = os.Chdir(oldWd) }()

	if err := Initialize(WithWorkingDir(workDir), WithUserConfig(userCfg)); err != nil {
		t.Fatalf("Initialize returned error: %v", err)
	}

	// Set override so SaveTheme writes to our test path instead of real home
	setUserConfigPathOverride(userCfg)

	// Save theme - should create user config
	if err := SaveTheme("nord"); err != nil {
		t.Fatalf("SaveTheme returned error: %v", err)
	}

	// Verify file was created and contains theme
	data, err := os.ReadFile(userCfg)
	if err != nil {
		t.Fatalf("failed to read user config: %v", err)
	}
	if !contains(string(data), "theme: nord") {
		t.Fatalf("expected user config to contain 'theme: nord', got:\n%s", data)
	}
}

func TestSaveThemeToProjectConfig(t *testing.T) {
	reset()
	t.Cleanup(reset)

	tmp := t.TempDir()
	projectDir := filepath.Join(tmp, "repo")
	mustMkdir(t, filepath.Join(projectDir, ".abacus"))
	projectCfg := filepath.Join(projectDir, ".abacus", "config.yaml")

	// Create existing project config with other settings
	writeFile(t, projectCfg, `
output:
  format: rich
`)

	// Change to project dir so SaveTheme finds project config
	oldWd, _ := os.Getwd()
	_ = os.Chdir(projectDir)
	defer func() { _ = os.Chdir(oldWd) }()

	userCfg := filepath.Join(tmp, "user.yaml")
	if err := Initialize(WithWorkingDir(projectDir), WithUserConfig(userCfg)); err != nil {
		t.Fatalf("Initialize returned error: %v", err)
	}

	// Save theme - should update project config
	if err := SaveTheme("catppuccin"); err != nil {
		t.Fatalf("SaveTheme returned error: %v", err)
	}

	// Verify project config contains theme
	data, err := os.ReadFile(projectCfg)
	if err != nil {
		t.Fatalf("failed to read project config: %v", err)
	}
	if !contains(string(data), "theme: catppuccin") {
		t.Fatalf("expected project config to contain 'theme: catppuccin', got:\n%s", data)
	}
}

func TestSaveThemePreservesOtherSettings(t *testing.T) {
	reset()
	t.Cleanup(reset)

	tmp := t.TempDir()
	projectDir := filepath.Join(tmp, "repo")
	mustMkdir(t, filepath.Join(projectDir, ".abacus"))
	projectCfg := filepath.Join(projectDir, ".abacus", "config.yaml")

	// Create existing project config with various settings
	writeFile(t, projectCfg, `
output:
  format: plain
auto-refresh-seconds: 15
`)

	// Change to project dir
	oldWd, _ := os.Getwd()
	_ = os.Chdir(projectDir)
	defer func() { _ = os.Chdir(oldWd) }()

	userCfg := filepath.Join(tmp, "user.yaml")
	if err := Initialize(WithWorkingDir(projectDir), WithUserConfig(userCfg)); err != nil {
		t.Fatalf("Initialize returned error: %v", err)
	}

	// Save theme
	if err := SaveTheme("tokyonight"); err != nil {
		t.Fatalf("SaveTheme returned error: %v", err)
	}

	// Verify other settings are preserved
	data, err := os.ReadFile(projectCfg)
	if err != nil {
		t.Fatalf("failed to read project config: %v", err)
	}
	content := string(data)
	if !contains(content, "theme: tokyonight") {
		t.Fatalf("expected theme to be saved, got:\n%s", content)
	}
	if !contains(content, "format: plain") {
		t.Fatalf("expected output.format to be preserved, got:\n%s", content)
	}
}

func TestSaveLayoutToUserConfig(t *testing.T) {
	reset()
	t.Cleanup(reset)

	tmp := t.TempDir()
	userDir := filepath.Join(tmp, ".abacus")
	userCfg := filepath.Join(userDir, "config.yaml")

	workDir := filepath.Join(tmp, "work")
	mustMkdir(t, workDir)

	oldWd, _ := os.Getwd()
	_ = os.Chdir(workDir)
	defer func() { _ = os.Chdir(oldWd) }()

	if err := Initialize(WithWorkingDir(workDir), WithUserConfig(userCfg)); err != nil {
		t.Fatalf("Initialize returned error: %v", err)
	}

	setUserConfigPathOverride(userCfg)

	if err := SaveLayout("tall"); err != nil {
		t.Fatalf("SaveLayout returned error: %v", err)
	}

	data, err := os.ReadFile(userCfg)
	if err != nil {
		t.Fatalf("failed to read user config: %v", err)
	}
	if !contains(string(data), "tall") {
		t.Fatalf("expected user config to contain 'tall', got:\n%s", data)
	}
}

func TestSaveColumnsToProjectConfig(t *testing.T) {
	reset()
	t.Cleanup(reset)

	tmp := t.TempDir()
	projectDir := filepath.Join(tmp, "repo")
	mustMkdir(t, filepath.Join(projectDir, ".beads"))
	mustMkdir(t, filepath.Join(projectDir, ".abacus"))
	projectCfg := filepath.Join(projectDir, ".abacus", "config.yaml")

	writeFile(t, projectCfg, "theme: tokyonight\n")

	oldWd, _ := os.Getwd()
	_ = os.Chdir(projectDir)
	defer func() { _ = os.Chdir(oldWd) }()

	userCfg := filepath.Join(tmp, "user.yaml")
	if err := Initialize(WithWorkingDir(projectDir), WithUserConfig(userCfg)); err != nil {
		t.Fatalf("Initialize returned error: %v", err)
	}

	builtins := map[string]bool{
		KeyTreeColumnsLastUpdated: true,
		KeyTreeColumnsAssignee:    false,
		KeyTreeColumnsComments:    true,
	}
	labels := []map[string]any{
		{"label": "bug", "displayName": "B", "enabled": true},
		{"label": "feature", "displayName": "feat", "enabled": false},
	}

	if err := SaveColumns(false, builtins, labels); err != nil {
		t.Fatalf("SaveColumns returned error: %v", err)
	}

	data, err := os.ReadFile(projectCfg)
	if err != nil {
		t.Fatalf("failed to read project config: %v", err)
	}
	content := string(data)

	if !contains(content, "theme: tokyonight") {
		t.Fatalf("expected theme preserved, got:\n%s", content)
	}
	if !contains(content, "showcolumns: false") {
		t.Fatalf("expected showcolumns: false, got:\n%s", content)
	}
	if !contains(content, "lastupdated: true") {
		t.Fatalf("expected lastupdated: true, got:\n%s", content)
	}
	if !contains(content, "assignee: false") {
		t.Fatalf("expected assignee: false, got:\n%s", content)
	}
	if !contains(content, "comments: true") {
		t.Fatalf("expected comments: true, got:\n%s", content)
	}
	if !contains(content, "bug") {
		t.Fatalf("expected label column 'bug', got:\n%s", content)
	}
	if !contains(content, "feature") {
		t.Fatalf("expected label column 'feature', got:\n%s", content)
	}
}

func TestSaveColumnsPreservesOtherSettings(t *testing.T) {
	reset()
	t.Cleanup(reset)

	tmp := t.TempDir()
	projectDir := filepath.Join(tmp, "repo")
	mustMkdir(t, filepath.Join(projectDir, ".beads"))
	mustMkdir(t, filepath.Join(projectDir, ".abacus"))
	projectCfg := filepath.Join(projectDir, ".abacus", "config.yaml")

	writeFile(t, projectCfg, "beads:\n    backend: br\ntheme: catppuccin\n")

	oldWd, _ := os.Getwd()
	_ = os.Chdir(projectDir)
	defer func() { _ = os.Chdir(oldWd) }()

	userCfg := filepath.Join(tmp, "user.yaml")
	if err := Initialize(WithWorkingDir(projectDir), WithUserConfig(userCfg)); err != nil {
		t.Fatalf("Initialize returned error: %v", err)
	}

	builtins := map[string]bool{
		KeyTreeColumnsLastUpdated: true,
		KeyTreeColumnsAssignee:    true,
		KeyTreeColumnsComments:    true,
	}
	if err := SaveColumns(true, builtins, nil); err != nil {
		t.Fatalf("SaveColumns returned error: %v", err)
	}

	data, err := os.ReadFile(projectCfg)
	if err != nil {
		t.Fatalf("failed to read project config: %v", err)
	}
	content := string(data)
	if !contains(content, "backend: br") {
		t.Fatalf("expected backend preserved, got:\n%s", content)
	}
	if !contains(content, "theme: catppuccin") {
		t.Fatalf("expected theme preserved, got:\n%s", content)
	}
}

func TestSaveColumnsCreatesProjectConfigForLocalProject(t *testing.T) {
	reset()
	t.Cleanup(reset)

	tmp := t.TempDir()
	projectDir := filepath.Join(tmp, "repo")
	mustMkdir(t, filepath.Join(projectDir, ".beads"))
	projectCfg := filepath.Join(projectDir, ".abacus", "config.yaml")

	oldWd, _ := os.Getwd()
	_ = os.Chdir(projectDir)
	defer func() { _ = os.Chdir(oldWd) }()

	userCfg := filepath.Join(tmp, "user.yaml")
	if err := Initialize(WithWorkingDir(projectDir), WithUserConfig(userCfg)); err != nil {
		t.Fatalf("Initialize returned error: %v", err)
	}

	builtins := map[string]bool{
		KeyTreeColumnsLastUpdated: false,
		KeyTreeColumnsAssignee:    true,
		KeyTreeColumnsComments:    false,
	}
	if err := SaveColumns(true, builtins, nil); err != nil {
		t.Fatalf("SaveColumns returned error: %v", err)
	}

	data, err := os.ReadFile(projectCfg)
	if err != nil {
		t.Fatalf("expected project config to be created: %v", err)
	}
	content := string(data)
	if !contains(content, "showcolumns: true") {
		t.Fatalf("expected showcolumns in project config, got:\n%s", content)
	}
	if _, err := os.Stat(userCfg); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected user config not to be written, stat err: %v", err)
	}
}

func TestLayoutModeDefault(t *testing.T) {
	reset()
	t.Cleanup(reset)

	tmp := t.TempDir()
	userCfg := filepath.Join(tmp, "user.yaml")

	if err := Initialize(WithWorkingDir(tmp), WithUserConfig(userCfg)); err != nil {
		t.Fatalf("Initialize returned error: %v", err)
	}

	if got := GetString(KeyLayoutMode); got != "wide" {
		t.Fatalf("expected default layout mode to be 'wide', got %q", got)
	}
}

func TestViewModeConfig(t *testing.T) {
	tests := []struct {
		name string
		yaml string
		want string
	}{
		{name: "default", yaml: "", want: "last"},
		{name: "nested", yaml: "view:\n  mode: active\n", want: "active"},
		{name: "dotted", yaml: "view.mode: ready\n", want: "ready"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reset()
			t.Cleanup(reset)

			tmp := t.TempDir()
			userCfg := filepath.Join(tmp, "user.yaml")
			if err := os.WriteFile(userCfg, []byte(tt.yaml), 0o600); err != nil {
				t.Fatalf("write config: %v", err)
			}
			if err := Initialize(WithWorkingDir(tmp), WithUserConfig(userCfg)); err != nil {
				t.Fatalf("Initialize returned error: %v", err)
			}

			if got := GetString(KeyViewMode); got != tt.want {
				t.Fatalf("view mode = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSaveViewLast(t *testing.T) {
	reset()
	t.Cleanup(reset)

	tmp := t.TempDir()
	if err := os.Mkdir(filepath.Join(tmp, ".beads"), 0o750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	projectCfg := filepath.Join(tmp, ".abacus", "config.yaml")
	if err := os.Mkdir(filepath.Dir(projectCfg), 0o750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(projectCfg, []byte("view:\n  mode: last\ntheme: dracula\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	t.Chdir(tmp)

	if err := SaveViewLast("ready"); err != nil {
		t.Fatalf("SaveViewLast returned error: %v", err)
	}
	if err := Initialize(WithUserConfig(filepath.Join(tmp, "user.yaml"))); err != nil {
		t.Fatalf("Initialize returned error: %v", err)
	}
	for key, want := range map[string]string{KeyViewLast: "ready", KeyViewMode: "last", KeyTheme: "dracula"} {
		if got := GetString(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsHelper(s, substr))
}

func containsHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
