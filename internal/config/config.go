package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/spf13/viper"
)

const (
	KeyAutoRefreshSeconds = "auto-refresh-seconds"
	KeyRefreshInterval    = "refresh-interval" // Deprecated: use KeyAutoRefreshSeconds.
	KeyAutoRefresh        = "auto-refresh"     // Deprecated: use KeyAutoRefreshSeconds.
	KeyNoAutoRefresh      = "no-auto-refresh"  // Deprecated: use KeyAutoRefreshSeconds.
	KeySkipVersionCheck   = "skip-version-check"
	KeySkipUpdateCheck    = "skip-update-check"
	KeyDebug              = "debug"

	KeyDatabasePath           = "database.path"
	KeyOutputFormat           = "output.format"
	KeyTheme                  = "theme"
	KeyTreeShowPriority       = "tree.showPriority"
	KeyTreeShowColumns        = "tree.showColumns"
	KeyTreeColumnsLastUpdated = "tree.columns.lastUpdated"
	KeyTreeColumnsAssignee    = "tree.columns.assignee"
	KeyTreeColumnsComments    = "tree.columns.comments"
	KeyTreeLabelColumns       = "tree.labelColumns"

	// Backend selection keys
	KeyBeadsBackend                  = "beads.backend"                       // "bd" or "br", empty means auto-detect
	KeyBdUnsupportedVersionWarnShown = "beads.bd_unsupported_version_warned" // true if user has seen the bd > 0.38.0 warning

	// Layout
	KeyLayoutMode = "layout.mode" // "wide" (default) or "tall"
	KeyViewMode   = "view.mode"   // Startup view: "last" (default), "all", "active" or "ready"
	KeyViewLast   = "view.last"   // View mode saved on v/V, restored when view.mode is "last"
)

const (
	// DefaultAutoRefreshSeconds is the default auto-refresh interval in seconds.
	// Exported so UI can use same default as fallback.
	DefaultAutoRefreshSeconds = 10
	// ViewModeLast is the view.mode value that restores the last used view.
	ViewModeLast = "last"
	envPrefix    = "AB"
)

type initSettings struct {
	workingDir        string
	projectConfigPath string
	userConfigPath    string
}

// Option configures Initialize behaviour. Useful for tests to override paths.
type Option func(*initSettings)

// WithWorkingDir overrides the directory used for project config discovery.
func WithWorkingDir(dir string) Option {
	return func(cfg *initSettings) {
		cfg.workingDir = dir
	}
}

// WithProjectConfig explicitly sets the project config path instead of discovery.
func WithProjectConfig(path string) Option {
	return func(cfg *initSettings) {
		cfg.projectConfigPath = path
	}
}

// WithUserConfig overrides the default user config path.
func WithUserConfig(path string) Option {
	return func(cfg *initSettings) {
		cfg.userConfigPath = path
	}
}

var (
	configOnce sync.Once
	configMu   sync.RWMutex
	configInst *viper.Viper
	initErr    error

	// userConfigPathOverride is used by tests to override the user config path.
	// nolint:unused // Used in tests via reset()
	userConfigPathOverride string
)

// Initialize loads configuration using the precedence:
// defaults < user config < project config < environment variables < overrides.
func Initialize(opts ...Option) error {
	configOnce.Do(func() {
		settings := initSettings{}
		for _, opt := range opts {
			opt(&settings)
		}
		initErr = configure(&settings)
	})
	return initErr
}

// ApplyOverrides injects values typically coming from CLI flags.
func ApplyOverrides(overrides map[string]any) error {
	if len(overrides) == 0 {
		return nil
	}
	if err := Initialize(); err != nil {
		return err
	}
	configMu.Lock()
	defer configMu.Unlock()
	if configInst == nil {
		return fmt.Errorf("configuration not initialized")
	}
	for k, v := range overrides {
		configInst.Set(k, v)
	}
	return nil
}

// GetString fetches a string configuration value, initializing on demand.
func GetString(key string) string {
	v, err := getViper()
	if err != nil {
		return ""
	}
	return v.GetString(key)
}

// GetBool fetches a bool configuration value, initializing on demand.
func GetBool(key string) bool {
	v, err := getViper()
	if err != nil {
		return false
	}
	return v.GetBool(key)
}

// GetInt fetches an integer configuration value, initializing on demand.
func GetInt(key string) int {
	v, err := getViper()
	if err != nil {
		return 0
	}
	return v.GetInt(key)
}

// GetDuration fetches a duration configuration value, initializing on demand.
func GetDuration(key string) time.Duration {
	v, err := getViper()
	if err != nil {
		return 0
	}
	return v.GetDuration(key)
}

