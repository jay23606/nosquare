package viewer

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/layer87-labs/nosquare/fault"
)

func use(t *testing.T, replacement fs.FS) {
	t.Helper()
	before := files
	files = replacement
	t.Cleanup(func() { files = before })
}

var small = fstest.MapFS{
	"dist/app/index.html":         {Data: []byte("<title>app</title>")},
	"dist/lib/nosquare-viewer.js": {Data: []byte(`const x = "</script><!--";`)},
}

func TestPageKeepsScriptAndDataApart(t *testing.T) {
	use(t, small)
	out, err := Page(`<b>"Home"`, "en", false, []byte(`{"name":"</script><script>alert(1)</script>"}`))
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	if n := strings.Count(strings.ToLower(text), "</script"); n != 2 {
		t.Errorf("%d script ends, want 2:\n%s", n, text)
	}
	for _, want := range []string{
		`<title>&lt;b&gt;&#34;Home&#34;</title>`, `\u003c/script>\u003cscript>alert(1)`, `const x = "<\/script><\!--";`,
		`script-src &#39;sha256-`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("%s is missing in\n%s", want, text)
		}
	}
	if _, err := Page("", "en", false, []byte("{")); err == nil {
		t.Error("broken JSON was accepted")
	}
}

func TestPageHasTheGivenLanguage(t *testing.T) {
	use(t, small)
	for fixed, want := range map[bool]string{true: `<html lang="de" data-fixed-lang>`, false: `<html lang="de">`} {
		out, err := Page("", "de", fixed, []byte("{}"))
		if err != nil || !strings.Contains(string(out), want) {
			t.Errorf("fixed %v: no %s, %v", fixed, want, err)
		}
	}
}

func TestHandler(t *testing.T) {
	use(t, small)
	handler, err := Handler([]Building{{ID: "home", Name: "Home"}}, func(_ context.Context, id string) ([]byte, error) {
		return []byte(`{"id":"` + id + `"}`), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		path string
		code int
		want string
	}{
		{"/", 200, "<title>app</title>"},
		{"/?building=home", 200, "<title>app</title>"},
		{"/buildings/index.json", 200, `[{"id":"home","name":"Home"}]`},
		{"/buildings/home.json", 200, `{"id":"home"}`},
		{"/buildings/other.json", 404, ""},
		{"/viewer.go", 404, ""},
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", test.path, nil))
		body, _ := io.ReadAll(w.Body)
		if w.Code != test.code || !strings.Contains(string(body), test.want) {
			t.Errorf("%s: %d %s", test.path, w.Code, body)
		}
	}
}

func TestWithoutViewer(t *testing.T) {
	use(t, nil)
	if _, err := Page("", "en", false, nil); !errors.Is(err, &fault.Error{Code: fault.NoViewer}) {
		t.Error(err)
	}
}
