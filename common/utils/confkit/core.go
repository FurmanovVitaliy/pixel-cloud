// Package confkit provides a configuration loader.
package confkit

import (
	"flag"
	"os"

	"github.com/ilyakaznacheev/cleanenv"
	"gopkg.in/yaml.v3"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
)

var (
	errConfigMissing  = apperror.New("config-loader", "CL-001", "Config path not provided")
	errConfigNotFound = apperror.New("config-loader", "CL-002", "Config file not found")
	errConfigRead     = apperror.New("config-loader", "CL-003", "Config file not read")
	errConfigValidate = apperror.New("config-loader", "CL-004", "Config file not valid")
)

// MustLoad loads a configuration file and validates it.
func MustLoad[T any](validate func(*T) error) *T {
	path := fetchConfigPath()
	if path == "" {
		panic(errConfigMissing)
	}

	if _, err := os.Stat(path); os.IsNotExist(err) {
		panic(errConfigNotFound)
	}

	cfg, err := Load[T](path)
	if err != nil {
		panic(apperror.Wrap(err, errConfigRead))
	}

	if validate != nil {
		if err := validate(cfg); err != nil {
			panic(apperror.Wrap(err, errConfigValidate))
		}
	}

	return cfg
}

// Load reads the file the way cleanenv does (the file, then the env-default tags in every field
// left zero, then the env-required check) and reads the file once more over the result, so that a
// value the file states wins, false, 0 and "" included: cleanenv alone takes an explicit false for
// unset, and a default of true could never be turned off.
func Load[T any](path string) (*T, error) {
	var cfg T

	if err := cleanenv.ReadConfig(path, &cfg); err != nil {
		return nil, err
	}

	data, err := os.ReadFile(path) //nolint:gosec // the config path the operator gave
	if err != nil {
		return nil, err
	}

	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}

	return &cfg, nil
}

func fetchConfigPath() string {
	var res string
	flag.StringVar(&res, "config", "", "Path to main config file")
	flag.Parse()

	if res == "" {
		res = os.Getenv("CONFIG_PATH")
	}

	return res
}
