package test

import (
	"flag"
	"os"
	"strings"
	"testing"

	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/config"
)

// TestValidate_Valid verifies that a valid config passes validation.
func Test_Validate_For_Valid_Config(t *testing.T) {
	cfg := &config.Config{
		Host:      "wss://example.com",
		APIKey:    "testkey",
		APISecret: "testsecret",
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Expected valid config, got error: %v", err)
	}
}

// TestValidate_Invalid verifies that Validate fails when required fields are missing.
func Test_Validate_For_Invalid_Config(t *testing.T) {
	cfg := &config.Config{
		Host:      "",
		APIKey:    "key",
		APISecret: "secret",
	}
	if err := cfg.Validate(); err == nil {
		t.Fatal("Expected error when Host is missing")
	}
}

// TestLoadFromYAMLSuccess tests that a valid YAML file loads the configuration.
// It also tests that fields from the LiveKit section override the top-level values.
func Test_Load_From_YAML_Success(t *testing.T) {
	yamlContent := `
http:
  address: "0.0.0.0"
  port: 8090
livekit:
  host: "wss://livekit.example.com"
  api_key: "yamlkey"
  api_secret: "yamlsecret"
logging:
  level: "debug"
  mode: "development"
output:
  mode: "rtp"
  path: "output"
  s3:
    bucket: "bucket-name"
    region: "us-east-1"
`
	tmpFile, err := os.CreateTemp("", "config-*.yaml")
	if err != nil {
		t.Fatalf("Failed to create temp file: %v", err)
	}
	defer func() {
		if err := os.Remove(tmpFile.Name()); err != nil {
			t.Logf("Failed to remove temp file %s: %v", tmpFile.Name(), err)
		}
	}()

	if _, err := tmpFile.Write([]byte(yamlContent)); err != nil {
		t.Fatalf("Failed to write YAML content: %v", err)
	}

	if err := tmpFile.Close(); err != nil {
		t.Fatalf("Failed to close temp file: %v", err)
	}

	cfg := &config.Config{}
	if err := cfg.LoadFromYAML(tmpFile.Name()); err != nil {
		t.Fatalf("LoadFromYAML failed: %v", err)
	}

	if cfg.Host != "wss://livekit.example.com" {
		t.Errorf("Expected Host to be %q, got %q", "wss://livekit.example.com", cfg.Host)
	}
	if cfg.APIKey != "yamlkey" {
		t.Errorf("Expected APIKey to be %q, got %q", "yamlkey", cfg.APIKey)
	}
	if cfg.APISecret != "yamlsecret" {
		t.Errorf("Expected APISecret to be %q, got %q", "yamlsecret", cfg.APISecret)
	}
	if cfg.HTTP.Address != "0.0.0.0" {
		t.Errorf("Expected HTTP.Address to be %q, got %q", "0.0.0.0", cfg.HTTP.Address)
	}
	if cfg.HTTP.Port != 8090 {
		t.Errorf("Expected HTTP.Port to be %d, got %d", 8090, cfg.HTTP.Port)
	}
}

// TestLoadFromYAML_FileNotFound tests that loading from a non-existent file returns an error.
func Test_Load_From_YAML_File_Not_Found(t *testing.T) {
	cfg := &config.Config{}
	err := cfg.LoadFromYAML("non_existent_file.yaml")
	if err == nil {
		t.Fatal("Expected error for non-existent file, got nil")
	}
}

// TestLoadFromYAML_Malformed tests that malformed YAML content returns an error.
func Test_Load_From_YAML_With_Malformed_Content(t *testing.T) {
	malformedContent := `
http:
  address: "0.0.0.0"
  port: not-a-number
`
	tmpFile, err := os.CreateTemp("", "malformed-*.yaml")
	if err != nil {
		t.Fatalf("Failed to create temp file: %v", err)
	}
	defer func() {
		if err := os.Remove(tmpFile.Name()); err != nil {
			t.Logf("Failed to remove temp file %s: %v", tmpFile.Name(), err)
		}
	}()

	if _, err := tmpFile.Write([]byte(malformedContent)); err != nil {
		t.Fatalf("Failed to write malformed YAML content: %v", err)
	}
	if err := tmpFile.Close(); err != nil {
		t.Fatalf("Failed to close temp file: %v", err)
	}

	cfg := &config.Config{}
	err = cfg.LoadFromYAML(tmpFile.Name())
	if err == nil {
		t.Fatal("Expected error when parsing malformed YAML, got nil")
	}
}