// UnmarshalKey decodes a configuration key into the supplied target.
func UnmarshalKey(key string, target any) error {
	v, err := getViper()
	if err != nil {
		return err
	}
	return v.UnmarshalKey(key, target)
}

// Set updates a configuration key at runtime, initializing on demand.
func Set(key string, value any) error {
	if err := Initialize(); err != nil {
		return err
	}
	configMu.Lock()
	defer configMu.Unlock()
	if configInst == nil {
		return fmt.Errorf("configuration not initialized")
	}
	configInst.Set(key, value)
	return nil
}

func configure(settings *initSettings) error {
	workingDir := strings.TrimSpace(settings.workingDir)
	if workingDir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("determine working directory: %w", err)
		}
		workingDir = wd
	}

	userConfigPath := strings.TrimSpace(settings.userConfigPath)
	if userConfigPath == "" {
		path, err := defaultUserConfigPath()
		if err != nil {
			return err
		}
		userConfigPath = path
	}

	projectConfigPath := strings.TrimSpace(settings.projectConfigPath)
	if projectConfigPath == "" {
		path, err := findProjectConfig(workingDir)
		if err != nil {
			return err
		}
		projectConfigPath = path
	}

	v := viper.New()
	v.SetConfigType("yaml")
	setDefaults(v)
	v.SetEnvPrefix(envPrefix)
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_", "-", "_"))
	v.AutomaticEnv()

	if err := mergeConfigFile(v, userConfigPath); err != nil {
		return fmt.Errorf("load user config: %w", err)
	}
	if err := mergeConfigFile(v, projectConfigPath); err != nil {
		return fmt.Errorf("load project config: %w", err)
	}
	applyLegacyAutoRefreshConfig(v)

	configMu.Lock()
	defer configMu.Unlock()
	configInst = v
	return nil
}

func mergeConfigFile(v *viper.Viper, path string) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("stat %s: %w", path, err)
	}
	if info.IsDir() {
		return fmt.Errorf("config path %s is a directory", path)
	}
	//nolint:gosec // G304: Config loader intentionally reads user and project config files
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	if err := v.MergeConfig(bytes.NewReader(data)); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	return nil
}

func defaultUserConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("determine user home: %w", err)
	}
	return filepath.Join(home, ".abacus", "config.yaml"), nil
}

func findProjectConfig(startDir string) (string, error) {
	if strings.TrimSpace(startDir) == "" {
		return "", nil
	}
	dir := startDir
	for {
		candidate := filepath.Join(dir, ".abacus", "config.yaml")
		info, err := os.Stat(candidate)
		if err == nil {
			if info.IsDir() {
				return "", fmt.Errorf("config path %s is a directory", candidate)
			}
			return candidate, nil
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("stat %s: %w", candidate, err)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", nil
		}
		dir = parent
	}
}

func setDefaults(v *viper.Viper) {
	v.SetDefault(KeySkipVersionCheck, false)
	v.SetDefault(KeySkipUpdateCheck, false)
	v.SetDefault(KeyDebug, false)
	v.SetDefault(KeyOutputFormat, "rich")
	v.SetDefault(KeyAutoRefreshSeconds, DefaultAutoRefreshSeconds)
	v.SetDefault(KeyTheme, "tokyonight")
	v.SetDefault(KeyTreeShowPriority, true)
	v.SetDefault(KeyTreeShowColumns, true)
	v.SetDefault(KeyTreeColumnsLastUpdated, true)
	v.SetDefault(KeyTreeColumnsAssignee, true)
	v.SetDefault(KeyTreeColumnsComments, true)
	v.SetDefault(KeyTreeLabelColumns, []map[string]any{})
	v.SetDefault(KeyBeadsBackend, "")                     // Empty means auto-detect
	v.SetDefault(KeyBdUnsupportedVersionWarnShown, false) // One-time warning not yet shown
	v.SetDefault(KeyLayoutMode, "wide")
	v.SetDefault(KeyViewMode, ViewModeLast)
}

func getViper() (*viper.Viper, error) {
	if err := Initialize(); err != nil {
		return nil, err
	}
	configMu.RLock()
	defer configMu.RUnlock()
	if configInst == nil {
		return nil, fmt.Errorf("configuration not initialized")
	}
	return configInst, nil
}

// reset clears package state for tests.
//
//nolint:unused // Used in config_test.go
func reset() {
	configMu.Lock()
	defer configMu.Unlock()
	configInst = nil
	initErr = nil
	configOnce = sync.Once{}
	userConfigPathOverride = ""
}

