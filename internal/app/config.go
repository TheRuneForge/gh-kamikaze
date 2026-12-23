package app

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/gofrs/flock"
)

// ProfileSettings contains opt-in behavior bundled under a user-chosen name.
type ProfileSettings struct {
	ActionLock bool `json:"action_lock"`
}

// Config stores named profiles. Command-line options are applied after these
// settings and therefore always take precedence.
type Config struct {
	Profiles map[string]ProfileSettings `json:"profiles"`
}

type ConfigLoadOptions struct {
	NoInteractive bool
	Quiet         bool
	UseDefault    bool
	DryRun        bool
}

type configLoadContext struct {
	path, confPath string
	reader         *bufio.Reader
	out            io.Writer
	options        ConfigLoadOptions
}

type configFileData struct {
	jsonData, confData         []byte
	jsonExists, confExists     bool
	jsonRepaired, confRepaired bool
}

const (
	defaultProfile       = "default"
	profileConfigPrefix  = "PROFILE."
	actionLockSuffix     = ".ACTION_LOCK"
	maxProfileNameLength = 128
)

// DefaultConfigPath returns the standard per-user JSON configuration path.
func DefaultConfigPath() (string, error) {
	home, err := currentUserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve config directory: %w", err)
	}
	return filepath.Join(home, ".config", "gh", "extensions", "gh-kamikaze", "config.json"), nil
}

// defaultConfPath returns the human-editable configuration path beside JSON.
func defaultConfPath(jsonPath string) string {
	return filepath.Join(filepath.Dir(jsonPath), "gh-kamikaze.conf")
}

// currentUserHomeDir reads the home directory from the operating-system account
// database rather than environment variables that can redirect filesystem access.
func currentUserHomeDir() (string, error) {
	current, err := user.Current()
	if err != nil {
		return "", fmt.Errorf("resolve current user: %w", err)
	}
	home := filepath.Clean(current.HomeDir)
	if !filepath.IsAbs(home) {
		return "", errors.New("current user's home directory is not absolute")
	}
	return home, nil
}

func defaultConfig() Config {
	return Config{Profiles: map[string]ProfileSettings{
		defaultProfile: {ActionLock: false},
	}}
}

func encodeConfig(cfg Config) ([]byte, error) {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode configuration: %w", err)
	}
	return append(data, '\n'), nil
}

// InitConfig creates both configuration layers with all current defaults.
// Neither existing file is overwritten.
func InitConfig() (string, error) {
	path, err := DefaultConfigPath()
	if err != nil {
		return "", err
	}
	return initConfigAt(path)
}

func initConfigAt(path string) (string, error) {
	path = filepath.Clean(path)
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", fmt.Errorf("create config directory %s: %w", dir, err)
	}
	cfg := defaultConfig()
	jsonData, err := encodeConfig(cfg)
	if err != nil {
		return "", err
	}
	confData := []byte(renderConf(cfg, ""))
	confPath := defaultConfPath(path)
	err = withConfigWriteLock(path, func() error {
		if err := requireConfigPathAbsent(path); err != nil {
			return err
		}
		if err := requireConfigPathAbsent(confPath); err != nil {
			return err
		}
		if err := writeExclusive(path, jsonData); err != nil {
			return err
		}
		if err := writeExclusive(confPath, confData); err != nil {
			if rollbackErr := removeConfigIfContentsMatch(path, jsonData); rollbackErr != nil {
				return fmt.Errorf("%w; could not roll back the initial JSON file: %v", err, rollbackErr)
			}
			return err
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return path, nil
}

func writeExclusive(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fmt.Errorf("create config %s: %w", path, err)
	}
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return fmt.Errorf("write config %s: %w", path, err)
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return fmt.Errorf("close config %s: %w", path, err)
	}
	return nil
}

// LoadConfig reconciles the human-editable .conf file and the normalized JSON
// file. If both exist and differ, the user explicitly chooses which is source.
func LoadConfig() (Config, error) {
	return LoadConfigWithOptions(os.Stdin, os.Stdout, ConfigLoadOptions{})
}

