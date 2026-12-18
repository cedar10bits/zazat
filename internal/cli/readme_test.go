package cli

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func readmeArgs(line string) ([]string, error) {
	var args []string
	var word strings.Builder
	quoted, started := false, false
	for _, c := range line {
		switch {
		case c == '\'':
			quoted = !quoted
			started = true
		case quoted:
			word.WriteRune(c)
		case c == ' ' || c == '\t':
			if started {
				args = append(args, word.String())
				word.Reset()
				started = false
			}
		case strings.ContainsRune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_./,:=+-", c):
			word.WriteRune(c)
			started = true
		default:
			return nil, fmt.Errorf("unsupported shell character %q", c)
		}
	}
	if quoted {
		return nil, fmt.Errorf("unterminated single quote")
	}
	if started {
		args = append(args, word.String())
	}
	return args, nil
}

func TestReadmeExamples(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(filepath.Join(root, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	lineSuffix := regexp.MustCompile(`:[0-9]+$`)
	var grep *regexp.Regexp
	inShell, inOutput, examples := false, false, 0
	var lastOutput, expected strings.Builder
	scanner := bufio.NewScanner(f)
	for lineNum := 1; scanner.Scan(); lineNum++ {
		line := strings.TrimSuffix(scanner.Text(), "\r")
		if line == "```text" {
			inOutput = true
			expected.Reset()
			continue
		}
		if inOutput {
			if line == "```" {
				inOutput = false
				if expected.String() != lastOutput.String() {
					t.Errorf("README line %d: example output differs: got %q, want %q", lineNum, lastOutput.String(), expected.String())
				}
			} else {
				expected.WriteString(line + "\n")
			}
			continue
		}
		if line == "```sh" {
			inShell = true
			continue
		}
		if inShell && line == "```" {
			inShell = false
			continue
		}
		if !inShell || !strings.HasPrefix(line, "zazat ") {
			continue
		}
		examples++
		args, err := readmeArgs(strings.TrimPrefix(line, "zazat "))
		if err != nil {
			t.Fatalf("README line %d: %v", lineNum, err)
		}
		for i, arg := range args {
			if arg == "--grep" {
				if i+1 == len(args) {
					t.Fatalf("README line %d: missing --grep pattern", lineNum)
				}
				grep, err = regexp.Compile(args[i+1])
				if err != nil {
					t.Fatalf("README line %d: invalid --grep pattern: %v", lineNum, err)
				}
			}
		}
		stdout, stderr, code := run(t, root, args...)
		lastOutput.Reset()
		lastOutput.WriteString(stdout)
		if code != 0 || stdout == "" {
			t.Errorf("README line %d: exit %d, stdout %q, stderr %q", lineNum, code, stdout, stderr)
		}
		for _, arg := range args {
			if lineSuffix.MatchString(arg) {
				if grep == nil || !grep.MatchString(stdout) {
					t.Errorf("README line %d: output does not match preceding --grep pattern", lineNum)
				}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if examples == 0 {
		t.Fatal("README contains no shell examples")
	}
}
