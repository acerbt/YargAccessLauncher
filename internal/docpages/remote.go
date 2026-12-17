package docpages

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Fetching the documents from their repositories. The copies built into the exe are the fallback; Refresh
// saves newer ones under Dir, and Read prefers a saved copy. The mod's documents come from the mod's latest
// release (so the changelog matches the mod you would update to), the launcher's from the launcher's latest
// release. A repository with no release is read from its default branch.

// Remote is how documents are fetched and where they are kept.
type Remote struct {
	// Dir is the folder the fetched documents are saved in. Empty saves nothing.
	Dir string
	// AppVersion is the launcher's version. The launcher's own documents saved by another version are not used.
	AppVersion string
	// ModRepo is the mod's repository, owner/name, read each time (it is a setting).
	ModRepo func() string
	// LauncherRepo is the launcher's repository, owner/name.
	LauncherRepo string
	// Tag is the tag of a repository's latest release.
	Tag func(repo string) (string, error)
	// Get is the body of a web address.
	Get func(address string) ([]byte, error)
	// Now is the time, a variable so tests can fix it.
	Now func() time.Time
}

var remote *Remote

// UseRemote turns on fetching and saved copies. Without it only the built-in documents are shown.
func UseRemote(r *Remote) { remote = r }

// info is saved next to each fetched document.
type info struct {
	Ref string `json:"ref"`
	At  string `json:"at"`
	App string `json:"app"`
}

const maxDocument = 4 << 20

var repoName = regexp.MustCompile(`^[\w.-]+/[\w.-]+$`)

func (r *Remote) path(folder, fileName string) string {
	return filepath.Join(r.Dir, "documents", folder, fileName)
}

func (r *Remote) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func (r *Remote) repo(folder string) string {
	if folder == "mod" {
		if r.ModRepo == nil {
			return ""
		}
		return strings.TrimSpace(r.ModRepo())
	}
	return strings.TrimSpace(r.LauncherRepo)
}

// saved is the fetched copy of a document and what it was fetched from, when there is a usable one.
func (r *Remote) saved(folder, fileName string) ([]byte, *info, bool) {
	if r == nil || r.Dir == "" {
		return nil, nil, false
	}
	b, err := os.ReadFile(r.path(folder, fileName))
	if err != nil || len(b) == 0 {
		return nil, nil, false
	}
	var in info
	meta, err := os.ReadFile(r.path(folder, fileName) + ".json")
	if err != nil || json.Unmarshal(meta, &in) != nil {
		return nil, nil, false
	}
	// The launcher's own documents describe the launcher that fetched them; a newer launcher has its own built in.
	if folder != "mod" && in.App != r.AppVersion {
		return nil, nil, false
	}
	return b, &in, true
}

// SourceNote says where a document's text comes from.
func SourceNote(fileName, folder string) string {
	_, in, ok := remote.saved(folder, fileName)
	if !ok {
		return "Built into this launcher."
	}
	when := in.At
	if t, err := time.Parse(time.RFC3339, in.At); err == nil {
		when = t.Local().Format("January 2, 2006")
	}
	if in.Ref == "HEAD" {
		return "Fetched from GitHub on " + when + ", from the main branch."
	}
	return "Fetched from GitHub on " + when + ", from release " + in.Ref + "."
}

// RefreshResult is what Refresh did.
type RefreshResult struct {
	Fetched, Changed, Failed int
	// Problem is the first thing that went wrong, empty when nothing did.
	Problem string
}

// Summary is a sentence for the screen reader.
func (r RefreshResult) Summary() string {
	switch {
	case r.Fetched == 0 && r.Failed == 0:
		return "There was nothing to fetch."
	case r.Fetched == 0:
		return "The documents could not be fetched, so the ones already here are shown. " + r.Problem
	case r.Changed == 0 && r.Failed == 0:
		return "The documents are up to date."
	case r.Failed > 0:
		return fmt.Sprintf("Updated %d of %d documents from GitHub; the rest are as they were. %s", r.Changed, r.Fetched+r.Failed, r.Problem)
	}
	return fmt.Sprintf("Updated %d documents from GitHub.", r.Changed)
}

// Refresh fetches every document from its repository and saves the ones that differ from what is shown now (a saved
// copy, else the built-in one), so a document that has not changed is left alone.
func Refresh() RefreshResult {
	r := remote
	var res RefreshResult
	if r == nil || r.Dir == "" || r.Get == nil {
		res.Problem = "Fetching is not set up."
		return res
	}
	problem := func(s string) {
		if res.Problem == "" {
			res.Problem = s
		}
	}
	for _, folder := range []string{"mod", "root"} {
		repo := r.repo(folder)
		if !repoName.MatchString(repo) {
			for _, d := range Documents {
				if d.Folder == folder {
					res.Failed++
				}
			}
			problem(fmt.Sprintf("The repository %q is not written as owner/name.", repo))
			continue
		}
		ref := "HEAD"
		if r.Tag != nil {
			if tag, err := r.Tag(repo); err == nil && strings.TrimSpace(tag) != "" {
				ref = strings.TrimSpace(tag)
			}
		}
		for _, d := range Documents {
			if d.Folder != folder {
				continue
			}
			body, used, err := r.fetch(repo, ref, d.FileName)
			if err != nil {
				res.Failed++
				problem(fmt.Sprintf("%s: %v", d.FileName, err))
				continue
			}
			res.Fetched++
			if string(body) == Read(d.FileName, d.Folder) {
				continue
			}
			if err := r.save(folder, d.FileName, body, used); err != nil {
				res.Fetched--
				res.Failed++
				problem(err.Error())
				continue
			}
			res.Changed++
		}
	}
	return res
}

// fetch gets a file at a release tag, or from the default branch when the tag does not have it.
func (r *Remote) fetch(repo, ref, fileName string) ([]byte, string, error) {
	try := func(ref string) ([]byte, error) {
		address := "https://raw.githubusercontent.com/" + repo + "/" + url.PathEscape(ref) + "/" + url.PathEscape(fileName)
		b, err := r.Get(address)
		if err != nil {
			return nil, err
		}
		if len(strings.TrimSpace(string(b))) == 0 || len(b) > maxDocument {
			return nil, fmt.Errorf("the file was empty or too large")
		}
		return b, nil
	}
	b, err := try(ref)
	if err != nil && ref != "HEAD" {
		if b2, err2 := try("HEAD"); err2 == nil {
			return b2, "HEAD", nil
		}
	}
	return b, ref, err
}

func (r *Remote) save(folder, fileName string, body []byte, ref string) error {
	p := r.path(folder, fileName)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	meta, _ := json.Marshal(info{Ref: ref, At: r.now().UTC().Format(time.RFC3339), App: r.AppVersion})
	// The text is written last, so a copy is only used with its details.
	if err := os.WriteFile(p+".json", meta, 0o644); err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, body, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}