func LoadConfigWithOptions(in io.Reader, out io.Writer, options ConfigLoadOptions) (Config, error) {
	if options.Quiet {
		options.NoInteractive = true
		out = io.Discard
	}
	return loadConfigWithIOOptions("", in, out, options)
}

func loadConfigWithIO(path string, in io.Reader, out io.Writer) (Config, error) {
	return loadConfigWithIOOptions(path, in, out, ConfigLoadOptions{})
}

func loadConfigWithIOOptions(path string, in io.Reader, out io.Writer, options ConfigLoadOptions) (Config, error) {
	options, out = normalizeConfigLoadOptions(in, out, options)
	path, confPath, err := resolveConfigPaths(path)
	if err != nil {
		return Config{}, err
	}
	files, err := readConfigSources(path, confPath)
	if err != nil {
		return Config{}, err
	}
	if !files.jsonExists && !files.confExists {
		return defaultConfig(), nil
	}
	load := configLoadContext{path: path, confPath: confPath, reader: bufferedReader(in), out: out, options: options}
	return parseAndReconcileConfig(files, load)
}

func normalizeConfigLoadOptions(in io.Reader, out io.Writer, options ConfigLoadOptions) (ConfigLoadOptions, io.Writer) {
	if inputFile, ok := in.(*os.File); ok && !isTerminal(inputFile) {
		options.NoInteractive = true
	}
	if options.Quiet {
		options.NoInteractive = true
		out = io.Discard
	}
	return options, out
}

func resolveConfigPaths(path string) (string, string, error) {
	if strings.TrimSpace(path) == "" {
		var err error
		path, err = DefaultConfigPath()
		if err != nil {
			return "", "", err
		}
	}
	path = filepath.Clean(path)
	return path, defaultConfPath(path), nil
}

func readConfigSources(path, confPath string) (configFileData, error) {
	jsonData, confData, jsonExists, confExists, err := readConfigFiles(path, confPath)
	if err != nil {
		return configFileData{}, err
	}
	return configFileData{
		jsonData: jsonData, confData: confData,
		jsonExists: jsonExists, confExists: confExists,
		jsonRepaired: jsonExists && hasInvalidJSONBool(jsonData),
		confRepaired: confExists && hasInvalidConfBool(string(confData)),
	}, nil
}

func parseAndReconcileConfig(files configFileData, load configLoadContext) (Config, error) {
	jsonCfg, confCfg, err := parseConfigFiles(files, load)
	if err != nil {
		return Config{}, err
	}
	if files.jsonExists && !files.confExists {
		return loadJSONOnly(load.path, load.confPath, files.jsonData, &jsonCfg, load.out, load.options)
	}
	if files.confExists && !files.jsonExists {
		return loadConfOnly(load.path, load.confPath, files.confData, &confCfg, load.out, load.options)
	}
	return reconcileConfigFiles(files, jsonCfg, confCfg, load)
}

func readConfigFiles(path, confPath string) ([]byte, []byte, bool, bool, error) {
	jsonData, jsonErr := os.ReadFile(path)
	confData, confErr := os.ReadFile(confPath)
	if jsonErr != nil && !errors.Is(jsonErr, os.ErrNotExist) {
		return nil, nil, false, false, fmt.Errorf("read config %s: %w", path, jsonErr)
	}
	if confErr != nil && !errors.Is(confErr, os.ErrNotExist) {
		return nil, nil, false, false, fmt.Errorf("read config %s: %w", confPath, confErr)
	}
	return jsonData, confData, jsonErr == nil, confErr == nil, nil
}

func parseConfigFiles(files configFileData, load configLoadContext) (Config, Config, error) {
	var jsonCfg, confCfg Config
	if files.jsonExists {
		var err error
		jsonCfg, err = parseJSONConfig(files.jsonData, load.path, load.reader, load.out, load.options)
		if err != nil {
			return Config{}, Config{}, err
		}
		if err := validateConfig(jsonCfg, load.path); err != nil {
			return Config{}, Config{}, err
		}
	}
	if files.confExists {
		var err error
		confCfg, err = parseConfWithOptions(string(files.confData), load.confPath, load.reader, load.out, load.options)
		if err != nil {
			return Config{}, Config{}, err
		}
	}
	return jsonCfg, confCfg, nil
}

