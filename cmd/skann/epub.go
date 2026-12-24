package main

// The epub step: pandoc turns the finished book into an EPUB for a
// reader or a phone. Page marks become empty anchors («#s42»), so
// the text reads clean and a page can still be found.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var rePageMark = regexp.MustCompile(`\[s\. (\w+)\] ?`)

func writeEpub(o nbOptions) error {
	raw, err := os.ReadFile(o.book())
	if err != nil {
		return err
	}
	head, body := splitFront(string(raw))
	body = rePageMark.ReplaceAllString(body, "[]{#s$1}")
	tmp, err := os.MkdirTemp("", "skann")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	src := filepath.Join(tmp, o.slug+".md")
	err = os.WriteFile(src, []byte(head+body), 0o644)
	if err != nil {
		return err
	}
	out := o.shelfFile(".epub")
	args := []string{src, "-f", "markdown", "-t", "epub3",
		"--split-level=2", "-M", "lang=" + o.lang.code, "-o", out}
	if y := frontValue(head, "year"); y != "" {
		args = append(args, "-M", "date="+y)
	}
	cmd := exec.Command("pandoc", args...)
	if b, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("pandoc: %v: %s", err, b)
	}
	fmt.Printf("wrote %s\n", out)
	return nil
}

// frontValue reads «key: value» from the metadata block.
func frontValue(head, key string) string {
	for _, l := range strings.Split(head, "\n") {
		if v, ok := strings.CutPrefix(l, key+": "); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
