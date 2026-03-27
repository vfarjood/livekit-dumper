package config

import (
	"flag"
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// HTTPConfig holds server address & port from YAML.
type HTTPConfig struct {
	Address string `yaml:"address"`
	Port    int    `yaml:"port"`
}

// LiveKitConfig holds LiveKit connection settings.
type LiveKitConfig struct {
	Enable    bool   `yaml:"enable"` // "true" or "false"
	Host      string `yaml:"host"`
	APIKey    string `yaml:"api_key"`
	APISecret string `yaml:"api_secret"`
	Identity  string `yaml:"identity"`
}

// RoomConfig holds room-related timeout settings.
type RoomConfig struct {
	TrackSubscriptionTimeout    int `yaml:"track_subscription_timeout"`
	InactiveRoomDisconnectDelay int `yaml:"inactive_room_disconnect_delay"`
	RoomDisconnectTimeout       int `yaml:"room_disconnect_timeout"`
}

// LoggingConfig holds log level & mode settings.
type LoggingConfig struct {
	Level  string `yaml:"level"`
	Mode   string `yaml:"mode"`
	Format string `yaml:"format"` // "compact" or "verbose"
}

// S3Config holds AWS S3 settings.
type S3Config struct {
	Enable    bool   `yaml:"enable"`
	AccessKey string `yaml:"access_key"`
	SecretKey string `yaml:"secret_key"`
	Bucket    string `yaml:"bucket"`
	Region    string `yaml:"region"`
}

// RabbitMQConfig holds RabbitMQ connection settings.
type RabbitMQConfig struct {
	Enable     bool   `yaml:"enable"`
	URL        string `yaml:"url"`
	Host       string `yaml:"host"`
	Port       int    `yaml:"port"`
	Username   string `yaml:"username"`
	Password   string `yaml:"password"`
	VHost      string `yaml:"vhost"`
	Exchange   string `yaml:"exchange"`
	QueueName  string `yaml:"queue_name"`
	RoutingKey string `yaml:"routing_key"`
}

// OutputConfig holds output settings.
type OutputConfig struct {
	Mode string   `yaml:"mode"` // Options: "rtp", "audio", "video"
	Path string   `yaml:"path"`
	S3   S3Config `yaml:"s3"`
}

// Webhook holds settings for handling webhook events.
type Webhook struct {
	Enable        bool `yaml:"enable"`
	AutoRecording bool `yaml:"automatic_recording"`
}

// Config is the global configuration.
type Config struct {
	// CLI-based fields
	Host      string
	APIKey    string
	APISecret string
	RoomName  string
	Identity  string

	HTTP    HTTPConfig    `yaml:"http"`
	LiveKit LiveKitConfig `yaml:"livekit"`
	Room    RoomConfig    `yaml:"room"`
	Logging LoggingConfig `yaml:"logging"`
	Output  OutputConfig  `yaml:"output"`
	Webhook Webhook       `yaml:"webhook"`
	RabbitMQ RabbitMQConfig `yaml:"rabbitmq"`
}

// LoadConfig loads the configuration from CLI flags, YAML file, and environment variables.
func LoadConfig() (*Config, error) {
	cfg := &Config{}
	var configPath string

	// Define CLI flags
	flag.StringVar(&configPath, "config", "", "Path to config.yaml")
	flag.StringVar(&cfg.Host, "host", "", "server URL (e.g. wss://...)")
	flag.StringVar(&cfg.APIKey, "api-key", "", "API key")
	flag.StringVar(&cfg.APISecret, "api-secret", "", "API secret")
	flag.StringVar(&cfg.RoomName, "room-name", "", "room name")
	flag.StringVar(&cfg.Identity, "identity", "", "Participant identity for dumper")
	flag.Parse()

	// Load YAML config if provided
	if configPath != "" {
		if err := cfg.LoadFromYAML(configPath); err != nil {
			return nil, fmt.Errorf("failed to load config from YAML: %w", err)
		}
	}

	// Override with environment variables
	cfg.applyEnvVars()

	// Validate final config
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid configuration: %w", err)
	}

	return cfg, nil
}