var configWriteMu sync.Mutex

func persistConfigFiles(files configFileData, load configLoadContext, jsonData, confData []byte) error {
	if load.options.DryRun {
		return nil
	}
	return withConfigWriteLock(load.path, func() error {
		if err := ensureConfigSourceSnapshot(files, load.path, load.confPath); err != nil {
			return err
		}
		jsonTemp, err := prepareAtomicWrite(load.path, jsonData)
		if err != nil {
			return err
		}
		defer func() { _ = os.Remove(jsonTemp) }()
		confTemp, err := prepareAtomicWrite(load.confPath, confData)
		if err != nil {
			return err
		}
		defer func() { _ = os.Remove(confTemp) }()

		if err := ensureConfigSourceSnapshot(files, load.path, load.confPath); err != nil {
			return err
		}
		if err := os.Rename(jsonTemp, load.path); err != nil {
			return fmt.Errorf("replace config %s: %w", load.path, err)
		}
		rollbackJSON := func(cause error) error {
			if rollbackErr := rollbackConfigFile(load.path, jsonData, files.jsonData, files.jsonExists); rollbackErr != nil {
				return fmt.Errorf("%w; JSON rollback was not applied: %v", cause, rollbackErr)
			}
			return cause
		}
		if err := ensureConfigFileSnapshot(load.confPath, files.confData, files.confExists); err != nil {
			return rollbackJSON(err)
		}
		if err := ensureConfigFileSnapshot(load.path, jsonData, true); err != nil {
			return rollbackJSON(err)
		}
		if err := os.Rename(confTemp, load.confPath); err != nil {
			return rollbackJSON(fmt.Errorf("replace config %s: %w", load.confPath, err))
		}
		return nil
	})
}

func withConfigWriteLock(path string, operation func() error) error {
	configWriteMu.Lock()
	defer configWriteMu.Unlock()

	lock := flock.New(path + ".lock")
	locked, err := lock.TryLock()
	if err != nil {
		return fmt.Errorf("lock configuration files before writing: %w", err)
	}
	if !locked {
		return errors.New("another gh-kamikaze process is updating these configuration files; retry after it finishes")
	}
	defer func() { _ = lock.Unlock() }()
	return operation()
}

func requireConfigPathAbsent(path string) error {
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("configuration already exists at %s; it was not changed", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("check config %s: %w", path, err)
	}
	return nil
}

func removeConfigIfContentsMatch(path string, expected []byte) error {
	current, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !bytes.Equal(current, expected) {
		return fmt.Errorf("%s no longer contains the bytes created by this initialization", path)
	}
	return os.Remove(path)
}

func rollbackConfigFile(path string, written, original []byte, originallyExisted bool) error {
	current, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s before rollback: %w", path, err)
	}
	if !bytes.Equal(current, written) {
		return fmt.Errorf("%s changed after this operation wrote it; preserving the newer contents", path)
	}
	if originallyExisted {
		return writeAtomic(path, original)
	}
	return os.Remove(path)
}

func ensureConfigSourceSnapshot(files configFileData, path, confPath string) error {
	if err := ensureConfigFileSnapshot(path, files.jsonData, files.jsonExists); err != nil {
		return err
	}
	return ensureConfigFileSnapshot(confPath, files.confData, files.confExists)
}

func ensureConfigFileSnapshot(path string, data []byte, exists bool) error {
	current, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if exists {
			return fmt.Errorf("configuration file %s changed while it was being read; reload before retrying", path)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("recheck config %s before writing: %w", path, err)
	}
	if !exists || !bytes.Equal(current, data) {
		return fmt.Errorf("configuration file %s changed while it was being read; reload before retrying", path)
	}
	return nil
}

