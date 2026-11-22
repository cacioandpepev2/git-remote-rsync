package main

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

type ref struct {
	value string
}

const version = "0.2.0"

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println("git-remote-rsync version " + version)
		fmt.Println("Copyright © 2026 Artem Novak")
		return
	}

	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: git-remote-rsync <remote> <url>")
		os.Exit(2)
	}

	remoteURL := os.Args[2]
	if !strings.HasPrefix(remoteURL, "rsync://") {
		fmt.Fprintln(os.Stderr, "git-remote-rsync: expected an rsync:// URL")
		os.Exit(2)
	}

	if err := run(os.Stdin, os.Stdout, remoteURL); err != nil {
		fmt.Fprintln(os.Stderr, "git-remote-rsync:", err)
		os.Exit(1)
	}
}

func run(input *os.File, output *os.File, remoteURL string) error {
	scanner := bufio.NewScanner(input)
	writer := bufio.NewWriter(output)
	defer writer.Flush()

	for scanner.Scan() {
		command := scanner.Text()

		if command == "" {
			continue
		}

		switch {
		case command == "capabilities":
			fmt.Fprintln(writer, "fetch")
			fmt.Fprintln(writer, "option")
			fmt.Fprintln(writer)

		case strings.HasPrefix(command, "option "):
			fmt.Fprintln(writer, "unsupported")

		case command == "list" || command == "list for-push":
			if err := listRefs(remoteURL, writer); err != nil {
				return err
			}

		case strings.HasPrefix(command, "fetch "):
			if err := validateFetchCommand(command); err != nil {
				return err
			}

			requestedOIDs := []string{strings.Fields(command)[1]}
			terminated := false
			for scanner.Scan() {
				next := scanner.Text()
				if next == "" {
					terminated = true
					break
				}
				if err := validateFetchCommand(next); err != nil {
					return err
				}
				requestedOIDs = append(requestedOIDs, strings.Fields(next)[1])
			}
			if err := scanner.Err(); err != nil {
				return err
			}
			if !terminated {
				return fmt.Errorf("unterminated fetch batch")
			}

			if err := fetchObjects(remoteURL, requestedOIDs); err != nil {
				return err
			}
			fmt.Fprintln(writer)

		default:
			return fmt.Errorf("unsupported command: %s", command)
		}

		if err := writer.Flush(); err != nil {
			return err
		}
	}

	return scanner.Err()
}

func validateFetchCommand(command string) error {
	fields := strings.Fields(command)
	if len(fields) != 3 || fields[0] != "fetch" || !validOID(fields[1]) {
		return fmt.Errorf("invalid fetch command: %s", command)
	}
	return nil
}

func fetchObjects(remoteURL string, requestedOIDs []string) error {
	objectDir := os.Getenv("GIT_OBJECT_DIRECTORY")
	if objectDir == "" {
		gitDir := os.Getenv("GIT_DIR")
		if gitDir == "" {
			return fmt.Errorf("GIT_DIR is not set")
		}
		objectDir = filepath.Join(gitDir, "objects")
	}

	if err := os.MkdirAll(objectDir, 0755); err != nil {
		return err
	}

	fmt.Fprintf(os.Stderr, "fetching objects from %s...\n", remoteURL)

	source := strings.TrimRight(remoteURL, "/") + "/objects/"
	destination := filepath.Clean(objectDir) + string(os.PathSeparator)

	cmd := exec.Command(
		"rsync",
		"--archive",
		"--partial",
		"--partial-dir=.rsync-partial",
		"--quiet",
		"--exclude=info/alternates",
		source,
		destination,
	)

	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("rsync objects: %w: %s", err, strings.TrimSpace(string(output)))
	}

	fmt.Fprintln(os.Stderr, "verifying requested objects")

	if err := verifyFetchedObjects(requestedOIDs); err != nil {
		return err
	}

	fmt.Fprintln(os.Stderr, "fetch complete")
	return nil
}

