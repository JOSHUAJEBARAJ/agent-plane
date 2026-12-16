package agentplane

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPreviewDirectoryDiscovery(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is required to exercise the preview discovery script")
	}
	for _, tc := range []struct {
		name      string
		files     []string
		want      string
		errorText string
	}{
		{name: "root", files: []string{"index.html"}, want: "index.html"},
		{name: "nested portfolio", files: []string{"portfolio/index.html", "portfolio/style.css"}, want: "portfolio/index.html"},
		{name: "root takes precedence", files: []string{"index.html", "example/index.html"}, want: "index.html"},
		{name: "ignore dependencies", files: []string{"portfolio/index.html", "node_modules/demo/index.html", ".git/index.html"}, want: "portfolio/index.html"},
		{name: "named homepage", files: []string{"portfolio.html", "style.css"}, want: "portfolio.html"},
		{name: "ignore matplotlib dependency pages", files: []string{
			"sales_report.html",
			".local/lib/python3.12/site-packages/matplotlib/backends/web_backend/all_figures.html",
			".local/lib/python3.12/site-packages/matplotlib/backends/web_backend/ipython_inline_figure.html",
			".local/lib/python3.12/site-packages/matplotlib/backends/web_backend/single_figure.html",
		}, want: "sales_report.html"},
		{name: "ignore dependency indexes", files: []string{
			"reports/sales_report.html", ".local/share/docs/index.html",
			"python/lib/site-packages/package/index.html", "python/lib/dist-packages/package/demo.html",
			".cache/docs/index.html", ".venv/docs/index.html", "venv/docs/index.html",
		}, want: "reports/sales_report.html"},
		{name: "dependencies alone are not a website", files: []string{
			".local/lib/python3.12/site-packages/package/demo.html",
		}, errorText: "no HTML files"},
		{name: "nested named homepage", files: []string{"my portfolio/Joshua portfolio.html", "my portfolio/style.css"}, want: "my portfolio/Joshua portfolio.html"},
		{name: "htm homepage", files: []string{"site/home.htm"}, want: "site/home.htm"},
		{name: "index preferred to other pages", files: []string{"site/index.html", "site/about.html"}, want: "site/index.html"},
		{name: "ambiguous named pages", files: []string{"portfolio.html", "about.html"}, errorText: "multiple HTML entry points"},
		{name: "missing website", files: []string{"report.csv"}, errorText: "no HTML files"},
		{name: "multiple websites", files: []string{"one/index.html", "two/index.html"}, errorText: "multiple HTML entry points"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			for _, file := range tc.files {
				name := filepath.Join(root, file)
				if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(name, []byte("test"), 0644); err != nil {
					t.Fatal(err)
				}
			}
			// Neither symlinked directories nor symlinked indexes are candidates.
			outside := t.TempDir()
			if err := os.WriteFile(filepath.Join(outside, "index.html"), []byte("outside"), 0644); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, filepath.Join(root, "external")); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(filepath.Join(root, "linked"), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(outside, "index.html"), filepath.Join(root, "linked/index.html")); err != nil {
				t.Fatal(err)
			}
			output, err := exec.Command(python, "-c", previewDirectoryScript, root).CombinedOutput()
			if tc.errorText != "" {
				if err == nil || !strings.Contains(string(output), tc.errorText) {
					t.Fatalf("got %q, %v; want %q", output, err, tc.errorText)
				}
				return
			}
			if err != nil {
				t.Fatalf("%s: %v", output, err)
			}
			// macOS temporary paths may contain symlinked parent directories.
			resolved, err := filepath.EvalSymlinks(filepath.Join(root, tc.want))
			if err != nil {
				t.Fatal(err)
			}
			if strings.TrimSpace(string(output)) != resolved {
				t.Fatalf("got %q, want %q", output, resolved)
			}
		})
	}
}