func loadJSONOnly(path, confPath string, jsonData []byte, cfg *Config, out io.Writer, options ConfigLoadOptions) (Config, error) {
	addMissingJSONDefaults(jsonData, cfg, out)
	files := configFileData{jsonData: jsonData, jsonExists: true}
	load := configLoadContext{path: path, confPath: confPath, options: options}
	if err := persistConfigFiles(files, load, mustEncodeConfig(*cfg), []byte(renderConf(*cfg, ""))); err != nil {
		return Config{}, err
	}
	return *cfg, nil
}

func loadConfOnly(path, confPath string, confData []byte, cfg *Config, out io.Writer, options ConfigLoadOptions) (Config, error) {
	addMissingDefaults(cfg, out)
	files := configFileData{confData: confData, confExists: true}
	load := configLoadContext{path: path, confPath: confPath, options: options}
	if err := persistConfigFiles(files, load, mustEncodeConfig(*cfg), []byte(renderConf(*cfg, string(confData)))); err != nil {
		return Config{}, err
	}
	return *cfg, nil
}

func reconcileConfigFiles(files configFileData, jsonCfg, confCfg Config, load configLoadContext) (Config, error) {
	jsonMissing := addMissingJSONDefaults(files.jsonData, &jsonCfg, load.out)
	confMissing := addMissingDefaults(&confCfg, io.Discard)
	if confMissing && !jsonMissing {
		_, _ = fmt.Fprintf(load.out, "[INFO] Missing variable %s; setting it to false\n", profileActionLockKey(defaultProfile))
	}
	if !reflect.DeepEqual(jsonCfg, confCfg) {
		return resolveConfigConflict(files, jsonCfg, confCfg, load)
	}
	if files.jsonRepaired || files.confRepaired || jsonMissing || confMissing {
		if err := persistConfigFiles(files, load, mustEncodeConfig(jsonCfg), []byte(renderConf(jsonCfg, string(files.confData)))); err != nil {
			return Config{}, err
		}
	}
	return jsonCfg, nil
}

func resolveConfigConflict(files configFileData, jsonCfg, confCfg Config, load configLoadContext) (Config, error) {
	if load.options.UseDefault {
		if !load.options.Quiet {
			_, _ = fmt.Fprintln(load.out, "[INFO] Configuration conflict; conflicting values use false (default)")
		}
		resolved := resolveDefaultConfigConflict(jsonCfg, confCfg)
		if err := persistConfigFiles(files, load, mustEncodeConfig(resolved), []byte(renderConf(resolved, string(files.confData)))); err != nil {
			return Config{}, err
		}
		return resolved, nil
	}
	if load.options.NoInteractive {
		return Config{}, errors.New("configuration files differ; use --use-default to resolve without a prompt")
	}
	_, _ = fmt.Fprintln(load.out, "Configuration files differ:")
	_, _ = fmt.Fprintln(load.out, "1. Use gh-kamikaze.conf and overwrite config.json")
	_, _ = fmt.Fprintln(load.out, "2. Use config.json and update gh-kamikaze.conf")
	_, _ = fmt.Fprintln(load.out, "3. Cancel")
	_, _ = fmt.Fprint(load.out, "Select an option [1/2/3]: ")
	choice, err := load.reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("read configuration choice: %w", err)
	}
	switch strings.TrimSpace(choice) {
	case "1":
		if err := persistConfigFiles(files, load, mustEncodeConfig(confCfg), []byte(renderConf(confCfg, string(files.confData)))); err != nil {
			return Config{}, err
		}
		return confCfg, nil
	case "2":
		if err := persistConfigFiles(files, load, mustEncodeConfig(jsonCfg), []byte(renderConf(jsonCfg, string(files.confData)))); err != nil {
			return Config{}, err
		}
		return jsonCfg, nil
	default:
		return Config{}, errors.New("configuration synchronization cancelled; no files were changed")
	}
}

func resolveDefaultConfigConflict(jsonCfg, confCfg Config) Config {
	resolved := Config{Profiles: make(map[string]ProfileSettings)}
	for name, left := range jsonCfg.Profiles {
		right, exists := confCfg.Profiles[name]
		if !exists || left.ActionLock == right.ActionLock {
			resolved.Profiles[name] = left
		} else {
			resolved.Profiles[name] = ProfileSettings{}
		}
	}
	for name, right := range confCfg.Profiles {
		if _, exists := jsonCfg.Profiles[name]; !exists {
			resolved.Profiles[name] = right
		}
	}
	addMissingDefaults(&resolved, io.Discard)
	return resolved
}