// ResetForTesting clears package state for tests in other packages.
// Returns a cleanup function that should be deferred.
func ResetForTesting(t interface{ TempDir() string }) func() {
	reset()
	tmp := t.TempDir()
	_ = Initialize(
		WithWorkingDir(tmp),
		WithUserConfig(filepath.Join(tmp, "user-config.yaml")),
	)
	return reset
}

// setUserConfigPathOverride sets the user config path for tests.
//
//nolint:unused // Used in config_test.go
func setUserConfigPathOverride(path string) {
	userConfigPathOverride = path
}

func applyLegacyAutoRefreshConfig(v *viper.Viper) {
	if v == nil {
		return
	}
	if hasExplicitAutoRefreshSeconds(v) {
		return
	}
	if v.IsSet(KeyNoAutoRefresh) && v.GetBool(KeyNoAutoRefresh) {
		v.Set(KeyAutoRefreshSeconds, 0)
		return
	}
	if v.IsSet(KeyAutoRefresh) && !v.GetBool(KeyAutoRefresh) {
		v.Set(KeyAutoRefreshSeconds, 0)
		return
	}
	if v.IsSet(KeyRefreshInterval) {
		seconds := durationToSeconds(v.GetDuration(KeyRefreshInterval))
		v.Set(KeyAutoRefreshSeconds, seconds)
	}
}

func hasExplicitAutoRefreshSeconds(v *viper.Viper) bool {
	if v.InConfig(KeyAutoRefreshSeconds) {
		return true
	}
	envKey := autoRefreshSecondsEnvKey()
	if _, ok := os.LookupEnv(envKey); ok {
		return true
	}
	return false
}

func autoRefreshSecondsEnvKey() string {
	replacer := strings.NewReplacer(".", "_", "-", "_")
	return strings.ToUpper(envPrefix) + "_" + strings.ToUpper(replacer.Replace(KeyAutoRefreshSeconds))
}

func durationToSeconds(d time.Duration) int {
	if d <= 0 {
		return 0
	}
	seconds := int(d / time.Second)
	if d%time.Second != 0 {
		seconds++
	}
	if seconds <= 0 {
		seconds = 1
	}
	return seconds
}

// SaveTheme persists the theme name to the appropriate config file.
// If a project config (.abacus/config.yaml) exists, it updates that file.
// Otherwise, it updates the user config (~/.abacus/config.yaml).
// The user config directory is auto-created if needed, but project config
// directories are never auto-created.
func SaveTheme(themeName string) error {
	targetPath, err := findWritableConfigPath()
	if err != nil {
		return fmt.Errorf("find config path: %w", err)
	}

	// Create a fresh viper instance for this file only
	v := viper.New()
	v.SetConfigType("yaml")
	v.SetConfigFile(targetPath)

	// Read existing config (if any) to preserve other settings
	_ = v.ReadInConfig() // ignore error if file doesn't exist

	// Set the theme value
	v.Set(KeyTheme, themeName)

	// Ensure directory exists (safe for user config, project config dir must exist)
	dir := filepath.Dir(targetPath)
	//nolint:gosec // G301: User config directory needs standard permissions
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}

	// Write config using viper's WriteConfigAs
	if err := v.WriteConfigAs(targetPath); err != nil {
		return fmt.Errorf("write config: %w", err)
	}

	return nil
}

// findWritableConfigPath determines which config file to write to.
// Returns project config path if it exists, otherwise user config path.
func findWritableConfigPath() (string, error) {
	// Check for project config first
	wd, err := os.Getwd()
	if err == nil {
		projectPath, err := findProjectConfig(wd)
		if err == nil && projectPath != "" {
			return projectPath, nil
		}
	}

	// Fall back to user config (use override if set by tests)
	if userConfigPathOverride != "" {
		return userConfigPathOverride, nil
	}
	return defaultUserConfigPath()
}

func localProjectConfigPath() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("get working directory: %w", err)
	}

	beadsDir := findBeadsDir(wd)
	if beadsDir == "" {
		return "", fmt.Errorf("no .beads directory found - not a beads project")
	}
	return filepath.Join(filepath.Dir(beadsDir), ".abacus", "config.yaml"), nil
}

