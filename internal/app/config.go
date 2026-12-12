package app

import (
	"bufio"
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

const (
	defaultProfile      = "default"
	profileConfigPrefix = "PROFILE."
	actionLockSuffix    = ".ACTION_LOCK"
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
	if _, err := os.Stat(path); err == nil {
		return "", fmt.Errorf("configuration already exists at %s; it was not changed", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("check config %s: %w", path, err)
	}
	if _, err := os.Stat(confPath); err == nil {
		return "", fmt.Errorf("configuration already exists at %s; it was not changed", confPath)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("check config %s: %w", confPath, err)
	}
	if err := writeExclusive(path, jsonData); err != nil {
		return "", err
	}
	if err := writeExclusive(confPath, confData); err != nil {
		_ = os.Remove(path)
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
	if inputFile, ok := in.(*os.File); ok && !isTerminal(inputFile) {
		options.NoInteractive = true
	}
	if options.Quiet {
		options.NoInteractive = true
		out = io.Discard
	}
	if strings.TrimSpace(path) == "" {
		var err error
		path, err = DefaultConfigPath()
		if err != nil {
			return Config{}, err
		}
	}
	path = filepath.Clean(path)
	confPath := defaultConfPath(path)
	jsonData, confData, jsonExists, confExists, err := readConfigFiles(path, confPath)
	if err != nil {
		return Config{}, err
	}
	if !jsonExists && !confExists {
		return defaultConfig(), nil
	}
	reader := bufio.NewReader(in)
	jsonCfg, confCfg, err := parseConfigFiles(jsonData, confData, path, confPath, jsonExists, confExists, reader, out, options)
	if err != nil {
		return Config{}, err
	}
	jsonRepaired := jsonExists && hasInvalidJSONBool(jsonData)
	confRepaired := confExists && hasInvalidConfBool(string(confData))
	if jsonExists && !confExists {
		return loadJSONOnly(path, confPath, jsonData, &jsonCfg, out, options)
	}
	if confExists && !jsonExists {
		return loadConfOnly(path, confPath, confData, &confCfg, out, options)
	}
	return reconcileConfigFiles(path, confPath, jsonData, confData, jsonCfg, confCfg, jsonRepaired, confRepaired, reader, out, options)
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

func parseConfigFiles(jsonData, confData []byte, path, confPath string, jsonExists, confExists bool, reader *bufio.Reader, out io.Writer, options ConfigLoadOptions) (Config, Config, error) {
	var jsonCfg, confCfg Config
	if jsonExists {
		var err error
		jsonCfg, err = parseJSONConfig(jsonData, path, reader, out, options)
		if err != nil {
			return Config{}, Config{}, err
		}
		if err := validateConfig(jsonCfg, path); err != nil {
			return Config{}, Config{}, err
		}
	}
	if confExists {
		var err error
		confCfg, err = parseConfWithOptions(string(confData), confPath, reader, out, options)
		if err != nil {
			return Config{}, Config{}, err
		}
	}
	return jsonCfg, confCfg, nil
}

func writeConfigIfAllowed(path string, data []byte, options ConfigLoadOptions) error {
	if options.DryRun {
		return nil
	}
	return writeAtomic(path, data)
}

func loadJSONOnly(path, confPath string, jsonData []byte, cfg *Config, out io.Writer, options ConfigLoadOptions) (Config, error) {
	addMissingJSONDefaults(jsonData, cfg, out)
	if err := writeConfigIfAllowed(confPath, []byte(renderConf(*cfg, "")), options); err != nil {
		return Config{}, err
	}
	if err := writeConfigIfAllowed(path, mustEncodeConfig(*cfg), options); err != nil {
		return Config{}, err
	}
	return *cfg, nil
}

func loadConfOnly(path, confPath string, confData []byte, cfg *Config, out io.Writer, options ConfigLoadOptions) (Config, error) {
	addMissingDefaults(cfg, out)
	if err := writeConfigIfAllowed(path, mustEncodeConfig(*cfg), options); err != nil {
		return Config{}, err
	}
	if err := writeConfigIfAllowed(confPath, []byte(renderConf(*cfg, string(confData))), options); err != nil {
		return Config{}, err
	}
	return *cfg, nil
}

func reconcileConfigFiles(path, confPath string, jsonData, confData []byte, jsonCfg, confCfg Config, jsonRepaired, confRepaired bool, reader *bufio.Reader, out io.Writer, options ConfigLoadOptions) (Config, error) {
	jsonMissing := addMissingJSONDefaults(jsonData, &jsonCfg, out)
	confMissing := addMissingDefaults(&confCfg, io.Discard)
	if confMissing && !jsonMissing {
		fmt.Fprintf(out, "[INFO] Missing variable %s; setting it to false\n", profileActionLockKey(defaultProfile))
	}
	if !reflect.DeepEqual(jsonCfg, confCfg) {
		return resolveConfigConflict(path, confPath, confData, jsonCfg, confCfg, reader, out, options)
	}
	if jsonMissing || confMissing || jsonRepaired || confRepaired {
		if err := writeConfigIfAllowed(path, mustEncodeConfig(jsonCfg), options); err != nil {
			return Config{}, err
		}
		if err := writeConfigIfAllowed(confPath, []byte(renderConf(jsonCfg, string(confData))), options); err != nil {
			return Config{}, err
		}
	}
	return jsonCfg, nil
}

func resolveConfigConflict(path, confPath string, confData []byte, jsonCfg, confCfg Config, reader *bufio.Reader, out io.Writer, options ConfigLoadOptions) (Config, error) {
	if options.UseDefault {
		if !options.Quiet {
			fmt.Fprintln(out, "[INFO] Configuration conflict; conflicting values use false (default)")
		}
		resolved := resolveDefaultConfigConflict(jsonCfg, confCfg)
		if err := writeConfigIfAllowed(path, mustEncodeConfig(resolved), options); err != nil {
			return Config{}, err
		}
		if err := writeConfigIfAllowed(confPath, []byte(renderConf(resolved, string(confData))), options); err != nil {
			return Config{}, err
		}
		return resolved, nil
	}
	if options.NoInteractive {
		return Config{}, errors.New("configuration files differ; use --use-default to resolve without a prompt")
	}
	fmt.Fprintln(out, "Configuration files differ:")
	fmt.Fprintln(out, "1. Use gh-kamikaze.conf and overwrite config.json")
	fmt.Fprintln(out, "2. Use config.json and update gh-kamikaze.conf")
	fmt.Fprintln(out, "3. Cancel")
	fmt.Fprint(out, "Select an option [1/2/3]: ")
	choice, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("read configuration choice: %w", err)
	}
	switch strings.TrimSpace(choice) {
	case "1":
		if err := writeConfigIfAllowed(path, mustEncodeConfig(confCfg), options); err != nil {
			return Config{}, err
		}
		if err := writeConfigIfAllowed(confPath, []byte(renderConf(confCfg, string(confData))), options); err != nil {
			return Config{}, err
		}
		return confCfg, nil
	case "2":
		if err := writeConfigIfAllowed(confPath, []byte(renderConf(jsonCfg, string(confData))), options); err != nil {
			return Config{}, err
		}
		if err := writeConfigIfAllowed(path, mustEncodeConfig(jsonCfg), options); err != nil {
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
		if exists && left.ActionLock == right.ActionLock {
			resolved.Profiles[name] = left
		} else {
			resolved.Profiles[name] = ProfileSettings{}
		}
	}
	for name := range confCfg.Profiles {
		if _, exists := resolved.Profiles[name]; !exists {
			resolved.Profiles[name] = ProfileSettings{}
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
		if name == "" || name != strings.TrimSpace(name) || strings.ContainsAny(name, "=\r\n") {
			return fmt.Errorf("invalid profile name %q in %s", name, path)
		}
	}
	return nil
}

func addMissingDefaults(cfg *Config, out io.Writer) bool {
	changed := false
	if cfg.Profiles == nil {
		cfg.Profiles = map[string]ProfileSettings{}
	}
	if _, ok := cfg.Profiles[defaultProfile]; !ok {
		fmt.Fprintf(out, "[INFO] Missing variable %s; setting it to false\n", profileActionLockKey(defaultProfile))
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
			fmt.Fprintf(out, "[INFO] Missing variable %s; setting it to false\n", profileActionLockKey(name))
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
	cfg := Config{Profiles: make(map[string]ProfileSettings)}
	seen := make(map[string]bool)
	scanner := bufio.NewScanner(strings.NewReader(contents))
	for lineNo := 1; scanner.Scan(); lineNo++ {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if err := parseConfEntry(line, path, lineNo, in, out, options, &cfg, seen); err != nil {
			return Config{}, err
		}
	}
	if err := scanner.Err(); err != nil {
		return Config{}, fmt.Errorf("read %s: %w", path, err)
	}
	return cfg, nil
}

func parseConfEntry(line, path string, lineNo int, in io.Reader, out io.Writer, options ConfigLoadOptions, cfg *Config, seen map[string]bool) error {
	key, rawValue, ok := splitAssignment(line)
	if !ok {
		return fmt.Errorf("parse %s:%d: expected VARIABLE=value", path, lineNo)
	}
	parts := strings.Split(key, ".")
	if len(parts) < 3 || !strings.EqualFold(parts[0], "PROFILE") || !strings.EqualFold(parts[len(parts)-1], "ACTION_LOCK") {
		return fmt.Errorf("parse %s:%d: unknown configuration variable %q", path, lineNo, key)
	}
	profile := strings.TrimSpace(strings.Join(parts[1:len(parts)-1], "."))
	if profile == "" || strings.ContainsAny(profile, "=\r\n") {
		return fmt.Errorf("parse %s:%d: invalid profile name %q", path, lineNo, profile)
	}
	canonical := profileActionLockKey(profile)
	if seen[canonical] {
		return fmt.Errorf("parse %s:%d: duplicate variable %s", path, lineNo, canonical)
	}
	seen[canonical] = true
	value, err := unquoteValue(rawValue)
	if err != nil {
		value = rawValue
		enabled, resolveErr := resolveInvalidBool(canonical, value, path, lineNo, in, out, options)
		if resolveErr != nil {
			return resolveErr
		}
		setProfileActionLock(cfg, profile, enabled)
		return nil
	}
	enabled, err := parseBooleanValue(value)
	if err != nil {
		enabled, err = resolveInvalidBool(canonical, value, path, lineNo, in, out, options)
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
	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil {
		return Config{}, fmt.Errorf("parse config %s: %w", path, err)
	}
	if root == nil {
		return Config{}, fmt.Errorf("parse config %s: top-level value must be an object", path)
	}
	profiles := make(map[string]json.RawMessage)
	if raw, ok := root["profiles"]; ok && string(raw) != "null" {
		if err := json.Unmarshal(raw, &profiles); err != nil || profiles == nil {
			return Config{}, fmt.Errorf("parse config %s: profiles must be an object", path)
		}
	}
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
	if strings.TrimSpace(name) == "" || strings.ContainsAny(name, "=\r\n") {
		return ProfileSettings{}, fmt.Errorf("invalid profile name %q in %s", name, path)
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
			fmt.Fprintf(out, "[INFO] Invalid value for %s in %s; using false (default)\n", variable, location)
		}
		return false, nil
	}
	if options.NoInteractive {
		return false, fmt.Errorf("%s: variable %s has invalid value %q; expected true or false (default: false)", location, variable, value)
	}

	fmt.Fprintf(out, "[WARNING] Variable found but value could not be interpreted:\n%s=%s\n\nAllowed values:\n  1. true\n  2. false (default)\n  3. Cancel\nSelect an option [1/2/3]: ", variable, value)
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
		line := scanner.Text()
		key, _, ok := splitAssignment(line)
		if !ok {
			output.WriteString(line + "\n")
			continue
		}
		canonical := canonicalConfKey(key)
		value, known := values[canonical]
		if !known {
			if isProfileActionLockKey(key) {
				continue
			}
			output.WriteString(line + "\n")
			continue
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
	return output.String()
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
			if quote == 0 {
				quote = value[i]
			} else if quote == value[i] {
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
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("create config directory %s: %w", dir, err)
	}
	file, err := os.CreateTemp(dir, ".gh-kamikaze-config-*")
	if err != nil {
		return fmt.Errorf("create temporary config for %s: %w", path, err)
	}
	tmp := file.Name()
	defer os.Remove(tmp)
	if err := file.Chmod(0600); err != nil {
		_ = file.Close()
		return fmt.Errorf("set permissions on temporary config: %w", err)
	}
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		return fmt.Errorf("write temporary config: %w", err)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return fmt.Errorf("sync temporary config: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close temporary config: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("replace config %s: %w", path, err)
	}
	return nil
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
