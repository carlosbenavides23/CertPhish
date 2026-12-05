package config

import (
	"errors"
	"fmt"
	"log"
	"os"
	"regexp"
	"strings"

	"github.com/spf13/viper"
)

var (
	// AppConfig holds the parsed configuration.
	AppConfig Config
	Version   = "1.10.1"

	ErrInvalidConfig = errors.New("invalid configuration")
	URLRegex         = regexp.MustCompile(`^https?://[a-zA-Z0-9\-._]+(:[0-9]+)?(/[a-zA-Z0-9\-._]+)*/?$`)
)

type Config struct{ General General }

// ReadConfig reads the configuration using Viper and returns a filled Config struct.
// It also validates and stores the result in AppConfig.
func ReadConfig(configPath string) (Config, error) {
	v, err := initViper(configPath)
	if err != nil {
		return Config{}, err
	}
	return loadConfigFromViper(v)
}

// ValidateConfig validates the config file and returns an error if the config is invalid.
func ValidateConfig(configPath string) error {
	_, parseErr := ReadConfig(configPath)
	return parseErr
}

// initViper sets up the viper instance with defaults, config file and environment variable support.
// configPath is the path to the YAML config file (e.g. "config.yaml").
// Environment variables are mapped with the prefix "CERTSTREAM" and "_" as key delimiter.
// Example: CERTSTREAM_GENERAL_BUFFER_SIZES_CTLOG overrides general.buffer_sizes.ctlog.
func initViper(configPath string) (*viper.Viper, error) {
	v := viper.NewWithOptions(viper.KeyDelimiter("."))

	// Acquisition defaults are unchanged; removed distribution keys have no defaults.
	v.SetDefault("general.disable_default_logs", false)
	v.SetDefault("general.buffer_sizes.ctlog", 1000)
	v.SetDefault("general.drop_old_logs", true)
	v.SetDefault("general.recovery.enabled", false)
	v.SetDefault("general.recovery.ct_index_file", "./ct_index.json")

	if configPath != "" {
		v.SetConfigFile(configPath)
	} else {
		v.SetConfigName("config")
		v.AddConfigPath(".")
	}

	v.SetConfigType("yaml")

	if err := v.ReadInConfig(); err != nil {
		var notFound viper.ConfigFileNotFoundError
		if errors.As(err, &notFound) {
			log.Println("No config file found, using defaults and environment variables only")
		} else {
			return nil, fmt.Errorf("reading configuration: %w", err)
		}
	} else {
		log.Printf("Using config file: %s\n", v.ConfigFileUsed())
	}

	// Environment variables
	// Prefix: CERTSTREAM (e.g. CERTSTREAM_GENERAL_BUFFER_SIZES_CTLOG)
	// Viper uses "." as key delimiter internally; environment variables use "_".
	// We replace "." with "_" when looking up env vars automatically.
	v.SetEnvPrefix("CERTSTREAM")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	if err := rejectObsolete(v); err != nil {
		return nil, err
	}
	return v, nil
}

// loadConfigFromViper unmarshals a viper instance into a Config struct, validates it
// and stores the result in AppConfig.
func loadConfigFromViper(v *viper.Viper) (Config, error) {
	var cfg Config

	if err := v.Unmarshal(&cfg); err != nil {
		return cfg, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	if !validateConfig(&cfg) {
		return cfg, ErrInvalidConfig
	}

	AppConfig = cfg

	return cfg, nil
}

// validateConfig validates the config values and sets defaults for missing values.
func validateConfig(config *Config) bool {
	return config.General.Valid()
}

var obsoleteKeys = []string{"webserver", "prometheus", "stream_processing", "general.buffer_sizes.websocket", "general.buffer_sizes.broadcastmanager", "general.buffer_sizes.dispatcher"}

// Reject only known retired options; unrelated unknown keys retain Viper's behavior.
func rejectObsolete(v *viper.Viper) error {
	for _, key := range obsoleteKeys {
		prefix := "CERTSTREAM_" + strings.ToUpper(strings.ReplaceAll(key, ".", "_"))
		for _, variable := range os.Environ() {
			name, _, _ := strings.Cut(variable, "=")
			if name == prefix || strings.HasPrefix(name, prefix+"_") {
				return fmt.Errorf("obsolete environment option %q: external distribution and inbound services were removed", name)
			}
		}
		for _, configured := range v.AllKeys() {
			if configured == key || strings.HasPrefix(configured, key+".") {
				return fmt.Errorf("obsolete option %q: external distribution and inbound services were removed", configured)
			}
		}
		if v.InConfig(key) || v.IsSet(key) {
			return fmt.Errorf("obsolete option %q: external distribution and inbound services were removed", key)
		}
	}
	return nil
}
