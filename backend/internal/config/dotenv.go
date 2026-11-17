package config

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
)

// LoadDotEnv reads KEY=VALUE lines from the first file in paths that exists
// and sets each key that is not already set in the environment (real env vars
// win). It returns the path loaded, or "" if none existed. Supported syntax:
// blank lines, # comments, optional "export ", and values optionally wrapped
// in matching single or double quotes. No variable expansion.
func LoadDotEnv(paths ...string) (string, error) {
	for _, p := range paths {
		f, err := os.Open(p)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("open %s: %w", p, err)
		}
		defer f.Close()

		sc := bufio.NewScanner(f)
		lineNo := 0
		for sc.Scan() {
			lineNo++
			line := strings.TrimSpace(sc.Text())
			if lineNo == 1 {
				line = strings.TrimPrefix(line, string(rune(0xFEFF))) // files saved by Windows tools
			}
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			line = strings.TrimPrefix(line, "export ")
			key, val, ok := strings.Cut(line, "=")
			key = strings.TrimSpace(key)
			if !ok || key == "" {
				// Do not echo the line: it may contain a secret.
				return "", fmt.Errorf("%s line %d: expected KEY=VALUE", p, lineNo)
			}
			val = strings.TrimSpace(val)
			if len(val) >= 2 && (val[0] == '"' || val[0] == '\'') && val[len(val)-1] == val[0] {
				val = val[1 : len(val)-1]
			}
			if _, exists := os.LookupEnv(key); !exists {
				os.Setenv(key, val)
			}
		}
		if err := sc.Err(); err != nil {
			return "", fmt.Errorf("read %s: %w", p, err)
		}
		return p, nil
	}
	return "", nil
}