// SaveBackend persists the backend name to the project config file.
// Unlike SaveTheme(), this ALWAYS saves to project config (.abacus/config.yaml)
// because backend selection is inherently per-project.
// Returns error if no .beads directory is found (not a beads project).
func SaveBackend(backend string) error {
	targetPath, err := localProjectConfigPath()
	if err != nil {
		return err
	}

	// Create a fresh viper instance for this file only
	v := viper.New()
	v.SetConfigType("yaml")
	v.SetConfigFile(targetPath)

	// Read existing config (if any) to preserve other settings
	_ = v.ReadInConfig() // ignore error if file doesn't exist

	// Set the backend value
	v.Set(KeyBeadsBackend, backend)

	// Create .abacus/ directory if needed
	dir := filepath.Dir(targetPath)
	//nolint:gosec // G301: Config directory needs standard permissions
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}

	// Write config
	if err := v.WriteConfigAs(targetPath); err != nil {
		return fmt.Errorf("write config: %w", err)
	}

	return nil
}

// SaveBdUnsupportedVersionWarned persists the warning flag to user config.
// This is stored in user config (~/.abacus/config.yaml) since it's a one-time
// user notification, not a per-project setting.
func SaveBdUnsupportedVersionWarned() error {
	targetPath, err := defaultUserConfigPath()
	if err != nil {
		return fmt.Errorf("get user config path: %w", err)
	}

	// Create a fresh viper instance for this file only
	v := viper.New()
	v.SetConfigType("yaml")
	v.SetConfigFile(targetPath)

	// Read existing config (if any) to preserve other settings
	_ = v.ReadInConfig() // ignore error if file doesn't exist

	// Set the warning flag
	v.Set(KeyBdUnsupportedVersionWarnShown, true)

	// Create ~/.abacus/ directory if needed
	dir := filepath.Dir(targetPath)
	//nolint:gosec // G301: User config directory needs standard permissions
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}

	// Write config
	if err := v.WriteConfigAs(targetPath); err != nil {
		return fmt.Errorf("write config: %w", err)
	}

	return nil
}

// SaveColumns persists column configuration to the local project config file.
// Column layout is project-specific, so this creates .abacus/config.yaml when
// the current working directory is inside a beads project.
func SaveColumns(showColumns bool, builtins map[string]bool, labelColumns []map[string]any) error {
	targetPath, err := localProjectConfigPath()
	if err != nil {
		return err
	}

	v := viper.New()
	v.SetConfigType("yaml")
	v.SetConfigFile(targetPath)
	_ = v.ReadInConfig()

	v.Set(KeyTreeShowColumns, showColumns)
	for key, enabled := range builtins {
		v.Set(key, enabled)
	}
	if labelColumns != nil {
		v.Set(KeyTreeLabelColumns, labelColumns)
	} else {
		v.Set(KeyTreeLabelColumns, []map[string]any{})
	}

	dir := filepath.Dir(targetPath)
	//nolint:gosec // G301: Config directory needs standard permissions
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}

	if err := v.WriteConfigAs(targetPath); err != nil {
		return fmt.Errorf("write config: %w", err)
	}

	return nil
}

// SaveLayout persists the layout mode to user config (~/.abacus/config.yaml).
// Layout preference is always per-user, never per-project.
func SaveLayout(mode string) error {
	targetPath := userConfigPathOverride
	if targetPath == "" {
		path, err := defaultUserConfigPath()
		if err != nil {
			return fmt.Errorf("get user config path: %w", err)
		}
		targetPath = path
	}

	v := viper.New()
	v.SetConfigType("yaml")
	v.SetConfigFile(targetPath)

	_ = v.ReadInConfig() // ignore error if file doesn't exist

	v.Set(KeyLayoutMode, mode)

	dir := filepath.Dir(targetPath)
	//nolint:gosec // G301: User config directory needs standard permissions
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}

	if err := v.WriteConfigAs(targetPath); err != nil {
		return fmt.Errorf("write config: %w", err)
	}

	return nil
}

// GetProjectString reads a string value from project config ONLY.
// Unlike GetString(), this does not merge with user config or env vars.
// Returns empty string if no project config exists or key not found.
func GetProjectString(key string) string {
	wd, err := os.Getwd()
	if err != nil {
		return ""
	}

	projectPath, err := findProjectConfig(wd)
	if err != nil || projectPath == "" {
		return ""
	}

	// Create a fresh viper instance to read only project config
	v := viper.New()
	v.SetConfigType("yaml")
	v.SetConfigFile(projectPath)

	if err := v.ReadInConfig(); err != nil {
		return ""
	}

	return v.GetString(key)
}

// findBeadsDir walks up from startDir looking for a .beads directory.
// Returns the full path to the .beads directory if found, empty string otherwise.
func findBeadsDir(startDir string) string {
	if strings.TrimSpace(startDir) == "" {
		return ""
	}
	dir := startDir
	for {
		candidate := filepath.Join(dir, ".beads")
		info, err := os.Stat(candidate)
		if err == nil && info.IsDir() {
			return candidate
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}