// TestLoadConfig_NoYAML tests the LoadConfig function when no YAML file is provided,
// meaning CLI flags must supply all required values.
func Test_Load_Config_No_YAML(t *testing.T) {
	os.Args = []string{
		"cmd",
		"-host", "wss://clionly.example.com",
		"-api-key", "cliclient",
		"-api-secret", "clisecret",
		"-room-name", "cliRoom",
		"-identity", "cliIdentity",
	}
	flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ExitOnError)

	cfg, err := config.LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}

	if cfg.Host != "wss://clionly.example.com" {
		t.Errorf("Expected Host to be %q, got %q", "wss://clionly.example.com", cfg.Host)
	}
	if cfg.APIKey != "cliclient" {
		t.Errorf("Expected APIKey to be %q, got %q", "cliclient", cfg.APIKey)
	}
	if cfg.APISecret != "clisecret" {
		t.Errorf("Expected APISecret to be %q, got %q", "clisecret", cfg.APISecret)
	}
	if cfg.RoomName != "cliRoom" {
		t.Errorf("Expected RoomName to be %q, got %q", "cliRoom", cfg.RoomName)
	}
	if cfg.Identity != "cliIdentity" {
		t.Errorf("Expected Identity to be %q, got %q", "cliIdentity", cfg.Identity)
	}
}

// TestLoadConfig_NoFlagsNoYAML tests LoadConfig when neither a YAML file nor required CLI flags are provided.
func Test_Load_Config_No_Flags_No_YAML(t *testing.T) {
	os.Args = []string{"cmd"}
	flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ExitOnError)

	_, err := config.LoadConfig()
	if err == nil {
		t.Fatal("Expected LoadConfig to fail due to missing required fields, but got nil error")
	}
	if !strings.Contains(err.Error(), "host, api-key, and api-secret are required") {
		t.Errorf("Unexpected error message: %v", err)
	}
}

// TestLoadCliConfig simulates providing only CLI flags (no YAML file).
func Test_Load_Cli_Config(t *testing.T) {
	os.Args = []string{
		"cmd",
		"-host", "wss://clioverride.example.com",
		"-api-key", "cliclient",
		"-api-secret", "clisecret",
		"-room-name", "cliRoom",
		"-identity", "cliIdentity",
	}
	flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ExitOnError)

	cfg, err := config.LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}

	if cfg.Host != "wss://clioverride.example.com" {
		t.Errorf("Expected Host to be %q, got %q", "wss://clioverride.example.com", cfg.Host)
	}
	if cfg.APIKey != "cliclient" {
		t.Errorf("Expected APIKey to be %q, got %q", "cliclient", cfg.APIKey)
	}
	if cfg.APISecret != "clisecret" {
		t.Errorf("Expected APISecret to be %q, got %q", "clisecret", cfg.APISecret)
	}
	if cfg.RoomName != "cliRoom" {
		t.Errorf("Expected RoomName to be %q, got %q", "cliRoom", cfg.RoomName)
	}
	if cfg.Identity != "cliIdentity" {
		t.Errorf("Expected Identity to be %q, got %q", "cliIdentity", cfg.Identity)
	}
	if cfg.HTTP.Address != "" {
		t.Errorf("Expected HTTP.Address to be empty, got %q", cfg.HTTP.Address)
	}
	if cfg.HTTP.Port != 0 {
		t.Errorf("Expected HTTP.Port to be 0, got %d", cfg.HTTP.Port)
	}
}

