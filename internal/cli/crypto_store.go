package cli

import (
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

const (
	cryptoContainer = "s42-tools-keys"
	cryptoVolume    = "s42-tools-keys"
	cryptoLabel     = "s42-dev-tools.crypto-keys"
)

// cryptoStore starts only its own container; the named volume survives container removal.
func (a *App) cryptoStore(create bool) (bool, error) {
	if a.Docker == nil {
		return false, fmt.Errorf("Docker is not configured")
	}
	out, _, err := a.Docker.Run("", "container", "ls", "-a", "--filter", "name=^/"+cryptoContainer+"$", "--format", "{{.Names}}")
	if err != nil {
		return false, fmt.Errorf("list Docker key containers: %w", err)
	}
	exists := strings.TrimSpace(out) == cryptoContainer
	if !exists {
		if !create {
			return false, nil
		}
		_, _, err = a.Docker.Run("", "run", "-d", "--name", cryptoContainer,
			"--label", cryptoLabel+"=true", "--network", "none", "--restart", "unless-stopped",
			"-e", "MARIADB_ALLOW_EMPTY_ROOT_PASSWORD=1", "-v", cryptoVolume+":/var/lib/mysql", "mariadb:10.11")
		if err != nil {
			return false, fmt.Errorf("create Docker key container: %w", err)
		}
	} else {
		state, _, err := a.Docker.Run("", "inspect", "--format", `{{index .Config.Labels "`+cryptoLabel+`"}}|{{.State.Running}}`, cryptoContainer)
		if err != nil {
			return false, fmt.Errorf("inspect Docker key container: %w", err)
		}
		switch strings.TrimSpace(state) {
		case "true|true":
		case "true|false":
			if _, _, err := a.Docker.Run("", "start", cryptoContainer); err != nil {
				return false, fmt.Errorf("start Docker key container: %w", err)
			}
		default:
			return false, fmt.Errorf("container %s is not the expected key container", cryptoContainer)
		}
	}
	deadline := time.Now().Add(60 * time.Second)
	for {
		if _, _, err := a.Docker.Run("", "exec", cryptoContainer, "mariadb-admin", "-u", "root", "ping", "--silent"); err == nil {
			return true, nil
		}
		if time.Now().After(deadline) {
			return false, fmt.Errorf("Docker key database did not become ready")
		}
		time.Sleep(time.Second)
	}
}

func (a *App) SaveCryptoKeys(tomcat, config string) error {
	if _, err := deriveEndpointKey(config, strings.Repeat("x", 16), tomcat); err != nil {
		return err
	}
	if _, err := a.cryptoStore(true); err != nil {
		return err
	}
	query := "CREATE DATABASE IF NOT EXISTS `s42-tools`;" +
		"CREATE TABLE IF NOT EXISTS `s42-tools`.crypto_keys (id TINYINT PRIMARY KEY, tomcat VARBINARY(16) NOT NULL, config_key VARBINARY(16) NOT NULL);" +
		"INSERT INTO `s42-tools`.crypto_keys VALUES (1, X'" + hex.EncodeToString([]byte(tomcat)) + "', X'" + hex.EncodeToString([]byte(config)) +
		"') ON DUPLICATE KEY UPDATE tomcat=VALUES(tomcat), config_key=VALUES(config_key);"
	if _, _, err := a.Docker.Run(query, "exec", "-i", cryptoContainer, "mariadb", "-u", "root"); err != nil {
		return fmt.Errorf("save keys in Docker database: %w", err)
	}
	return nil
}

func (a *App) loadCryptoKeys() (map[string]string, error) {
	exists, err := a.cryptoStore(false)
	if err != nil || !exists {
		return nil, err
	}
	out, _, err := a.Docker.Run("SELECT HEX(tomcat), HEX(config_key) FROM `s42-tools`.crypto_keys WHERE id=1;",
		"exec", "-i", cryptoContainer, "mariadb", "-u", "root", "--batch", "--skip-column-names")
	if err != nil {
		return nil, fmt.Errorf("read keys from Docker database: %w", err)
	}
	parts := strings.Split(strings.TrimSpace(out), "\t")
	if len(parts) != 2 {
		return nil, fmt.Errorf("Docker key database does not contain a complete key pair")
	}
	tomcat, err := hex.DecodeString(parts[0])
	if err != nil {
		return nil, fmt.Errorf("invalid Tomcat key in Docker database")
	}
	config, err := hex.DecodeString(parts[1])
	if err != nil {
		return nil, fmt.Errorf("invalid configuration key in Docker database")
	}
	return map[string]string{"TOMCAT_ENCRYPTION": string(tomcat), "HORASPHERE_CONFIG_KEY": string(config)}, nil
}
