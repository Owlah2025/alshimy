//go:build integration

package media

import (
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestMultipartCreationResponseLossAndConcurrentRetryReuseOneIntent(t *testing.T) {
	f, store, completion := newMultipartFixture(t)
	req := UploadRequest{ClientRequestID: uuid.NewString(), OwnerAccountID: f.uploaderID, OwnerKind: "series", OwnerID: f.ownerID, Kind: KindVideo, ContentType: completion.ContentType, SizeBytes: completion.SizeBytes}
	store.failCreate = true
	if _, err := f.service.BeginMultipartUpload(f.ctx, req); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	tickets := make(chan MultipartUploadTicket, 2)
	failures := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { ticket, err := f.service.BeginMultipartUpload(f.ctx, req); tickets <- ticket; failures <- err }()
	}
	first, second := <-tickets, <-tickets
	for i := 0; i < 2; i++ {
		if err := <-failures; err != nil {
			t.Fatal(err)
		}
	}
	if first.AssetVersionID == "" || first.AssetVersionID != second.AssetVersionID || first.UploadID != second.UploadID || store.creates != 2 {
		t.Fatalf("tickets=%+v %+v creates=%d", first, second, store.creates)
	}
	var versions int
	if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM media_asset_versions`).Scan(&versions); err != nil {
		t.Fatal(err)
	}
	if versions != 2 {
		t.Fatalf("versions=%d; want baseline plus one new intent", versions)
	}
	req.SizeBytes++
	if _, err := f.service.BeginMultipartUpload(f.ctx, req); !errors.Is(err, ErrConflict) {
		t.Fatalf("changed metadata=%v", err)
	}
	req.SizeBytes--
	req.OwnerAccountID = f.adminID
	if _, err := f.service.BeginMultipartUpload(f.ctx, req); !errors.Is(err, ErrNotAuthorized) {
		t.Fatalf("foreign nonce=%v", err)
	}
}

// The per-lesson aggregate quota was an inherited rule and is gone (spec 002,
// T006). A multipart upload is bounded by its kind's per-file cap, and a
// cancelled one reaches the provider.
func TestMultipartPerFileCapAndCancellation(t *testing.T) {
	f, store, _ := newMultipartFixture(t)
	f.service.limits.documentMax = 8
	req := UploadRequest{ClientRequestID: uuid.NewString(), OwnerAccountID: f.uploaderID, OwnerKind: "lesson", OwnerID: uuid.NewString(), Kind: KindDocument, ContentType: "application/pdf", SizeBytes: 9}
	if _, err := f.service.BeginMultipartUpload(f.ctx, req); !errors.Is(err, ErrValidation) {
		t.Fatalf("an oversized document = %v, want a validation refusal", err)
	}
	req.ClientRequestID = uuid.NewString()
	req.SizeBytes = 8
	first, err := f.service.BeginMultipartUpload(f.ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.service.AbortMultipartUpload(f.ctx, MultipartSessionRequest{f.uploaderID, first.AssetVersionID}); err != nil {
		t.Fatal(err)
	}
	if store.aborts != 1 {
		t.Fatal("cancellation did not reach provider")
	}
}
