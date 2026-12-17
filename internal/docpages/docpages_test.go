package docpages

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestLicenseMarkdownToHTML(t *testing.T) {
	out := MarkdownToHTML("# Title\n\nSome `code` and\nhttps://example.com here.\n\n" +
		"| A | B |\n|---|---|\n| x | **y** |\n")
	for _, want := range []string{
		`<h1 id="title">Title</h1>`,
		`<p>Some <code>code</code> and <a href="https://example.com">https://example.com</a> here.</p>`,
		`<th scope="col">A</th>`,
		"<td><strong>y</strong></td>",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in %s", want, out)
		}
	}
	if strings.Contains(out, "---") {
		t.Fatal(out)
	}
}

func TestMarkdownListsCodeAndLinks(t *testing.T) {
	out := MarkdownToHTML("Intro [site](https://example.com) and *this*.\n\n- one\n- two\n  - inner\n- three\n\n" +
		"1. first\n2. second\n\n```\na <b>\n```\n")
	if !strings.Contains(out, `<a href="https://example.com">site</a>`) || !strings.Contains(out, "<em>this</em>") {
		t.Fatal(out)
	}
	if strings.Count(out, "<ul>") != 2 || !strings.Contains(strings.ReplaceAll(out, "\n", ""), "<li>inner</li></ul>") {
		t.Fatal(out)
	}
	if !strings.Contains(out, "<ol>") || !strings.Contains(out, "<li>second") {
		t.Fatal(out)
	}
	if !strings.Contains(out, "<pre><code>a &lt;b&gt;</code></pre>") {
		t.Fatal(out)
	}
}

func TestEveryDocumentIsBuiltIn(t *testing.T) {
	for i, d := range Documents {
		if strings.Contains(Read(d.FileName, d.Folder), "was not found") {
			t.Fatalf("%d %s missing", i, d.Name)
		}
	}
}

func fakeRemote(t *testing.T, got map[string]string, tag string, tagErr error) *Remote {
	t.Helper()
	return &Remote{Dir: t.TempDir(), AppVersion: "1.0", ModRepo: func() string { return "me/mod" }, LauncherRepo: "me/launcher",
		Now: func() time.Time { return time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC) },
		Tag: func(repo string) (string, error) { return tag, tagErr },
		Get: func(address string) ([]byte, error) {
			if v, ok := got[address]; ok {
				return []byte(v), nil
			}
			return nil, errors.New("404")
		}}
}

func TestRefreshSavesAndReadPrefersIt(t *testing.T) {
	defer UseRemote(nil)
	got := map[string]string{}
	for _, d := range Documents {
		repo := "me/mod"
		if d.Folder == "root" {
			repo = "me/launcher"
		}
		got["https://raw.githubusercontent.com/"+repo+"/v9.9/"+d.FileName] = "fetched " + repo + " " + d.FileName
	}
	r := fakeRemote(t, got, "v9.9", nil)
	UseRemote(r)
	if SourceNote("CHANGELOG.md", "mod") != "Built into this launcher." {
		t.Fatal("before a fetch it is built in")
	}
	res := Refresh()
	if res.Fetched != len(Documents) || res.Changed != len(Documents) || res.Failed != 0 {
		t.Fatalf("%+v", res)
	}
	// Fetching again finds nothing new and leaves the saved copies alone.
	if again := Refresh(); again.Changed != 0 || again.Fetched != len(Documents) || again.Summary() != "The documents are up to date." {
		t.Fatalf("%+v %s", again, again.Summary())
	}
	if Read("CHANGELOG.md", "mod") != "fetched me/mod CHANGELOG.md" || Read("CHANGELOG.md", "root") != "fetched me/launcher CHANGELOG.md" {
		t.Fatal("the fetched copies are read")
	}
	if n := SourceNote("CHANGELOG.md", "mod"); !strings.Contains(n, "release v9.9") || !strings.Contains(n, "December 16, 2026") {
		t.Fatal(n)
	}
	// A different launcher version does not use the launcher's saved documents, but keeps the mod's.
	r.AppVersion = "2.0"
	if strings.HasPrefix(Read("CHANGELOG.md", "root"), "fetched") || !strings.HasPrefix(Read("CHANGELOG.md", "mod"), "fetched") {
		t.Fatal("only the launcher's own documents depend on the launcher version")
	}
}

func TestRefreshFallsBackToBranchAndKeepsBuiltIn(t *testing.T) {
	defer UseRemote(nil)
	// No release: the default branch. One file missing there: that one stays built in.
	got := map[string]string{}
	for _, d := range Documents {
		if d.FileName == "LICENSE" {
			continue
		}
		repo := "me/mod"
		if d.Folder == "root" {
			repo = "me/launcher"
		}
		got["https://raw.githubusercontent.com/"+repo+"/HEAD/"+d.FileName] = "branch " + d.FileName
	}
	UseRemote(fakeRemote(t, got, "", errors.New("no release")))
	res := Refresh()
	if res.Fetched == 0 || res.Failed != 2 || res.Problem == "" {
		t.Fatalf("%+v", res)
	}
	if strings.HasPrefix(Read("LICENSE", "mod"), "branch") || !strings.HasPrefix(Read("CHANGELOG.md", "mod"), "branch") {
		t.Fatal("a missing file stays built in")
	}
	if !strings.Contains(SourceNote("CHANGELOG.md", "mod"), "main branch") {
		t.Fatal(SourceNote("CHANGELOG.md", "mod"))
	}
}

func TestRefreshWithNothingReachableChangesNothing(t *testing.T) {
	defer UseRemote(nil)
	UseRemote(fakeRemote(t, nil, "v1", nil))
	res := Refresh()
	if res.Fetched != 0 || res.Failed != len(Documents) || !strings.Contains(res.Summary(), "could not be fetched") {
		t.Fatalf("%+v %s", res, res.Summary())
	}
	if strings.Contains(Read("CHANGELOG.md", "mod"), "was not found") || SourceNote("CHANGELOG.md", "mod") != "Built into this launcher." {
		t.Fatal("built in stays")
	}
}

func TestRefreshRefusesAMisspeltRepository(t *testing.T) {
	defer UseRemote(nil)
	r := fakeRemote(t, nil, "v1", nil)
	r.ModRepo = func() string { return "not a repo/../x" }
	UseRemote(r)
	if res := Refresh(); res.Problem == "" || !strings.Contains(res.Problem, "owner/name") {
		t.Fatalf("%+v", res)
	}
}
