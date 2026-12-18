package ociconfig

import (
	"bufio"
	"io"
	"strings"

	"golang.org/x/crypto/ssh"
)

func AuthorizedKeys(r io.Reader) ([]string, bool) {
	var lines []string
	seen := map[string]bool{}
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, _, opts, rest, err := ssh.ParseAuthorizedKey([]byte(line))
		if err != nil || len(opts) != 0 || len(rest) != 0 || k.Type() != ssh.KeyAlgoED25519 {
			return lines, false
		}
		id := string(k.Marshal())
		if seen[id] {
			return lines, false
		}
		seen[id] = true
		lines = append(lines, strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k))))
	}
	return lines, scanner.Err() == nil && len(seen) > 0
}
