package config

import "testing"

func TestFromEnvOverridesOnlyWhatIsSet(t *testing.T) {
	env := map[string]string{"PULSAR_DEV_ADMIN_URL": "http://localhost:9999", "PULSAR_DEV_AVRO_DIR": "/schemas"}
	c := FromEnv(func(k string) string { return env[k] })
	if c.AdminURL != "http://localhost:9999" || c.AvroDir != "/schemas" || c.BrokerURL != Default().BrokerURL {
		t.Fatalf("unexpected config: %+v", c)
	}
	if c.AdminPort() != "9999" || c.BrokerPort() != "6650" {
		t.Fatalf("ports: admin=%s broker=%s", c.AdminPort(), c.BrokerPort())
	}
}
