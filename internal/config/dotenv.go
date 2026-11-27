package config

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// LoadDotEnv reads KEY=VALUE lines into the process environment.
// Existing env vars are not overwritten. path empty → COMMERCE_ENV_FILE → ".env".
// Missing default ".env" is OK; an explicitly requested missing file returns an error.
func LoadDotEnv(path string) (loaded string, err error) {
	explicit := strings.TrimSpace(path) != ""
	if !explicit {
		path = strings.TrimSpace(os.Getenv("COMMERCE_ENV_FILE"))
	}
	if path == "" {
		path = ".env"
	}

	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) && !explicit && strings.TrimSpace(os.Getenv("COMMERCE_ENV_FILE")) == "" {
			return "", nil
		}
		return "", fmt.Errorf("env file %s: %w", path, err)
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}
		key, val, ok := parseDotEnvLine(line)
		if !ok {
			return "", fmt.Errorf("env file %s:%d: invalid line", path, lineNo)
		}
		if _, exists := os.LookupEnv(key); exists {
			continue
		}
		if err := os.Setenv(key, val); err != nil {
			return "", fmt.Errorf("env file %s:%d: set %s: %w", path, lineNo, key, err)
		}
	}
	if err := sc.Err(); err != nil {
		return "", fmt.Errorf("env file %s: %w", path, err)
	}
	return path, nil
}

func parseDotEnvLine(line string) (key, val string, ok bool) {
	i := strings.IndexByte(line, '=')
	if i <= 0 {
		return "", "", false
	}
	key = strings.TrimSpace(line[:i])
	if key == "" || strings.ContainsAny(key, " \t") {
		return "", "", false
	}
	val = strings.TrimSpace(line[i+1:])
	if len(val) >= 2 {
		q := val[0]
		if (q == '"' || q == '\'') && val[len(val)-1] == q {
			val = val[1 : len(val)-1]
			if q == '"' {
				val = strings.ReplaceAll(val, `\"`, `"`)
				val = strings.ReplaceAll(val, `\n`, "\n")
			}
		}
	}
	return key, val, true
}