// TestLoadYamlConfig simulates providing only a YAML config file (with no CLI overrides).
func Test_Load_Yaml_Config(t *testing.T) {
	yamlContent := `
http:
  address: "192.168.1.100"
  port: 8081
livekit:
  host: "wss://yamlconfig.example.com"
  api_key: "yamlkey"
  api_secret: "yamlsecret"
logging:
  level: "debug"
  mode: "development"
output:
  mode: "rtp"
  path: "output"
  s3:
    enable: false
    bucket: "s3-bucket"
    region: "s3-region"
webhook:
  enable: true
  automatic_recording: true
`
	tmpFile, err := os.CreateTemp("", "config-only-*.yaml")
	if err != nil {
		t.Fatalf("Failed to create temp YAML file: %v", err)
	}
	defer func() {
		if err := os.Remove(tmpFile.Name()); err != nil {
			t.Logf("Failed to remove temp file %s: %v", tmpFile.Name(), err)
		}
	}()
	if _, err := tmpFile.Write([]byte(yamlContent)); err != nil {
		t.Fatalf("Failed to write YAML content: %v", err)
	}
	if err := tmpFile.Close(); err != nil {
		t.Fatalf("Failed to close temp file: %v", err)
	}

	os.Args = []string{"cmd", "-config", tmpFile.Name()}
	flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ExitOnError)

	cfg, err := config.LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}

	if cfg.Host != "wss://yamlconfig.example.com" {
		t.Errorf("Expected Host to be %q, got %q", "wss://yamlconfig.example.com", cfg.Host)
	}
	if cfg.APIKey != "yamlkey" {
		t.Errorf("Expected APIKey to be %q, got %q", "yamlkey", cfg.APIKey)
	}
	if cfg.APISecret != "yamlsecret" {
		t.Errorf("Expected APISecret to be %q, got %q", "yamlsecret", cfg.APISecret)
	}
	if cfg.RoomName != "" {
		t.Errorf("Expected RoomName to be empty, got %q", cfg.RoomName)
	}
	if cfg.Identity != "" {
		t.Errorf("Expected Identity to be empty, got %q", cfg.Identity)
	}
	if cfg.HTTP.Address != "192.168.1.100" {
		t.Errorf("Expected HTTP.Address to be %q, got %q", "192.168.1.100", cfg.HTTP.Address)
	}
	if cfg.HTTP.Port != 8081 {
		t.Errorf("Expected HTTP.Port to be %d, got %d", 8081, cfg.HTTP.Port)
	}
}

// TestLoadConfig_FileAndCli simulates providing both a YAML config file and CLI flags.
func Test_Load_Config_File_And_Cli(t *testing.T) {
	yamlContent := `
http:
  address: "0.0.0.0"
  port: 9000
livekit:
  host: "wss://yamlconfig.example.com"
  api_key: "yamlkey"
  api_secret: "yamlsecret"
logging:
  level: "info"
  mode: "production"
output:
  mode: "rtp"
  path: "output"
`
	tmpFile, err := os.CreateTemp("", "config-load-override-*.yaml")
	if err != nil {
		t.Fatalf("Failed to create temp YAML file: %v", err)
	}
	defer func() {
		if err := os.Remove(tmpFile.Name()); err != nil {
			t.Logf("Failed to remove temp file %s: %v", tmpFile.Name(), err)
		}
	}()
	if _, err := tmpFile.Write([]byte(yamlContent)); err != nil {
		t.Fatalf("Failed to write YAML content: %v", err)
	}
	if err := tmpFile.Close(); err != nil {
		t.Fatalf("Failed to close temp file: %v", err)
	}

	os.Args = []string{
		"cmd",
		"-config", tmpFile.Name(),
		"-host", "wss://clioverride.example.com",
		"-api-key", "cliclient",
		"-api-secret", "clisecret",
		"-room-name", "cliRoom",
		"-identity", "cliIdentity",
	}
	flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ExitOnError)

	cfg, err := config.LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}

	if cfg.Host != "wss://yamlconfig.example.com" {
		t.Errorf("Expected Host to be %q, got %q", "wss://yamlconfig.example.com", cfg.Host)
	}
	if cfg.APIKey != "yamlkey" {
		t.Errorf("Expected APIKey to be %q, got %q", "yamlkey", cfg.APIKey)
	}
	if cfg.APISecret != "yamlsecret" {
		t.Errorf("Expected APISecret to be %q, got %q", "yamlsecret", cfg.APISecret)
	}
	if cfg.RoomName != "cliRoom" {
		t.Errorf("Expected RoomName to be %q, got %q", "cliRoom", cfg.RoomName)
	}
	if cfg.Identity != "cliIdentity" {
		t.Errorf("Expected Identity to be %q, got %q", "cliIdentity", cfg.Identity)
	}
	if cfg.HTTP.Address != "0.0.0.0" {
		t.Errorf("Expected HTTP.Address to be %q, got %q", "0.0.0.0", cfg.HTTP.Address)
	}
	if cfg.HTTP.Port != 9000 {
		t.Errorf("Expected HTTP.Port to be %d, got %d", 9000, cfg.HTTP.Port)
	}
}