// applyEnvVars overrides config fields with environment variables if set.
func (c *Config) applyEnvVars() {

	// HTTP
	if v := os.Getenv("HTTP_ADDRESS"); v != "" {
		c.HTTP.Address = v
	}
	if v := os.Getenv("HTTP_PORT"); v != "" {
		if port, err := parseInt(v); err == nil {
			c.HTTP.Port = port
		}
	}

	// LiveKit
	if v := os.Getenv("LIVEKIT_ENABLE"); v != "" {
		c.LiveKit.Enable = v == "true"
	}
	if v := os.Getenv("LIVEKIT_HOST"); v != "" {
		c.LiveKit.Host = v
		c.Host = v // Sync with top-level
	}
	if v := os.Getenv("LIVEKIT_API_KEY"); v != "" {
		c.LiveKit.APIKey = v
		c.APIKey = v // Sync with top-level
	}
	if v := os.Getenv("LIVEKIT_API_SECRET"); v != "" {
		c.LiveKit.APISecret = v
		c.APISecret = v // Sync with top-level
	}

	// Room
	if v := os.Getenv("ROOM_TRACK_SUBSCRIPTION_TIMEOUT"); v != "" {
		if val, err := parseInt(v); err == nil {
			c.Room.TrackSubscriptionTimeout = val
		}
	}
	if v := os.Getenv("ROOM_INACTIVE_DISCONNECT_DELAY"); v != "" {
		if val, err := parseInt(v); err == nil {
			c.Room.InactiveRoomDisconnectDelay = val
		}
	}
	if v := os.Getenv("ROOM_DISCONNECT_TIMEOUT"); v != "" {
		if val, err := parseInt(v); err == nil {
			c.Room.RoomDisconnectTimeout = val
		}
	}

	// Logging
	if v := os.Getenv("LOGGING_LEVEL"); v != "" {
		c.Logging.Level = v
	}
	if v := os.Getenv("LOGGING_MODE"); v != "" {
		c.Logging.Mode = v
	}
	if v := os.Getenv("LOGGING_FORMAT"); v != "" {
		c.Logging.Format = v
	}

	// Output
	if v := os.Getenv("OUTPUT_MODE"); v != "" {
		c.Output.Mode = v
	}
	if v := os.Getenv("OUTPUT_PATH"); v != "" {
		c.Output.Path = v
	}

	// Output.S3
	if v := os.Getenv("S3_ENABLE"); v != "" {
		c.Output.S3.Enable = v == "true"
	}
	if v := os.Getenv("S3_ACCESS_KEY"); v != "" {
		c.Output.S3.AccessKey = v
	}
	if v := os.Getenv("S3_SECRET_KEY"); v != "" {
		c.Output.S3.SecretKey = v
	}
	if v := os.Getenv("S3_BUCKET"); v != "" {
		c.Output.S3.Bucket = v
	}
	if v := os.Getenv("S3_REGION"); v != "" {
		c.Output.S3.Region = v
	}

	// Webhook
	if v := os.Getenv("WEBHOOK_ENABLE"); v != "" {
		c.Webhook.Enable = v == "true"
	}
	if v := os.Getenv("WEBHOOK_AUTOMATIC_RECORDING"); v != "" {
		c.Webhook.AutoRecording = v == "true"
	}

	// RabbitMQ
	if v := os.Getenv("RABBITMQ_ENABLE"); v != "" {
		c.RabbitMQ.Enable = v == "true"
	}
	if v := os.Getenv("RABBITMQ_URL"); v != "" {
		c.RabbitMQ.URL = v
	}
	if v := os.Getenv("RABBITMQ_HOST"); v != "" {
		c.RabbitMQ.Host = v
	}
	if v := os.Getenv("RABBITMQ_PORT"); v != "" {
		if port, err := parseInt(v); err == nil {
			c.RabbitMQ.Port = port
		}
	}
	if v := os.Getenv("RABBITMQ_USERNAME"); v != "" {
		c.RabbitMQ.Username = v
	}
	if v := os.Getenv("RABBITMQ_PASSWORD"); v != "" {
		c.RabbitMQ.Password = v
	}
	if v := os.Getenv("RABBITMQ_VHOST"); v != "" {
		c.RabbitMQ.VHost = v
	}
	if v := os.Getenv("RABBITMQ_EXCHANGE"); v != "" {
		c.RabbitMQ.Exchange = v
	}
	if v := os.Getenv("RABBITMQ_QUEUE_NAME"); v != "" {
		c.RabbitMQ.QueueName = v
	}
	if v := os.Getenv("RABBITMQ_ROUTING_KEY"); v != "" {
		c.RabbitMQ.RoutingKey = v
	}
}

// parseInt is a helper to convert string to int.
func parseInt(s string) (int, error) {
	var i int
	_, err := fmt.Sscanf(s, "%d", &i)
	return i, err
}

// LoadFromYAML loads fields from a YAML config file.
func (c *Config) LoadFromYAML(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() {
		if err := f.Close(); err != nil {
			fmt.Printf("Error closing file: %v\n", err)
		}
	}()

	decoder := yaml.NewDecoder(f)
	if err := decoder.Decode(c); err != nil {
		return fmt.Errorf("failed to decode YAML: %w", err)
	}

	// Copy fields from c.LiveKit to top-level for easy CLI/env overrides
	if c.LiveKit.Host != "" {
		c.Host = c.LiveKit.Host
	}
	if c.LiveKit.APIKey != "" {
		c.APIKey = c.LiveKit.APIKey
	}
	if c.LiveKit.APISecret != "" {
		c.APISecret = c.LiveKit.APISecret
	}
	if c.LiveKit.Identity != "" {
		c.Identity = c.LiveKit.Identity
	}

	return nil
}

// Validate ensures the config is valid.
func (c *Config) Validate() error {
	if c.Host == "" || c.APIKey == "" || c.APISecret == "" {
		return fmt.Errorf("host, api-key, and api-secret are required")
	}
	return nil
}
