package model

import "testing"

func TestLegacyJSONScanners(t *testing.T) {
	// ProxiedMap with null value and double-encoded JSON string
	var p ProxiedMap
	if err := p.Scan([]byte(`{"480p":"images/a_480p.webp","720p":null}`)); err != nil {
		t.Fatalf("ProxiedMap scan failed: %v", err)
	}
	if p["480p"] != "images/a_480p.webp" || len(p) != 1 {
		t.Fatalf("unexpected ProxiedMap: %+v", p)
	}

	var p2 ProxiedMap
	if err := p2.Scan(`"{\"1080p\":\"images/b_1080p.webp\"}"`); err != nil {
		t.Fatalf("double-encoded ProxiedMap scan failed: %v", err)
	}
	if p2["1080p"] != "images/b_1080p.webp" {
		t.Fatalf("unexpected double-encoded ProxiedMap: %+v", p2)
	}

	// JSONObject (Exif) with mixed numeric & string values and double encoding
	var ex JSONObject
	if err := ex.Scan(`"{\"iso\":100,\"fNumber\":2.8,\"manufacturer\":\"Apple\"}"`); err != nil {
		t.Fatalf("double-encoded JSONObject scan failed: %v", err)
	}
	if ex["manufacturer"] != "Apple" {
		t.Fatalf("unexpected JSONObject: %+v", ex)
	}

	// LivePhoto null & double-encoded
	var lp LivePhoto
	if err := lp.Scan(nil); err != nil {
		t.Fatalf("LivePhoto nil scan failed: %v", err)
	}
	if err := lp.Scan(`"{\"videoPath\":\"live-photos/1.mp4\",\"mime\":\"video/mp4\"}"`); err != nil {
		t.Fatalf("LivePhoto double-encoded scan failed: %v", err)
	}
	if lp.VideoPath != "live-photos/1.mp4" {
		t.Fatalf("unexpected LivePhoto: %+v", lp)
	}

	var hdr HDRInfo
	if err := hdr.Scan(nil); err != nil {
		t.Fatalf("HDRInfo nil scan failed: %v", err)
	}
	if err := hdr.Scan(`"{\"format\":\"ultrahdr\",\"headroom\":4.93}"`); err != nil {
		t.Fatalf("HDRInfo double-encoded scan failed: %v", err)
	}
	if hdr.Format != "ultrahdr" || hdr.Headroom != 4.93 {
		t.Fatalf("unexpected HDRInfo: %+v", hdr)
	}
}
