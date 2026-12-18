package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/astrojerms/doct/internal/agentops"
	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

// Keep the original path for both reads, including any symlink/.. components.
func localMarkdown(path string) bool {
	ext := filepath.Ext(path)
	return !strings.HasPrefix(path, "-") && !strings.Contains(path, "://") &&
		(strings.EqualFold(ext, ".md") || strings.EqualFold(ext, ".markdown"))
}

func referenceCommand(args []string, out io.Writer) error {
	if err := validArgs(args); err != nil {
		return err
	}
	if len(args) < 2 || !localMarkdown(args[1]) {
		return fmt.Errorf("doct %s requires a local Markdown path (.md or .markdown), not an option or URL", args[0])
	}
	path := args[1]
	var ref review.ThreadReference
	asJSON := false
	if args[0] == "reference" {
		if len(args) != 3 {
			return errors.New("usage: doct reference PATH THREAD_ID")
		}
		if strings.TrimSpace(args[2]) == "" || strings.HasPrefix(args[2], "-") {
			return errors.New("doct reference requires a nonblank thread ID not beginning with a dash")
		}
	} else {
		asJSON = len(args) == 4 && args[3] == "--json"
		if len(args) != 3 && !asJSON {
			return errors.New("usage: doct follow PATH REF [--json]")
		}
		var err error
		ref, err = review.ParseReference(args[2])
		if err != nil {
			return err
		}
	}

	// Validate, match and project from the same pair. Looking the ID up
	// again with a separate thread command could disclose a replacement.
	snapshot, err := document.Read(path)
	if err != nil {
		return err
	}
	doc, file, err := review.LoadWithAssets(snapshot, nil)
	if err != nil {
		return err
	}
	if file.DocumentID == "" {
		return errors.New("missing adjacent review; choose the matching Markdown file and its .doct.json sidecar")
	}
	if args[0] == "reference" {
		t, err := file.Find(args[2])
		if err != nil {
			return errors.New("thread not found in this review or hidden")
		}
		token, err := review.Reference(file.DocumentID, doc.Revision(), t)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(out, token)
		return err
	}

	revision := doc.Revision()
	t, err := ref.Find(&file, revision)
	if err != nil {
		return err
	}
	var index *artifact.Index
	if !t.Target.IsZero() {
		index = doc.Artifacts()
	}
	result := agentops.ThreadDetail(session.View{
		Path: path, DocumentID: file.DocumentID, Revision: revision,
		Threads: []session.Thread{session.ProjectThread(file.Project(review.Access{}), t, doc.Markdown, revision, index)},
	}, asJSON)
	if asJSON {
		return json.NewEncoder(out).Encode(result)
	}
	w := bufio.NewWriter(out)
	printReview(w, &result)
	return w.Flush()
}
