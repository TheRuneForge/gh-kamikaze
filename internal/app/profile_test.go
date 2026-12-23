package app

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gofrs/flock"
)

func TestResolveProfile(t *testing.T) {
	profiles := map[string]ProfileSettings{
		"default":   {ActionLock: true},
		"with-lock": {ActionLock: true},
		"plain":     {ActionLock: false},
	}
	tests := []struct {
		name string
		want ProfileSettings
		bad  bool
	}{
		{name: "", want: ProfileSettings{ActionLock: true}},
		{name: "default", want: ProfileSettings{ActionLock: true}},
		{name: "with-lock", want: ProfileSettings{ActionLock: true}},
		{name: "plain", want: ProfileSettings{}},
		{name: "missing", bad: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ResolveProfile(tt.name, profiles)
			if tt.bad && err == nil {
				t.Fatalf("expected error, got %+v", got)
			}
			if !tt.bad && err != nil {
				t.Fatal(err)
			}
			if !tt.bad && got != tt.want {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestLoadConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if _, err := loadConfigWithIOOptions(path, os.Stdin, os.Stdout, ConfigLoadOptions{}); err != nil {
		t.Fatalf("missing config should be optional: %v", err)
	}
	data := []byte(`{"profiles":{"default":{"action_lock":false},"release":{"action_lock":true}}}`)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadConfigWithIOOptions(path, os.Stdin, os.Stdout, ConfigLoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Profiles["release"].ActionLock {
		t.Fatal("expected user-defined profile to enable Actions Lock")
	}
}

func TestInitConfigCreatesDefaultsAndDoesNotOverwrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "config.json")
	created, err := initConfigAt(path)
	if err != nil {
		t.Fatal(err)
	}
	if created != path {
		t.Fatalf("created path = %q, want %q", created, path)
	}
	cfg, err := loadConfigWithIOOptions(path, os.Stdin, os.Stdout, ConfigLoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if settings, ok := cfg.Profiles["default"]; !ok || settings.ActionLock {
		t.Fatalf("default profile = %+v, present = %v; want present with Actions Lock disabled", settings, ok)
	}
	if _, err := os.Stat(defaultConfPath(path)); err != nil {
		t.Fatalf("expected companion .conf file: %v", err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := initConfigAt(path); err == nil {
		t.Fatal("expected existing config to be preserved")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatal("existing config was modified")
	}
}

func TestInitConfigRespectsSharedConfigWriteLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "config.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	lock := flock.New(path + ".lock")
	if err := lock.Lock(); err != nil {
		t.Fatal(err)
	}
	if _, err := initConfigAt(path); err == nil || !strings.Contains(err.Error(), "another gh-kamikaze process") {
		_ = lock.Unlock()
		t.Fatalf("initConfigAt() should respect the config write lock, got %v", err)
	}
	if err := lock.Unlock(); err != nil {
		t.Fatal(err)
	}
	if _, err := initConfigAt(path); err != nil {
		t.Fatalf("initConfigAt() after releasing lock: %v", err)
	}
	if _, err := os.Stat(defaultConfPath(path)); err != nil {
		t.Fatalf("successful initialization did not leave the companion config: %v", err)
	}
}

func TestRollbackConfigFilePreservesNewerExternalEdit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	original := []byte("original")
	written := []byte("written by sync")
	newer := []byte("newer user edit")
	if err := os.WriteFile(path, newer, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := rollbackConfigFile(path, written, original, true); err == nil {
		t.Fatal("rollback should refuse to overwrite a newer external edit")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, newer) {
		t.Fatalf("newer external edit was overwritten: %q", got)
	}
	if err := os.WriteFile(path, written, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := rollbackConfigFile(path, written, original, true); err != nil {
		t.Fatalf("rollback of owned write failed: %v", err)
	}
	got, err = os.ReadFile(path)
	if err != nil || !bytes.Equal(got, original) {
		t.Fatalf("owned write was not rolled back: %q, err=%v", got, err)
	}
}

func TestRenderConfKeepsCommentWhenRemovingObsoleteProfile(t *testing.T) {
	cfg := Config{Profiles: map[string]ProfileSettings{defaultProfile: {ActionLock: false}}}
	got := renderConf(cfg, "PROFILE.old.ACTION_LOCK=true # retained for release notes\nPROFILE.default.ACTION_LOCK=true\n")
	want := "# retained for release notes\nPROFILE.default.ACTION_LOCK=false\n"
	if got != want {
		t.Fatalf("renderConf() = %q, want %q", got, want)
	}
}

func TestParseConfAcceptsFormattingVariants(t *testing.T) {
	variants := []string{
		"PROFILE.default.ACTION_LOCK=false",
		"PROFILE.default.ACTION_LOCK = false",
		"PROFILE.default.ACTION_LOCK=\"false\"",
		"PROFILE.default.ACTION_LOCK = \"false\"",
		"PROFILE.default.ACTION_LOCK='false'",
		"PROFILE.default.ACTION_LOCK = 'false'",
		"PROFILE.default.ACTION_LOCK = 'false' # comment",
	}
	for _, variant := range variants {
		t.Run(variant, func(t *testing.T) {
			cfg, err := parseConf("# setting\n"+variant+"\n", "test.conf")
			if err != nil {
				t.Fatal(err)
			}
			if settings, ok := cfg.Profiles["default"]; !ok || settings.ActionLock {
				t.Fatalf("parsed settings = %+v, present = %v; want false", settings, ok)
			}
		})
	}
}

func TestLoadConfigConfWinsWhenSelected(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "config.json")
	confPath := defaultConfPath(jsonPath)
	if err := os.WriteFile(jsonPath, []byte(`{"profiles":{"default":{"action_lock":false}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(confPath, []byte("PROFILE.default.ACTION_LOCK = 'true' # keep this comment\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var output strings.Builder
	cfg, err := loadConfigWithIO(jsonPath, strings.NewReader("1\n"), &output)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Profiles["default"].ActionLock {
		t.Fatal("expected .conf value to win")
	}
	jsonData, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(jsonData), `"action_lock": true`) {
		t.Fatalf("JSON was not updated from .conf: %s", jsonData)
	}
	confData, err := os.ReadFile(confPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(confData), "# keep this comment") {
		t.Fatalf("existing comment was not preserved: %s", confData)
	}
}

func TestLoadConfigCancelDoesNotModifyFiles(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "config.json")
	confPath := defaultConfPath(jsonPath)
	jsonBefore := []byte(`{"profiles":{"default":{"action_lock":false}}}`)
	confBefore := []byte("PROFILE.default.ACTION_LOCK=true\n")
	if err := os.WriteFile(jsonPath, jsonBefore, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(confPath, confBefore, 0600); err != nil {
		t.Fatal(err)
	}
	_, err := loadConfigWithIO(jsonPath, strings.NewReader("3\n"), &strings.Builder{})
	if err == nil {
		t.Fatal("expected cancellation error")
	}
	jsonAfter, _ := os.ReadFile(jsonPath)
	confAfter, _ := os.ReadFile(confPath)
	if string(jsonAfter) != string(jsonBefore) || string(confAfter) != string(confBefore) {
		t.Fatal("files changed after cancellation")
	}
}

func TestLoadConfigAddsMissingDefaultsAndReportsIt(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(jsonPath, []byte(`{"profiles":{}}`), 0600); err != nil {
		t.Fatal(err)
	}
	var output strings.Builder
	cfg, err := loadConfigWithIO(jsonPath, strings.NewReader(""), &output)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cfg.Profiles["default"]; !ok {
		t.Fatal("missing default profile was not added")
	}
	if !strings.Contains(output.String(), "Missing variable PROFILE.default.ACTION_LOCK; setting it to false") {
		t.Fatalf("missing-default message not printed: %s", output.String())
	}
	if _, err := os.Stat(defaultConfPath(jsonPath)); err != nil {
		t.Fatalf("companion .conf file was not created: %v", err)
	}
}

func TestLoadConfigReportsMissingSettingInsideExistingProfile(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(jsonPath, []byte(`{"profiles":{"default":{"action_lock":false},"release":{}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	var output strings.Builder
	cfg, err := loadConfigWithIO(jsonPath, strings.NewReader(""), &output)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Profiles["release"].ActionLock {
		t.Fatal("missing boolean setting should receive its false default")
	}
	if !strings.Contains(output.String(), "Missing variable PROFILE.release.ACTION_LOCK; setting it to false") {
		t.Fatalf("missing-setting message not printed: %s", output.String())
	}
}

func TestLoadConfigJSONWinsWhenSelected(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "config.json")
	confPath := defaultConfPath(jsonPath)
	if err := os.WriteFile(jsonPath, []byte(`{"profiles":{"default":{"action_lock":true}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(confPath, []byte("# preserve this note\nPROFILE.default.ACTION_LOCK=false\n# stale profile note\nPROFILE.stale.ACTION_LOCK=true\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadConfigWithIO(jsonPath, strings.NewReader("2\n"), &strings.Builder{})
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Profiles["default"].ActionLock {
		t.Fatal("expected JSON value to win")
	}
	confData, err := os.ReadFile(confPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(confData), "PROFILE.default.ACTION_LOCK=true") || !strings.Contains(string(confData), "# preserve this note") || strings.Contains(string(confData), "PROFILE.stale.ACTION_LOCK") {
		t.Fatalf("conf was not updated while preserving its comment: %s", confData)
	}
}

func TestLoadConfigConfOnlyCreatesJSONAndAddsDefaults(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "config.json")
	confPath := defaultConfPath(jsonPath)
	if err := os.WriteFile(confPath, []byte("PROFILE.release.ACTION_LOCK='true'\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var output strings.Builder
	cfg, err := loadConfigWithIO(jsonPath, strings.NewReader(""), &output)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Profiles["release"].ActionLock {
		t.Fatal("conf profile value was not imported")
	}
	if _, ok := cfg.Profiles["default"]; !ok {
		t.Fatal("missing default profile was not added")
	}
	if _, err := os.Stat(jsonPath); err != nil {
		t.Fatalf("JSON companion file was not created: %v", err)
	}
}

func TestInvalidConfValueCanBeSelectedInteractively(t *testing.T) {
	cfg, err := parseConfWithOptions("PROFILE.release.ACTION_LOCK=enabled\n", "test.conf", strings.NewReader("1\n"), &strings.Builder{}, ConfigLoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Profiles["release"].ActionLock {
		t.Fatal("expected selected true value")
	}
}

func TestInvalidConfValueUsesDefaultWithoutInteraction(t *testing.T) {
	cfg, err := parseConfWithOptions("PROFILE.release.ACTION_LOCK=enabled\n", "test.conf", strings.NewReader(""), &strings.Builder{}, ConfigLoadOptions{NoInteractive: true, UseDefault: true})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Profiles["release"].ActionLock {
		t.Fatal("invalid value should fall back to false")
	}
}

func TestInvalidConfValueFailsWhenNonInteractiveWithoutDefault(t *testing.T) {
	_, err := parseConfWithOptions("PROFILE.release.ACTION_LOCK=enabled\n", "test.conf", strings.NewReader(""), &strings.Builder{}, ConfigLoadOptions{NoInteractive: true})
	if err == nil {
		t.Fatal("expected invalid value error")
	}
}

func TestInvalidJSONValueUsesDefault(t *testing.T) {
	cfg, err := parseJSONConfig([]byte(`{"profiles":{"release":{"action_lock":"enabled"}}}`), "config.json", strings.NewReader(""), &strings.Builder{}, ConfigLoadOptions{NoInteractive: true, UseDefault: true})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Profiles["release"].ActionLock {
		t.Fatal("invalid JSON value should fall back to false")
	}
}

func TestMalformedJSONRemainsFatalWithUseDefault(t *testing.T) {
	_, err := parseJSONConfig([]byte(`{"profiles":`), "config.json", strings.NewReader(""), &strings.Builder{}, ConfigLoadOptions{NoInteractive: true, UseDefault: true})
	if err == nil {
		t.Fatal("malformed JSON must remain a hard error")
	}
}

func TestQuietConfigLoadSuppressesOutputAndPrompts(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "config.json")
	confPath := defaultConfPath(jsonPath)
	if err := os.WriteFile(jsonPath, []byte(`{"profiles":{"default":{"action_lock":false}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(confPath, []byte("PROFILE.default.ACTION_LOCK=true\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var output strings.Builder
	_, err := loadConfigWithIOOptions(jsonPath, strings.NewReader(""), &output, ConfigLoadOptions{Quiet: true})
	if err == nil {
		t.Fatal("quiet mode must fail rather than prompt on conflict")
	}
	if output.Len() != 0 {
		t.Fatalf("quiet mode wrote output: %q", output.String())
	}
}

func TestUseDefaultResolvesConfigConflictPerVariable(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "config.json")
	confPath := defaultConfPath(jsonPath)
	if err := os.WriteFile(jsonPath, []byte(`{"profiles":{"default":{"action_lock":true},"release":{"action_lock":true}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(confPath, []byte("PROFILE.default.ACTION_LOCK=true\nPROFILE.release.ACTION_LOCK=false\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadConfigWithIOOptions(jsonPath, strings.NewReader(""), &strings.Builder{}, ConfigLoadOptions{NoInteractive: true, UseDefault: true})
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Profiles["default"].ActionLock {
		t.Fatal("matching values should be preserved")
	}
	if cfg.Profiles["release"].ActionLock {
		t.Fatal("conflicting value should use false default")
	}
}

func TestUseDefaultPreservesProfilesPresentInOnlyOneConfigFile(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "config.json")
	confPath := defaultConfPath(jsonPath)
	if err := os.WriteFile(jsonPath, []byte(`{"profiles":{"release":{"action_lock":true}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(confPath, []byte("PROFILE.local.ACTION_LOCK=true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadConfigWithIOOptions(jsonPath, strings.NewReader(""), &strings.Builder{}, ConfigLoadOptions{NoInteractive: true, UseDefault: true})
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Profiles["release"].ActionLock || !cfg.Profiles["local"].ActionLock {
		t.Fatalf("one-sided profile values were lost: %+v", cfg.Profiles)
	}
}

func TestLoadConfigAddsDefaultsWhenProfilesObjectIsMissing(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(jsonPath, []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadConfigWithIOOptions(jsonPath, os.Stdin, os.Stdout, ConfigLoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if settings, ok := cfg.Profiles["default"]; !ok || settings.ActionLock {
		t.Fatalf("default profile = %+v, present = %v; want false default", settings, ok)
	}
}

func TestMalformedQuotedConfValueCanUseDefault(t *testing.T) {
	cfg, err := parseConfWithOptions("PROFILE.release.ACTION_LOCK='true\n", "test.conf", strings.NewReader(""), &strings.Builder{}, ConfigLoadOptions{NoInteractive: true, UseDefault: true})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Profiles["release"].ActionLock {
		t.Fatal("malformed quoted value should use false default")
	}
}

func TestConfigPromptsDisabledForNonTerminalInput(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "config.json")
	confPath := defaultConfPath(jsonPath)
	if err := os.WriteFile(jsonPath, []byte(`{"profiles":{"default":{"action_lock":false}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(confPath, []byte("PROFILE.default.ACTION_LOCK=true\n"), 0600); err != nil {
		t.Fatal(err)
	}
	input, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = input.Close() }()
	var output strings.Builder
	_, err = loadConfigWithIOOptions(jsonPath, input, &output, ConfigLoadOptions{})
	if err == nil || !strings.Contains(err.Error(), "--use-default") {
		t.Fatalf("expected non-interactive conflict error, got %v", err)
	}
	if strings.Contains(output.String(), "Select an option") {
		t.Fatalf("non-terminal input received a prompt: %q", output.String())
	}
}

func TestConfBooleanAcceptsOnlyTrueOrFalse(t *testing.T) {
	_, err := parseConfWithOptions("PROFILE.release.ACTION_LOCK=1\n", "test.conf", strings.NewReader(""), &strings.Builder{}, ConfigLoadOptions{NoInteractive: true})
	if err == nil {
		t.Fatal("numeric boolean shorthand must be rejected")
	}
	cfg, err := parseConfWithOptions("PROFILE.release.ACTION_LOCK=TRUE\n", "test.conf", strings.NewReader(""), &strings.Builder{}, ConfigLoadOptions{NoInteractive: true})
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Profiles["release"].ActionLock {
		t.Fatal("case-insensitive true should be accepted")
	}
}

func TestLoadConfigDryRunDoesNotSynchronizeFiles(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "config.json")
	before := []byte(`{"profiles":{}}`)
	if err := os.WriteFile(jsonPath, before, 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadConfigWithIOOptions(jsonPath, strings.NewReader(""), &strings.Builder{}, ConfigLoadOptions{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cfg.Profiles["default"]; !ok {
		t.Fatal("dry-run should still normalize configuration in memory")
	}
	after, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatalf("dry-run changed JSON config: %s", after)
	}
	if _, err := os.Stat(defaultConfPath(jsonPath)); !os.IsNotExist(err) {
		t.Fatalf("dry-run created companion config; stat error = %v", err)
	}
}

func TestLoadConfigPersistsResolvedInvalidValues(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "config.json")
	confPath := defaultConfPath(jsonPath)
	if err := os.WriteFile(jsonPath, []byte(`{"profiles":{"default":{"action_lock":false}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(confPath, []byte("PROFILE.default.ACTION_LOCK=enabled\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadConfigWithIOOptions(jsonPath, strings.NewReader(""), &strings.Builder{}, ConfigLoadOptions{NoInteractive: true, UseDefault: true})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Profiles["default"].ActionLock {
		t.Fatal("invalid value should resolve to false")
	}
	confData, err := os.ReadFile(confPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(confData), "PROFILE.default.ACTION_LOCK=false") {
		t.Fatalf("repaired .conf value was not persisted: %s", confData)
	}
}

func TestLoadConfigReusesReaderAcrossInvalidValueAndConflictPrompts(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "config.json")
	confPath := defaultConfPath(jsonPath)
	if err := os.WriteFile(jsonPath, []byte("{\"profiles\":{\"release\":{\"action_lock\":true}}}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(confPath, []byte("PROFILE.release.ACTION_LOCK=enabled\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var output strings.Builder
	cfg, err := loadConfigWithIOOptions(jsonPath, bufio.NewReaderSize(strings.NewReader("2\n2\n"), 16), &output, ConfigLoadOptions{})
	if err != nil {
		t.Fatalf("loadConfigWithIOOptions() error = %v; output: %s", err, output.String())
	}
	if !cfg.Profiles["release"].ActionLock {
		t.Fatal("second prompt should select the JSON value")
	}
}

type mutateBeforeRead struct {
	reader *strings.Reader
	mutate func()
}

func (r *mutateBeforeRead) Read(p []byte) (int, error) {
	if r.mutate != nil {
		r.mutate()
		r.mutate = nil
	}
	return r.reader.Read(p)
}

func TestLoadConfigDoesNotWriteWhileAnotherProcessHoldsConfigLock(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "config.json")
	confPath := defaultConfPath(jsonPath)
	jsonData := []byte(`{"profiles":{"default":{"action_lock":false}}}`)
	confData := []byte("PROFILE.default.ACTION_LOCK=true\n")
	if err := os.WriteFile(jsonPath, jsonData, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(confPath, confData, 0o600); err != nil {
		t.Fatal(err)
	}
	lock := flock.New(jsonPath + ".lock")
	if err := lock.Lock(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lock.Unlock() }()

	_, err := loadConfigWithIOOptions(jsonPath, strings.NewReader("1\n"), &strings.Builder{}, ConfigLoadOptions{})
	if err == nil || !strings.Contains(err.Error(), "another gh-kamikaze process") {
		t.Fatalf("expected concurrent-writer refusal, got %v", err)
	}
	gotJSON, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	gotConf, err := os.ReadFile(confPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotJSON) != string(jsonData) || string(gotConf) != string(confData) {
		t.Fatal("configuration changed while another process held the lock")
	}
}

func TestLoadConfigDoesNotOverwriteFilesChangedDuringPrompt(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "config.json")
	confPath := defaultConfPath(jsonPath)
	jsonData := []byte(`{"profiles":{"default":{"action_lock":false}}}`)
	confData := []byte("PROFILE.default.ACTION_LOCK=true\n")
	updatedConf := []byte("PROFILE.default.ACTION_LOCK=false\nPROFILE.keep.ACTION_LOCK=true\n")
	if err := os.WriteFile(jsonPath, jsonData, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(confPath, confData, 0o600); err != nil {
		t.Fatal(err)
	}
	input := &mutateBeforeRead{
		reader: strings.NewReader("1\n"),
		mutate: func() {
			if err := os.WriteFile(confPath, updatedConf, 0o600); err != nil {
				t.Fatal(err)
			}
		},
	}
	_, err := loadConfigWithIOOptions(jsonPath, input, &strings.Builder{}, ConfigLoadOptions{})
	if err == nil || !strings.Contains(err.Error(), "changed while it was being read") {
		t.Fatalf("expected stale-config refusal, got %v", err)
	}
	gotJSON, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	gotConf, err := os.ReadFile(confPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotJSON) != string(jsonData) || string(gotConf) != string(updatedConf) {
		t.Fatal("stale config resolution overwrote a newer file")
	}
}

func TestLoadConfigRejectsOversizedProfileNameWithoutWriting(t *testing.T) {
	longName := strings.Repeat("x", 65_536)
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "config.json")
	confPath := defaultConfPath(jsonPath)
	jsonData := []byte("{\"profiles\":{\"" + longName + "\":{\"action_lock\":true}}}")
	confData := []byte("PROFILE.default.ACTION_LOCK=false\n")
	if err := os.WriteFile(jsonPath, jsonData, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(confPath, confData, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := loadConfigWithIOOptions(jsonPath, strings.NewReader(""), &strings.Builder{}, ConfigLoadOptions{NoInteractive: true})
	if err == nil {
		t.Fatal("oversized profile name should be rejected")
	}
	gotJSON, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	gotConf, err := os.ReadFile(confPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotJSON) != string(jsonData) || string(gotConf) != string(confData) {
		t.Fatal("configuration files changed after rejecting an oversized profile name")
	}
}

func TestConfParserRejectsProfileNamesOverLimit(t *testing.T) {
	name := strings.Repeat("x", maxProfileNameLength+1)
	_, err := parseConfWithOptions("PROFILE."+name+".ACTION_LOCK=true\n", "test.conf", strings.NewReader(""), &strings.Builder{}, ConfigLoadOptions{NoInteractive: true})
	if err == nil {
		t.Fatal("oversized .conf profile name should be rejected")
	}
}
