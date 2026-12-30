package appui

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFetchLatestReleasePicksHighestFromList(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{"tag_name":"v0.6.51","draft":false,"prerelease":false,"assets":[{"name":"DeepMac-0.6.51-arm64.dmg","browser_download_url":"https://example.test/051.dmg","size":10}]},
			{"tag_name":"v0.6.76","draft":false,"prerelease":false,"assets":[{"name":"DeepMac-0.6.76-arm64.dmg","browser_download_url":"https://example.test/076.dmg","size":20}]},
			{"tag_name":"v0.6.77","draft":true,"prerelease":false,"assets":[{"name":"DeepMac-0.6.77-arm64.dmg","browser_download_url":"https://example.test/077.dmg"}]},
			{"tag_name":"v0.6.78","draft":false,"prerelease":true,"assets":[{"name":"DeepMac-0.6.78-arm64.dmg","browser_download_url":"https://example.test/078.dmg"}]},
			{"tag_name":"v0.6.79","draft":false,"prerelease":false,"assets":[]},
			{"tag_name":"v0.6.75","draft":false,"prerelease":false,"assets":[]}
		]`))
	}))
	defer srv.Close()
	oldList, oldAPI, oldPage := updateListAPIURL, updateAPIURL, updatePageURL
	updateListAPIURL, updateAPIURL, updatePageURL = srv.URL+"/releases", srv.URL+"/latest", srv.URL+"/page"
	defer func() { updateListAPIURL, updateAPIURL, updatePageURL = oldList, oldAPI, oldPage }()

	info, err := fetchLatestRelease()
	if err != nil {
		t.Fatalf("fetchLatestRelease: %v", err)
	}
	if info.Version != "0.6.76" {
		t.Fatalf("version = %q, want 0.6.76", info.Version)
	}
	if a := info.preferredUpdateAsset(); a == nil || a.Name != "DeepMac-0.6.76-arm64.dmg" {
		t.Fatalf("asset = %+v", a)
	}
}

func TestFetchLatestReleaseFallsBackToReleasePageRedirect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases", "/latest":
			w.WriteHeader(http.StatusForbidden)
		case "/page":
			http.Redirect(w, r, "https://github.com/shaoao/deepseek-desk/releases/tag/v0.6.77", http.StatusFound)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	oldList, oldAPI, oldPage := updateListAPIURL, updateAPIURL, updatePageURL
	updateListAPIURL, updateAPIURL, updatePageURL = srv.URL+"/releases", srv.URL+"/latest", srv.URL+"/page"
	defer func() { updateListAPIURL, updateAPIURL, updatePageURL = oldList, oldAPI, oldPage }()

	info, err := fetchLatestRelease()
	if err != nil {
		t.Fatalf("fetchLatestRelease: %v", err)
	}
	if info.Version != "0.6.77" {
		t.Fatalf("version = %q, want 0.6.77", info.Version)
	}
	a := info.preferredUpdateAsset()
	if a == nil || !strings.Contains(a.URL, "/releases/download/v0.6.77/") || !strings.HasSuffix(a.Name, ".dmg") {
		t.Fatalf("fallback asset = %+v", a)
	}
}

func TestFetchLatestReleaseReportsFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusInternalServerError)
	}))
	defer srv.Close()
	oldList, oldAPI, oldPage := updateListAPIURL, updateAPIURL, updatePageURL
	updateListAPIURL, updateAPIURL, updatePageURL = srv.URL+"/releases", srv.URL+"/latest", srv.URL+"/page"
	defer func() { updateListAPIURL, updateAPIURL, updatePageURL = oldList, oldAPI, oldPage }()
	if _, err := fetchLatestRelease(); err == nil {
		t.Fatal("expected an error, got nil")
	}
}

func fakeDMG(t *testing.T, payload []byte) (string, *updateAsset) {
	t.Helper()
	data := make([]byte, 600)
	copy(data, payload)
	copy(data[len(data)-512:], "koly")
	path := filepath.Join(t.TempDir(), "DeepMac-test.dmg")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	return path, &updateAsset{Name: "DeepMac-test.dmg", Size: int64(len(data)), Digest: "sha256:" + hex.EncodeToString(sum[:])}
}

func TestVerifyUpdatePackage(t *testing.T) {
	path, asset := fakeDMG(t, []byte("payload"))
	if err := verifyUpdatePackage(path, asset); err != nil {
		t.Fatalf("valid package rejected: %v", err)
	}
	bad := *asset
	bad.Size++
	if err := verifyUpdatePackage(path, &bad); err == nil {
		t.Fatal("size mismatch should fail")
	}
	bad = *asset
	bad.Digest = "sha256:" + strings.Repeat("0", 64)
	if err := verifyUpdatePackage(path, &bad); err == nil {
		t.Fatal("digest mismatch should fail")
	}
	broken := filepath.Join(t.TempDir(), "broken.dmg")
	if err := os.WriteFile(broken, make([]byte, 600), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := verifyUpdatePackage(broken, asset); err == nil {
		t.Fatal("missing koly trailer should fail")
	}
}

func TestDownloadUpdatePackageSkipsBrokenMirror(t *testing.T) {
	path, asset := fakeDMG(t, []byte("payload"))
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/bad/") {
			// A mirror serving an HTML error page with 200 OK must be rejected.
			_, _ = w.Write([]byte(strings.Repeat("<html>error</html>", 80)))
			return
		}
		_, _ = w.Write(data)
	}))
	defer srv.Close()
	oldPrefixes := updateCDNPrefixes
	updateCDNPrefixes = []string{srv.URL + "/bad/", srv.URL + "/good/"}
	defer func() { updateCDNPrefixes = oldPrefixes }()

	target := "https://example.test/DeepMac-test.dmg"
	asset.URL = target
	dir := t.TempDir()
	out, err := downloadUpdatePackage(&updateInfo{Version: "9.9.9"}, asset, dir, nil)
	if err != nil {
		t.Fatalf("downloadUpdatePackage: %v", err)
	}
	if filepath.Base(out) != "DeepMac-test.dmg" {
		t.Fatalf("unexpected output %q", out)
	}
}
