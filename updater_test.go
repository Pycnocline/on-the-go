package main

import "testing"

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		a    string
		b    string
		want int
	}{
		{"v1.2.0", "1.1.9", 1},
		{"1.2.0", "v1.2.0", 0},
		{"1.2.0", "1.3.0", -1},
	}

	for _, tt := range tests {
		got := compareVersions(tt.a, tt.b)
		if got < 0 {
			got = -1
		} else if got > 0 {
			got = 1
		}
		if got != tt.want {
			t.Fatalf("compareVersions(%q, %q) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestReleaseAssetName(t *testing.T) {
	got := releaseAssetName("0.1.1", "linux", "amd64")
	if got != "on-the-go-v0.1.1-linux-amd64" {
		t.Fatalf("releaseAssetName() = %q", got)
	}

	got = releaseAssetName("v0.1.1", "linux", "amd64")
	if got != "on-the-go-v0.1.1-linux-amd64" {
		t.Fatalf("releaseAssetName() = %q", got)
	}
}

func TestSelectReleaseAssetFor(t *testing.T) {
	assets := []githubAsset{
		{Name: "on-the-go-linux-amd64.sha256"},
		{Name: "on-the-go-windows-amd64.exe"},
		{Name: "on-the-go-linux-amd64", BrowserDownloadURL: "https://example.test/linux"},
	}
	asset, ok := selectReleaseAssetFor(assets, "v0.0.1", "linux", "amd64")
	if !ok {
		t.Fatal("expected a matching linux asset")
	}
	if asset.BrowserDownloadURL != "https://example.test/linux" {
		t.Fatalf("selected %q", asset.Name)
	}
}

func TestSelectReleaseAssetForPrefersCanonicalVersionedName(t *testing.T) {
	assets := []githubAsset{
		{Name: "on-the-go-linux-amd64", BrowserDownloadURL: "https://example.test/generic"},
		{Name: "on-the-go-0.1.1-linux-amd64", BrowserDownloadURL: "https://example.test/legacy-versioned"},
		{Name: "on-the-go-v0.1.1-linux-amd64", BrowserDownloadURL: "https://example.test/canonical"},
	}
	asset, ok := selectReleaseAssetFor(assets, "v0.1.1", "linux", "amd64")
	if !ok {
		t.Fatal("expected a matching linux asset")
	}
	if asset.BrowserDownloadURL != "https://example.test/canonical" {
		t.Fatalf("selected %q", asset.Name)
	}
}
