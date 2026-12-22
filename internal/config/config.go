// Package config holds the tool's settings: built-in defaults that can be overridden by environment variables.
package config

import "net/url"

// Config describes the local Pulsar broker, the database container and the Avro schema location.
type Config struct {
	ContainerName string
	Image         string
	BrokerURL     string
	AdminURL      string
	TopicPrefix   string
	// TopicKeys mirror the keys in PulsarConsumerServiceConfig.
	TopicKeys   []string
	DBContainer string
	DBName      string
	AvroDir     string
}

// Default returns the built-in settings.
func Default() Config {
	return Config{
		ContainerName: "horasphere-pulsar",
		Image:         "apachepulsar/pulsar:3.2.0",
		BrokerURL:     "pulsar://localhost:6650",
		AdminURL:      "http://localhost:8088",
		TopicPrefix:   "persistent://public/default/",
		TopicKeys:     []string{"companies", "drivers", "driver-managers", "vehicles", "vehicle-enrichment"},
		DBContainer:   "horasphere_north_america",
		DBName:        "horaspheredb",
		AvroDir:       "../horasphere-intelcom-web/intelcom-web/src/main/resources/avro",
	}
}

// FromEnv returns the defaults overridden by the PULSAR_DEV_* variables returned by getenv.
func FromEnv(getenv func(string) string) Config {
	c := Default()
	for env, dst := range map[string]*string{
		"PULSAR_DEV_CONTAINER":    &c.ContainerName,
		"PULSAR_DEV_IMAGE":        &c.Image,
		"PULSAR_DEV_BROKER_URL":   &c.BrokerURL,
		"PULSAR_DEV_ADMIN_URL":    &c.AdminURL,
		"PULSAR_DEV_TOPIC_PREFIX": &c.TopicPrefix,
		"PULSAR_DEV_DB_CONTAINER": &c.DBContainer,
		"PULSAR_DEV_DB_NAME":      &c.DBName,
		"PULSAR_DEV_AVRO_DIR":     &c.AvroDir,
	} {
		if v := getenv(env); v != "" {
			*dst = v
		}
	}
	return c
}

// BrokerPort is the host port published for the Pulsar binary protocol.
func (c Config) BrokerPort() string { return portOf(c.BrokerURL, "6650") }

// AdminPort is the host port published for the Pulsar admin API.
func (c Config) AdminPort() string { return portOf(c.AdminURL, "8088") }

func portOf(raw, def string) string {
	if u, err := url.Parse(raw); err == nil && u.Port() != "" {
		return u.Port()
	}
	return def
}
