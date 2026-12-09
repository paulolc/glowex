package ui

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/log"
)

// Mermaid diagrams (design B14): a fenced block tagged "mermaid"
// is handed to an external mermaid-to-text renderer — figurehead —
// and its ASCII/Unicode output replaces the block, wrapped in a
// plain fence so glamour shows it as preformatted text. The
// substitution happens here, at the glowex layer, before glamour
// renders; the fork is untouched. A renderer that is missing or
// fails leaves the source block as-is.

// substituteMermaidDiagrams replaces every mermaid block in the
// document with its rendered diagram. It is a no-op when no
// renderer is configured or the document mentions no mermaid
// block.
func (m *pagerModel) substituteMermaidDiagrams(markdown string) string {
	if m.common.cfg.MermaidRenderer == "" {
		return markdown
	}
	if !strings.Contains(strings.ToLower(markdown), "mermaid") {
		return markdown
	}
	lines := strings.Split(markdown, "\n")
	var out []string
	for i := 0; i < len(lines); {
		fence, info, ok := parseFenceOpen(lines[i])
		if !ok {
			out = append(out, lines[i])
			i++
			continue
		}
		// Find the closing fence (a line of at least as many
		// backticks and nothing else).
		j := i + 1
		for j < len(lines) && !isFenceClose(lines[j], fence) {
			j++
		}
		if j >= len(lines) {
			// Unterminated block: copy the rest verbatim.
			out = append(out, lines[i:]...)
			break
		}
		if firstWord(info) == "mermaid" {
			src := strings.Join(lines[i+1:j], "\n")
			if art, ok := m.renderMermaidDiagram(src); ok {
				out = append(out, fenceFor(art), art, fenceFor(art))
				i = j + 1
				continue
			}
		}
		out = append(out, lines[i:j+1]...)
		i = j + 1
	}
	return strings.Join(out, "\n")
}

// parseFenceOpen reports whether a line opens a fenced code block,
// returning the fence (its backticks) and the info string.
func parseFenceOpen(line string) (fence, info string, ok bool) {
	t := strings.TrimSpace(line)
	n := 0
	for n < len(t) && t[n] == '`' {
		n++
	}
	if n < 3 {
		return "", "", false
	}
	return t[:n], strings.TrimSpace(t[n:]), true
}

func isFenceClose(line, fence string) bool {
	t := strings.TrimSpace(line)
	if len(t) < len(fence) {
		return false
	}
	for i := 0; i < len(t); i++ {
		if t[i] != '`' {
			return false
		}
	}
	return true
}

func firstWord(s string) string {
	if i := strings.IndexAny(s, " \t"); i >= 0 {
		s = s[:i]
	}
	return strings.ToLower(s)
}

// fenceFor picks a fence that the diagram art cannot close early.
func fenceFor(art string) string {
	for _, line := range strings.Split(art, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			return "````"
		}
	}
	return "```"
}

// renderMermaidDiagram runs the configured renderer on one
// diagram's source, with a content-hash cache. The second result
// is false when the diagram should be shown as source instead.
func (m *pagerModel) renderMermaidDiagram(src string) (string, bool) {
	renderer := m.common.cfg.MermaidRenderer
	keyMaterial := renderer + "\x00" + src
	sum := sha256.Sum256([]byte(keyMaterial))
	cacheFile := ""
	if dir := m.mermaidCacheDir(); dir != "" {
		cacheFile = filepath.Join(dir, hex.EncodeToString(sum[:])+".txt")
		if data, err := os.ReadFile(cacheFile); err == nil && len(data) > 0 {
			return strings.TrimRight(string(data), "\n"), true
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, renderer, "convert", "--color", "never")
	cmd.Stdin = strings.NewReader(src)
	out, err := cmd.Output()
	if err != nil {
		log.Debug("mermaid renderer failed; keeping source", "err", err)
		return "", false
	}
	art := strings.TrimRight(string(out), "\n")
	if strings.TrimSpace(art) == "" {
		return "", false
	}
	if cacheFile != "" {
		if err := os.MkdirAll(filepath.Dir(cacheFile), 0o755); err == nil { //nolint:gosec
			_ = os.WriteFile(cacheFile, []byte(art), 0o644) //nolint:gosec
		}
	}
	return art, true
}

func (m *pagerModel) mermaidCacheDir() string {
	if m.common.cfg.MermaidCacheDir != "" {
		return m.common.cfg.MermaidCacheDir
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(base, "glow", "glowex-mermaid")
}
