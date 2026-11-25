package desktop

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	maxContextFiles       = 5
	maxContextImages      = 4
	maxContextImageSize   = 5 << 20
	maxContextImagesTotal = 8 << 20
)

// FileReferences converts native picker results into the engine's quoted
// project-relative references. The engine decides what it can attach at run time.
func FileReferences(project string, paths []string) ([]string, error) {
	if len(paths) > maxContextFiles+maxContextImages {
		return nil, fmt.Errorf("choose up to %d text files and %d images", maxContextFiles, maxContextImages)
	}
	root, err := os.OpenRoot(project)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	var refs []string
	var texts, images int
	var imageBytes int64
	for _, path := range paths {
		rel, err := filepath.Rel(project, path)
		if err != nil || !filepath.IsLocal(rel) {
			return nil, errors.New("choose files inside this session's project")
		}
		info, err := root.Lstat(rel)
		if err != nil || !info.Mode().IsRegular() {
			return nil, errors.New("choose regular files inside this session's project")
		}
		ref := "@" + strconv.Quote(filepath.ToSlash(rel))
		if slices.Contains(refs, ref) {
			continue
		}
		switch strings.ToLower(filepath.Ext(rel)) {
		case ".png", ".jpg", ".jpeg", ".gif", ".webp":
			if info.Size() > maxContextImageSize {
				return nil, fmt.Errorf("%s is larger than GoHarness's 5 MiB image limit", filepath.Base(rel))
			}
			images++
			imageBytes += info.Size()
		default:
			if info.Size() > 64<<10 {
				return nil, fmt.Errorf("%s is larger than GoHarness's 64 KiB text attachment limit", filepath.Base(rel))
			}
			texts++
		}
		refs = append(refs, ref)
	}
	if texts > maxContextFiles || images > maxContextImages {
		return nil, fmt.Errorf("choose up to %d text files and %d images", maxContextFiles, maxContextImages)
	}
	if imageBytes > maxContextImagesTotal {
		return nil, errors.New("choose images totaling no more than 8 MiB")
	}
	return refs, nil
}

// displayUserContext reads the engine's length-delimited file blocks so the
// conversation can show references without rendering the whole attachment.
func displayUserContext(content string) (string, []string) {
	const prefix = "\n\n<file path="
	const end = "\n</file>"
	search := content
	for len(search) > 0 {
		before, suffix, ok := strings.Cut(search, prefix)
		if !ok {
			break
		}
		start := len(content) - len(search) + len(before)
		paths := []string{}
		for len(paths) < maxContextFiles {
			quoted, err := strconv.QuotedPrefix(suffix)
			if err != nil {
				break
			}
			path, err := strconv.Unquote(quoted)
			fields, ok := strings.CutPrefix(suffix[len(quoted):], " bytes=")
			if !ok {
				break
			}
			delimiter := strings.Index(fields[:min(len(fields), 8)], ">\n")
			if delimiter < 1 {
				break
			}
			size, lengthErr := strconv.Atoi(fields[:delimiter])
			body := fields[delimiter+2:]
			if err != nil || path == "" || lengthErr != nil || size < 0 || size > len(body) || !strings.HasPrefix(body[size:], end) {
				break
			}
			paths = append(paths, path)
			rest := body[size+len(end):]
			if rest == "" {
				return content[:start], paths
			}
			suffix, ok = strings.CutPrefix(rest, prefix)
			if !ok {
				break
			}
		}
		search = content[start+len(prefix):]
	}
	return content, nil
}