func verifyFetchedObjects(oids []string) error {
	if len(oids) == 0 {
		return nil
	}

	cmd := exec.Command("git", "cat-file", "--batch-check")
	cmd.Env = append(os.Environ(), "GIT_NO_LAZY_FETCH=1")
	cmd.Stdin = strings.NewReader(strings.Join(oids, "\n") + "\n")
	cmd.Stderr = os.Stderr

	output, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("verify fetched objects: %w", err)
	}

	scanner := bufio.NewScanner(strings.NewReader(string(output)))
	count := 0

	for scanner.Scan() {
		if count >= len(oids) {
			return fmt.Errorf("verify fetched objects: unexpected extra result")
		}

		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 || fields[0] != oids[count] ||
			fields[1] == "missing" {
			return fmt.Errorf("requested object %s is missing or invalid after rsync",
				oids[count])
		}

		count++
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read verification results: %w", err)
	}

	if count != len(oids) {
		return fmt.Errorf("verify fetched objects: expected %d results, got %d",
			len(oids), count)
	}

	return nil
}

func validOID(value string) bool {
	if len(value) != 40 && len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func rsyncFile(source, destination string) error {
	cmd := exec.Command("rsync", "--archive", "--quiet", source, destination)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("rsync %s: %w: %s", source, err, strings.TrimSpace(string(output)))
	}
	return nil
}

func listRefs(remoteURL string, writer *bufio.Writer) error {
	tmp, err := os.MkdirTemp("", "git-remote-rsync-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	base := strings.TrimRight(remoteURL, "/") + "/"

	if err := rsyncFile(base+"HEAD", filepath.Join(tmp, "HEAD")); err != nil {
		return err
	}

	if err := os.Mkdir(filepath.Join(tmp, "refs"), 0700); err != nil {
		return err
	}

	if err := rsyncFile(base+"packed-refs", filepath.Join(tmp, "packed-refs")); err != nil {
		return err
	}

	if err := rsyncFile(base+"refs/", filepath.Join(tmp, "refs")+"/"); err != nil {
		return err
	}

	refs := make(map[string]ref)

	packed, err := os.ReadFile(filepath.Join(tmp, "packed-refs"))
	if err != nil {
		return err
	}

	peeled := make(map[string]string)
	previousTag := ""

	for _, line := range strings.Split(string(packed), "\n") {
		fields := strings.Fields(line)

		if len(fields) == 2 && validOID(fields[0]) {
			refs[fields[1]] = ref{value: fields[0]}
			previousTag = fields[1]
			continue
		}

		if len(fields) == 1 && strings.HasPrefix(fields[0], "^") &&
			validOID(strings.TrimPrefix(fields[0], "^")) &&
			previousTag != "" {
			peeled[previousTag] = strings.TrimPrefix(fields[0], "^")
			previousTag = ""
			continue
		}

		previousTag = ""
	}

	err = filepath.WalkDir(filepath.Join(tmp, "refs"), func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !entry.Type().IsRegular() {
			return nil
		}

		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		value := strings.TrimSpace(string(data))
		name, err := filepath.Rel(tmp, path)
		if err != nil {
			return err
		}
		name = filepath.ToSlash(name)

		if strings.HasPrefix(value, "ref: ") {
			refs[name] = ref{value: "@" + strings.TrimPrefix(value, "ref: ")}
		} else if validOID(value) {
			refs[name] = ref{value: value}
		}
		return nil
	})
	if err != nil {
		return err
	}

	head, err := os.ReadFile(filepath.Join(tmp, "HEAD"))
	if err != nil {
		return err
	}

	headValue := strings.TrimSpace(string(head))
	if strings.HasPrefix(headValue, "ref: ") {
		fmt.Fprintf(writer, "@%s HEAD\n", strings.TrimPrefix(headValue, "ref: "))
	} else if validOID(headValue) {
		fmt.Fprintf(writer, "%s HEAD\n", headValue)
	}

	names := make([]string, 0, len(refs))
	for name := range refs {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		fmt.Fprintf(writer, "%s %s\n", refs[name].value, name)
		if oid, ok := peeled[name]; ok {
			fmt.Fprintf(writer, "%s %s^{}\n", oid, name)
		}
	}

	fmt.Fprintln(writer)
	return nil
}
