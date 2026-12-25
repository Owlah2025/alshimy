package media

import "testing"

// The trusted-upload allowlist is deliberately narrow. Anything outside it must
// fail closed rather than take the no-malware-scan path.
func TestTrustedProfileAdmitsOnlyTheApprovedLessonMediaTypes(t *testing.T) {
	admitted := []struct {
		kind        AssetKind
		contentType string
	}{
		{KindVideo, "video/mp4"},
		{KindVideo, "VIDEO/MP4"},
		{KindAudio, "audio/mpeg"},
		{KindAudio, "Audio/MPEG"},
		{KindDocument, "application/pdf"},
		{KindImage, "image/jpeg"},
		{KindImage, "image/png"},
		{KindImage, "image/webp"},
	}
	for _, tc := range admitted {
		if !TrustedProfileAdmits(tc.kind, tc.contentType) {
			t.Errorf("TrustedProfileAdmits(%q, %q) = false, want true", tc.kind, tc.contentType)
		}
	}

	refused := []struct {
		name        string
		kind        AssetKind
		contentType string
	}{
		{"quicktime video", KindVideo, "video/quicktime"},
		{"pdf declared as video", KindVideo, "application/pdf"},
		{"wav audio", KindAudio, "audio/wav"},
		{"mp4 audio", KindAudio, "audio/mp4"},
		{"image as document", KindDocument, "image/png"},
		{"word document", KindDocument, "application/vnd.openxmlformats-officedocument.wordprocessingml.document"},
		{"archive document", KindDocument, "application/zip"},
		{"svg image", KindImage, "image/svg+xml"},
		{"gif image", KindImage, "image/gif"},
		{"thumbnail", AssetKind("THUMBNAIL"), "image/png"},
		{"unknown kind", AssetKind("OTHER"), "application/pdf"},
		{"retired resource kind", AssetKind("RESOURCE"), "application/pdf"},
		{"empty type", KindDocument, ""},
	}
	for _, tc := range refused {
		t.Run(tc.name, func(t *testing.T) {
			if TrustedProfileAdmits(tc.kind, tc.contentType) {
				t.Fatalf("TrustedProfileAdmits(%q, %q) = true, want false", tc.kind, tc.contentType)
			}
		})
	}
}

// A trusted video still owes the FFmpeg evidence and must go through
// PROCESSING. A trusted audio file, PDF or image goes through the publish step
// instead (publish.go), never through transcoding.
func TestTrustedValidationRequiresProcessingForEveryVideoKind(t *testing.T) {
	if !trustedRequiresProcessing(KindVideo) {
		t.Fatal("a trusted video skipped processing")
	}
	for _, kind := range []AssetKind{KindAudio, KindDocument, KindImage} {
		if trustedRequiresProcessing(kind) {
			t.Fatalf("a trusted %s was sent to video processing", kind)
		}
	}
}

// BR-C6: only audio, documents and images are served from the public bucket.
func TestPublicKinds(t *testing.T) {
	for kind, want := range map[AssetKind]bool{
		KindVideo: false, AssetKind("THUMBNAIL"): false, KindAudio: true, KindDocument: true, KindImage: true,
	} {
		if kind.Public() != want {
			t.Errorf("%s.Public() = %v, want %v", kind, kind.Public(), want)
		}
		if got := visibilityForKind(kind); (got == "PUBLIC") != want {
			t.Errorf("visibilityForKind(%s) = %s", kind, got)
		}
	}
}

// One canonical trusted-upload profile identifier, written by this package and required
// by migration 0020's provenance check. The literal is pinned on both sides so
// renaming the Go constant cannot silently stop the database from recognising
// the evidence this package writes.
func TestTrustedValidationProfileIdentifierIsCanonical(t *testing.T) {
	if TrustedValidationProfile != "TRUSTED-ADMIN-UPLOAD-V1" {
		t.Fatalf("TrustedValidationProfile = %q; migration 0020 requires %q",
			TrustedValidationProfile, "TRUSTED-ADMIN-UPLOAD-V1")
	}
}

func TestOperatingModeValidatesTheThreeAuthorizedModes(t *testing.T) {
	for _, mode := range []OperatingMode{
		OperatingModeScanner, OperatingModeAdminCatalogue, OperatingModeTrustedUpload,
	} {
		if !mode.Valid() {
			t.Errorf("%q is not valid", mode)
		}
	}
	for _, mode := range []OperatingMode{"", "BYPASS", "trusted_upload", "TRUSTED"} {
		if mode.Valid() {
			t.Errorf("%q was accepted as an operating mode", mode)
		}
	}
}
