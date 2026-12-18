package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"
)

// Process environment variables take precedence over credentials saved in a file.
func loadLANCredentials(filename string, optional bool) (map[string]string, error) {
	values := map[string]string{"OHARA_LAN_PASSWORD": "", "OHARA_LAN_TOKEN": "", "OHARA_DEVICE_TOKEN": ""}
	file, err := os.Open(filename)
	if err == nil {
		defer file.Close()
		scanner := bufio.NewScanner(file)
		for line := 1; scanner.Scan(); line++ {
			text := strings.TrimSpace(strings.TrimPrefix(scanner.Text(), "\ufeff"))
			if strings.HasPrefix(text, "#") {
				continue
			}
			key, value, found := strings.Cut(text, "=")
			key = strings.TrimSpace(key)
			if _, known := values[key]; !known {
				continue
			}
			if !found {
				return nil, fmt.Errorf("%s:%d: expected %s=value", filename, line, key)
			}
			value = strings.TrimSpace(value)
			if value != "" && (value[0] == '"' || value[0] == '\'') {
				if len(value) < 2 || value[len(value)-1] != value[0] {
					return nil, fmt.Errorf("%s:%d: unmatched quote for %s", filename, line, key)
				}
				value = value[1 : len(value)-1]
			}
			values[key] = value
		}
		if err := scanner.Err(); err != nil {
			return nil, fmt.Errorf("reading LAN credentials from %s: %w", filename, err)
		}
	} else if !optional || !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("opening LAN credentials: %w", err)
	}
	for key := range values {
		if value, ok := os.LookupEnv(key); ok {
			values[key] = value
		}
	}
	return values, nil
}