func hasInvalidJSONBool(data []byte) bool {
	var raw struct {
		Profiles map[string]map[string]json.RawMessage `json:"profiles"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return false
	}
	for _, fields := range raw.Profiles {
		value, ok := fields["action_lock"]
		if !ok {
			continue
		}
		switch strings.TrimSpace(string(value)) {
		case "true", "false":
		default:
			return true
		}
	}
	return false
}

func hasInvalidConfBool(contents string) bool {
	scanner := bufio.NewScanner(strings.NewReader(contents))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, rawValue, ok := splitAssignment(line)
		if !ok {
			continue
		}
		parts := strings.Split(key, ".")
		if len(parts) < 3 || !strings.EqualFold(parts[0], "PROFILE") || !strings.EqualFold(parts[len(parts)-1], "ACTION_LOCK") {
			continue
		}
		value, err := unquoteValue(rawValue)
		if err != nil {
			return true
		}
		switch strings.ToLower(value) {
		case "true", "false":
		default:
			return true
		}
	}
	return false
}

func mustEncodeConfig(cfg Config) []byte {
	data, _ := encodeConfig(cfg)
	return data
}

func validateConfig(cfg Config, path string) error {
	for name := range cfg.Profiles {
		if err := validateProfileName(name); err != nil {
			return fmt.Errorf("%w in %s", err, path)
		}
	}
	return nil
}

func validateProfileName(name string) error {
	if name == "" || name != strings.TrimSpace(name) || strings.ContainsAny(name, "=\r\n") || len(name) > maxProfileNameLength {
		return fmt.Errorf("invalid profile name %q (maximum %d bytes)", name, maxProfileNameLength)
	}
	return nil
}

func addMissingDefaults(cfg *Config, out io.Writer) bool {
	changed := false
	if cfg.Profiles == nil {
		cfg.Profiles = map[string]ProfileSettings{}
	}
	if _, ok := cfg.Profiles[defaultProfile]; !ok {
		_, _ = fmt.Fprintf(out, "[INFO] Missing variable %s; setting it to false\n", profileActionLockKey(defaultProfile))
		cfg.Profiles[defaultProfile] = ProfileSettings{ActionLock: false}
		changed = true
	}
	return changed
}

func addMissingJSONDefaults(data []byte, cfg *Config, out io.Writer) bool {
	var raw struct {
		Profiles map[string]map[string]json.RawMessage `json:"profiles"`
	}
	_ = json.Unmarshal(data, &raw)
	changed := addMissingDefaults(cfg, out)
	for name, settings := range cfg.Profiles {
		if _, ok := raw.Profiles[name]["action_lock"]; ok {
			continue
		}
		if name != defaultProfile || raw.Profiles[name] != nil {
			_, _ = fmt.Fprintf(out, "[INFO] Missing variable %s; setting it to false\n", profileActionLockKey(name))
		}
		settings.ActionLock = false
		cfg.Profiles[name] = settings
		changed = true
	}
	return changed
}

func parseConf(contents, path string) (Config, error) {
	return parseConfWithOptions(contents, path, os.Stdin, os.Stdout, ConfigLoadOptions{})
}

func parseConfWithOptions(contents, path string, in io.Reader, out io.Writer, options ConfigLoadOptions) (Config, error) {
	load := configLoadContext{path: path, reader: bufferedReader(in), out: out, options: options}
	return parseConfEntries(contents, load)
}

func bufferedReader(in io.Reader) *bufio.Reader {
	if reader, ok := in.(*bufio.Reader); ok {
		return reader
	}
	return bufio.NewReader(in)
}

func parseConfEntries(contents string, load configLoadContext) (Config, error) {
	cfg := Config{Profiles: make(map[string]ProfileSettings)}
	seen := make(map[string]bool)
	scanner := bufio.NewScanner(strings.NewReader(contents))
	for lineNo := 1; scanner.Scan(); lineNo++ {
		line := strings.TrimSpace(scanner.Text())
		if isIgnorableConfLine(line) {
			continue
		}
		if err := parseConfEntry(line, load.path, lineNo, load, &cfg, seen); err != nil {
			return Config{}, err
		}
	}
	if err := scanner.Err(); err != nil {
		return Config{}, fmt.Errorf("read %s: %w", load.path, err)
	}
	return cfg, nil
}

func isIgnorableConfLine(line string) bool {
	return line == "" || strings.HasPrefix(line, "#")
}

func parseConfEntry(line, path string, lineNo int, load configLoadContext, cfg *Config, seen map[string]bool) error {
	key, rawValue, ok := splitAssignment(line)
	if !ok {
		return fmt.Errorf("parse %s:%d: expected VARIABLE=value", path, lineNo)
	}
	parts := strings.Split(key, ".")
	if len(parts) < 3 || !strings.EqualFold(parts[0], "PROFILE") || !strings.EqualFold(parts[len(parts)-1], "ACTION_LOCK") {
		return fmt.Errorf("parse %s:%d: unknown configuration variable %q", path, lineNo, key)
	}
	profile := strings.TrimSpace(strings.Join(parts[1:len(parts)-1], "."))
	if err := validateProfileName(profile); err != nil {
		return fmt.Errorf("parse %s:%d: %w", path, lineNo, err)
	}
	canonical := profileActionLockKey(profile)
	if seen[canonical] {
		return fmt.Errorf("parse %s:%d: duplicate variable %s", path, lineNo, canonical)
	}
	seen[canonical] = true
	value, err := unquoteValue(rawValue)
	if err != nil {
		value = rawValue
		enabled, resolveErr := resolveInvalidBool(canonical, value, path, lineNo, load.reader, load.out, load.options)
		if resolveErr != nil {
			return resolveErr
		}
		setProfileActionLock(cfg, profile, enabled)
		return nil
	}
	enabled, err := parseBooleanValue(value)
	if err != nil {
		enabled, err = resolveInvalidBool(canonical, value, path, lineNo, load.reader, load.out, load.options)
		if err != nil {
			return err
		}
	}
	setProfileActionLock(cfg, profile, enabled)
	return nil
}

func parseBooleanValue(value string) (bool, error) {
	switch strings.ToLower(value) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, fmt.Errorf("invalid boolean value %q", value)
	}
}

func setProfileActionLock(cfg *Config, profile string, enabled bool) {
	settings := cfg.Profiles[profile]
	settings.ActionLock = enabled
	cfg.Profiles[profile] = settings
}

func parseJSONConfig(data []byte, path string, in io.Reader, out io.Writer, options ConfigLoadOptions) (Config, error) {
	profiles, err := decodeJSONProfiles(data, path)
	if err != nil {
		return Config{}, err
	}
	return parseJSONProfiles(profiles, path, in, out, options)
}

func decodeJSONProfiles(data []byte, path string) (map[string]json.RawMessage, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}
	if root == nil {
		return nil, fmt.Errorf("parse config %s: top-level value must be an object", path)
	}
	profiles := make(map[string]json.RawMessage)
	if raw, ok := root["profiles"]; ok && string(raw) != "null" {
		if err := json.Unmarshal(raw, &profiles); err != nil || profiles == nil {
			return nil, fmt.Errorf("parse config %s: profiles must be an object", path)
		}
	}
	return profiles, nil
}

func parseJSONProfiles(profiles map[string]json.RawMessage, path string, in io.Reader, out io.Writer, options ConfigLoadOptions) (Config, error) {
	cfg := Config{Profiles: make(map[string]ProfileSettings)}
	for name, rawSettings := range profiles {
		settings, err := parseJSONProfile(name, rawSettings, path, in, out, options)
		if err != nil {
			return Config{}, err
		}
		cfg.Profiles[name] = settings
	}
	return cfg, nil
}

func parseJSONProfile(name string, rawSettings json.RawMessage, path string, in io.Reader, out io.Writer, options ConfigLoadOptions) (ProfileSettings, error) {
	if err := validateProfileName(name); err != nil {
		return ProfileSettings{}, fmt.Errorf("parse config %s: %w", path, err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(rawSettings, &fields); err != nil || fields == nil {
		return ProfileSettings{}, fmt.Errorf("parse config %s: profile %q must be an object", path, name)
	}
	rawValue, exists := fields["action_lock"]
	if !exists {
		return ProfileSettings{}, nil
	}
	switch strings.TrimSpace(string(rawValue)) {
	case "true":
		return ProfileSettings{ActionLock: true}, nil
	case "false":
		return ProfileSettings{ActionLock: false}, nil
	default:
		enabled, err := resolveInvalidBool(profileActionLockKey(name), strings.TrimSpace(string(rawValue)), path, 0, in, out, options)
		if err != nil {
			return ProfileSettings{}, err
		}
		return ProfileSettings{ActionLock: enabled}, nil
	}
}

func resolveInvalidBool(variable, value, path string, line int, in io.Reader, out io.Writer, options ConfigLoadOptions) (bool, error) {
	location := path
	if line > 0 {
		location = fmt.Sprintf("%s:%d", path, line)
	}

	if options.UseDefault {
		if !options.Quiet {
			_, _ = fmt.Fprintf(out, "[INFO] Invalid value for %s in %s; using false (default)\n", variable, location)
		}
		return false, nil
	}
	if options.NoInteractive {
		return false, fmt.Errorf("%s: variable %s has invalid value %q; expected true or false (default: false)", location, variable, value)
	}

	_, _ = fmt.Fprintf(out, "[WARNING] Variable found but value could not be interpreted:\n%s=%s\n\nAllowed values:\n  1. true\n  2. false (default)\n  3. Cancel\nSelect an option [1/2/3]: ", variable, value)
	reader, ok := in.(*bufio.Reader)
	if !ok {
		reader = bufio.NewReader(in)
	}
	choice, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, fmt.Errorf("read value selection: %w", err)
	}

	switch strings.TrimSpace(choice) {
	case "1":
		return true, nil
	case "2":
		return false, nil
	default:
		return false, fmt.Errorf("configuration value selection cancelled for %s; no files were changed", variable)
	}
}

func splitAssignment(line string) (string, string, bool) {
	eq := strings.IndexByte(line, '=')
	if eq < 1 {
		return "", "", false
	}
	return strings.TrimSpace(line[:eq]), strings.TrimSpace(line[eq+1:]), true
}

func unquoteValue(raw string) (string, error) {
	value, _ := splitValueComment(strings.TrimSpace(raw))
	value = strings.TrimSpace(value)
	if value == "" {
		return "", errors.New("configuration value cannot be empty")
	}
	if value[0] == '"' || value[0] == '\'' {
		quote := value[0]
		if len(value) < 2 || value[len(value)-1] != quote {
			return "", errors.New("unterminated quoted value")
		}
		value = value[1 : len(value)-1]
	}
	return value, nil
}

func renderConf(cfg Config, existing string) string {
	values := make(map[string]string)
	for name, settings := range cfg.Profiles {
		values[profileActionLockKey(name)] = strconv.FormatBool(settings.ActionLock)
	}
	var output strings.Builder
	seen := make(map[string]bool)
	scanner := bufio.NewScanner(strings.NewReader(existing))
	for scanner.Scan() {
		renderConfLine(scanner.Text(), values, seen, &output)
	}
	appendMissingConfKeys(cfg, values, seen, &output)
	return output.String()
}

func renderConfLine(line string, values map[string]string, seen map[string]bool, output *strings.Builder) {
	key, _, ok := splitAssignment(line)
	if !ok {
		output.WriteString(line + "\n")
		return
	}
	canonical := canonicalConfKey(key)
	value, known := values[canonical]
	if !known {
		if isProfileActionLockKey(key) {
			eq := strings.IndexByte(line, '=')
			_, comment := splitValueComment(strings.TrimSpace(line[eq+1:]))
			if comment != "" {
				output.WriteString(comment + "\n")
			}
			return
		}
		output.WriteString(line + "\n")
		return
	}
	eq := strings.IndexByte(line, '=')
	right := line[eq+1:]
	leading := right[:len(right)-len(strings.TrimLeft(right, " \t"))]
	_, comment := splitValueComment(strings.TrimSpace(right))
	output.WriteString(line[:eq+1] + leading + value)
	if comment != "" {
		output.WriteString(" " + comment)
	}
	output.WriteByte('\n')
	seen[canonical] = true
}

func appendMissingConfKeys(cfg Config, values map[string]string, seen map[string]bool, output *strings.Builder) {
	for _, name := range sortedProfileNames(cfg.Profiles) {
		key := profileActionLockKey(name)
		if seen[key] {
			continue
		}
		if output.Len() > 0 && !strings.HasSuffix(output.String(), "\n\n") {
			output.WriteByte('\n')
		}
		output.WriteString("# Enable GitHub Actions Lock for the " + name + " profile.\n")
		output.WriteString(key + "=" + values[key] + "\n")
	}
}

func profileActionLockKey(name string) string {
	return profileConfigPrefix + name + actionLockSuffix
}

func isProfileActionLockKey(key string) bool {
	parts := strings.Split(strings.TrimSpace(key), ".")
	return len(parts) >= 3 && strings.EqualFold(parts[0], "PROFILE") && strings.EqualFold(parts[len(parts)-1], "ACTION_LOCK")
}

func canonicalConfKey(key string) string {
	parts := strings.Split(strings.TrimSpace(key), ".")
	if len(parts) >= 3 && strings.EqualFold(parts[0], "PROFILE") && strings.EqualFold(parts[len(parts)-1], "ACTION_LOCK") {
		return profileActionLockKey(strings.TrimSpace(strings.Join(parts[1:len(parts)-1], ".")))
	}
	return key
}

func splitValueComment(value string) (string, string) {
	quote := byte(0)
	for i := 0; i < len(value); i++ {
		switch value[i] {
		case '\'', '"':
			switch quote {
			case 0:
				quote = value[i]
			case value[i]:
				quote = 0
			}
		case '#':
			if quote == 0 && (i == 0 || value[i-1] == ' ' || value[i-1] == '\t') {
				return strings.TrimSpace(value[:i]), strings.TrimSpace(value[i:])
			}
		}
	}
	return strings.TrimSpace(value), ""
}

func sortedProfileNames(profiles map[string]ProfileSettings) []string {
	names := make([]string, 0, len(profiles))
	for name := range profiles {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func writeAtomic(path string, data []byte) error {
	tmp, err := prepareAtomicWrite(path, data)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp) }()
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("replace config %s: %w", path, err)
	}
	return nil
}

func prepareAtomicWrite(path string, data []byte) (string, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", fmt.Errorf("create config directory %s: %w", dir, err)
	}
	file, err := os.CreateTemp(dir, ".gh-kamikaze-config-*")
	if err != nil {
		return "", fmt.Errorf("create temporary config for %s: %w", path, err)
	}
	tmp := file.Name()
	cleanup := func(cause error) (string, error) {
		_ = file.Close()
		_ = os.Remove(tmp)
		return "", cause
	}
	if err := file.Chmod(0600); err != nil {
		return cleanup(fmt.Errorf("set permissions on temporary config: %w", err))
	}
	if _, err := file.Write(data); err != nil {
		return cleanup(fmt.Errorf("write temporary config: %w", err))
	}
	if err := file.Sync(); err != nil {
		return cleanup(fmt.Errorf("sync temporary config: %w", err))
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("close temporary config: %w", err)
	}
	return tmp, nil
}

// ResolveProfile returns the selected profile settings. The default profile
// is always present after configuration normalization.
func ResolveProfile(name string, profiles map[string]ProfileSettings) (ProfileSettings, error) {
	if name == "" {
		name = defaultProfile
	}
	settings, ok := profiles[name]
	if ok {
		return settings, nil
	}
	if name == defaultProfile {
		return ProfileSettings{}, nil
	}
	return ProfileSettings{}, fmt.Errorf("unknown profile %q; define it in ~/.config/gh/extensions/gh-kamikaze/config.json or select --profile default", name)
}
