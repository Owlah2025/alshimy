package media

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/outbox"
	"github.com/Owlah2025/alshimy/backend/internal/storage"
)

type AssetKind string

// The kinds this site stores (spec 002, research R2). VIDEO and THUMBNAIL are
// kept for spec 005; AUDIO, DOCUMENT and IMAGE are the content admin's files.
const (
	KindVideo     AssetKind = "VIDEO"
	KindAudio     AssetKind = "AUDIO"
	KindDocument  AssetKind = "DOCUMENT"
	KindImage     AssetKind = "IMAGE"
	KindThumbnail AssetKind = "THUMBNAIL"
)

func (k AssetKind) Valid() bool {
	switch k {
	case KindVideo, KindAudio, KindDocument, KindImage, KindThumbnail:
		return true
	default:
		return false
	}
}

// Public reports whether a READY version of this kind is served from the
// public bucket (BR-C6): lesson audio, PDFs and series covers. Each is copied
// there only after its private copy passed validation (and a malware scan
// where a scanner is configured).
func (k AssetKind) Public() bool {
	return k == KindAudio || k == KindDocument || k == KindImage
}

// OperatingMode makes the deployment's media-safety posture explicit.
//
// Scanner mode keeps normal admin upload available but fail-closed behind
// malware scanning. Admin catalogue mode disables ordinary upload and accepts
// only an audited procedure with exact out-of-band scan evidence. Trusted
// upload mode is the bounded launch profile: an ACTIVE admin may upload only
// MP4 video, MP3 audio, PDF documents and JPEG, PNG or WebP covers, which
// progress on exact-version validation evidence instead of malware scanning.
// Trusted video still owes successful FFmpeg processing before READY.
// Everything outside that profile stays scanner-gated in every mode.
type OperatingMode string

const (
	OperatingModeScanner        OperatingMode = "SCANNER"
	OperatingModeAdminCatalogue OperatingMode = "ADMIN_CATALOGUE"
	OperatingModeTrustedUpload  OperatingMode = "TRUSTED_UPLOAD"
)

func (m OperatingMode) Valid() bool {
	return m == OperatingModeScanner ||
		m == OperatingModeAdminCatalogue ||
		m == OperatingModeTrustedUpload
}

var (
	ErrNotFound               = errors.New("media asset not found")
	ErrNotAuthorized          = errors.New("media asset not authorized")
	ErrValidation             = errors.New("media validation failed")
	ErrContentTypeMismatch    = errors.New("media content type mismatch")
	ErrConflict               = errors.New("media state conflict")
	ErrUnavailable            = errors.New("media dependency unavailable")
	ErrConcurrentModification = errors.New("media concurrent modification")
	ErrStorageUnavailable     = errors.New("media storage unavailable")
	ErrInvalidMedia           = errors.New("invalid media")
	ErrProcessTimeout         = errors.New("media processing timeout")
	ErrTranscodeFailed        = errors.New("media transcode failed")
	ErrRetryScheduled         = errors.New("media retry scheduled")
	ErrEnhancementNotEligible = errors.New("media enhancement retry is not eligible")
	ErrEnhancementActive      = errors.New("media enhancement retry is already active")
	// ErrAudioUnreadable means ffprobe could not read the stored file as MP3
	// audio with a duration. It is a permanent outcome for these bytes.
	ErrAudioUnreadable = fmt.Errorf("%w: audio unreadable", ErrInvalidMedia)

	// ErrFileTooLarge and ErrFileTypeNotAllowed say which rule refused an upload
	// intent, so the admin is told the reason (FR-011, FR-012, FR-013).
	ErrFileTooLarge       = fmt.Errorf("%w: upload size is outside the configured limit", ErrValidation)
	ErrFileTypeNotAllowed = fmt.Errorf("%w: content type is not allowed", ErrValidation)

	// ErrLeaseExpired is the refusal a worker receives when its work lease is no
	// longer valid according to *database* time. It wraps ErrConcurrentModification
	// because that is exactly what it is — the row now belongs to the recovery
	// pass or to a replacement attempt — so every existing caller that classifies
	// concurrent modification keeps behaving identically while the specific cause
	// stays legible in logs and tests.
	ErrLeaseExpired = fmt.Errorf("%w: media work lease expired", ErrConcurrentModification)
)

// ContentTypeMismatchError is returned only when the stored bytes are a
// recognized video container that contradicts the declared content type. The
// declared type is allowlisted by the upload intent and is safe for the HTTP
// layer to use when choosing a public violation message.
type ContentTypeMismatchError struct {
	DeclaredContentType string
	ActualContentType   string
}

func (e *ContentTypeMismatchError) Error() string {
	return fmt.Sprintf("%s: stored %s does not match declared %s", ErrContentTypeMismatch, e.ActualContentType, e.DeclaredContentType)
}

func (e *ContentTypeMismatchError) Unwrap() error { return ErrValidation }

func (e *ContentTypeMismatchError) Is(target error) bool {
	return target == ErrContentTypeMismatch
}

// ObjectStore is the narrow storage capability the media pipeline needs. The
// concrete S3/MinIO client implements it; tests can provide a contract fake.
type ObjectStore interface {
	PresignPutURL(context.Context, string, string, time.Duration) (string, error)
	HeadObjectVersion(context.Context, string, string) (sizeBytes int64, exists bool, err error)
	DownloadPrefixVersion(context.Context, string, string, int64) ([]byte, error)
	HashObjectVersion(context.Context, string, string) (string, error)
}

type multipartStore interface {
	CreateMultipartUpload(context.Context, string, string) (string, error)
	PresignUploadPartURL(context.Context, storage.MultipartPartUpload) (string, error)
	CompleteMultipartUpload(context.Context, string, string, []int32, []string) (string, error)
	AbortMultipartUpload(context.Context, string, string) error
	ListMultipartParts(context.Context, string, string) ([]storage.MultipartPart, error)
	MultipartObjectIdentity(context.Context, string) (string, error)
	DeleteMultipartObject(context.Context, string, string) error
	AbortMultipartKey(context.Context, string) error
	FindMultipartUpload(context.Context, string) (string, error)
}

// DeliveryStore is deliberately narrower than ObjectStore. Protected delivery
// can mint an expiry-bounded read URL only after the S4 evaluator allows the
// exact Asset Version; it cannot list, fetch, or make an object public.
type DeliveryStore interface {
	PresignGetURL(context.Context, string, time.Duration) (string, error)
	DownloadObject(context.Context, string) ([]byte, error)
}

type UploadRequest struct {
	ClientRequestID string
	OwnerAccountID  string
	// OwnerKind and OwnerID are the neutral reference to what the asset belongs
	// to (a lesson, a series, an answer). Both are set or both are empty; specs
	// 002 and 005 bind assets to their owners.
	OwnerKind      string
	OwnerID        string
	LogicalAssetID string
	Kind           AssetKind
	ContentType    string
	SizeBytes      int64
	// Filename is the file's name on the admin's device. It is shown back in the
	// editor and decides nothing: the type is proved from the stored bytes.
	Filename string
}

type UploadTicket struct {
	AssetVersionID string `json:"asset_version_id"`
	UploadURL      string `json:"upload_url"`
	// StorageObjectKey is the quarantine key this ticket authorizes, and the
	// exact key the completion callback must echo back. It is not a secret and
	// carries no signing material: the presigned upload URL already contains
	// it, and the server re-derives the intent from the Asset Version rather
	// than trusting the caller's copy.
	StorageObjectKey string    `json:"storage_object_key"`
	ExpiresAt        time.Time `json:"expires_at"`
}

type MultipartCompletedPart struct {
	PartNumber int32
	ETag       string
}

type CompleteMultipartRequest struct {
	OwnerAccountID   string
	AssetVersionID   string
	ProviderEventID  string
	StorageObjectKey string
	ContentType      string
	SizeBytes        int64
	SHA256Hex        string
	UploadID         string
	Parts            []MultipartCompletedPart
}

type CompleteUploadRequest struct {
	OwnerAccountID       string
	AssetVersionID       string
	ProviderEventID      string
	StorageObjectKey     string
	StorageObjectVersion string
	ContentType          string
	SizeBytes            int64
	SHA256Hex            string
}

type CompletionResult struct {
	AssetVersionID string
	State          AssetVersionState
	Duplicate      bool
}

type AssetStatus struct {
	AssetVersionID    string
	LogicalAssetID    string
	Kind              AssetKind
	State             AssetVersionState
	SizeBytes         int64
	TrustedDurationMS *int64
	CreatedAt         time.Time

	// The current processing attempt's own account of how far it has got.
	// All three are nil together: either an attempt has reported a measured
	// observation or none has, and a missing observation is reported as
	// missing rather than as zero.
	ProcessingStage           *ProcessingStage
	ProcessingProgressPercent *int
	ProcessingUpdatedAt       *time.Time
	FailureCategory           *string

	// What the content admin shows for a file (spec 002). Duration and the
	// public key exist only once the version is READY.
	Filename    string
	ContentType string
	DurationSec *int
	PublicKey   string

	// The upload intent's own account of an upload that has not reached
	// quarantine: its multipart status, the reason verification refused it, and
	// whether the intent ran out.
	multipartStatus   string
	verificationError string
	intentExpired     bool
}

func (s AssetStatus) Deliverable() bool { return s.State.Deliverable() }

type Viewer struct {
	AccountID string
	Role      string
}

type RetryRequest struct {
	AssetVersionID  string
	AdminAccountID  string
	ActorDescriptor string
}

type ScanWork struct {
	AssetVersionID string `json:"asset_version_id"`
	ScanWorkID     string `json:"scan_work_id"`
}

// EnhancementWork is intentionally only the immutable Asset Version identity.
// Claim, source validation, ladder derivation, and operation identity belong to
// worker execution rather than queue creation.
type EnhancementWork struct {
	AssetVersionID string `json:"asset_version_id"`
	// AutoRecoveryIntentID is the automatic recovery intent that asked for this
	// work, and is also the id of the outbox event that carries it.
	//
	// It is optional, and omitted entirely for manual work. That is what keeps
	// the already-deployed 3C-B payload shape valid: a task carrying only
	// asset_version_id decodes to an empty intent here and is manual by
	// definition, which is exactly what it is. Automatic work always carries it,
	// and the worker refuses an intent the authoritative scheduler row no longer
	// names rather than treating an unrecognised one as manual.
	AutoRecoveryIntentID string `json:"auto_recovery_intent_id,omitempty"`
}

type TranscodeWork struct {
	AssetVersionID string `json:"asset_version_id"`
	OperationID    string `json:"operation_id"`
}

type Rendition struct {
	Name             string
	StorageObjectKey string
	Width            int
	Height           int
	BitrateKbps      int
	DurationMS       int64
}

type TranscodeResult struct {
	OperationID        string
	OutputPrefix       string
	TrustedDurationMS  int64
	Renditions         []Rendition
	ExpectedRenditions []string
}

// EnhancementProbe is the execution-time source truth used to plan recovery.
type EnhancementProbe struct {
	ExpectedRenditions []string
	TrustedDurationMS  int64
}

// EnhancementProcessor is an optional extension of the normal processor. The
// full-processing interface remains unchanged; only a processor that can
// re-probe an exact source and encode a selected rung set may execute manual
// enhancement recovery.
type EnhancementProcessor interface {
	ProbeExpected(context.Context, ObjectVersion) (EnhancementProbe, error)
	TranscodeMissing(context.Context, ObjectVersion, []string, ProgressSink, VerifiedRenditionSink) (TranscodeResult, error)
}

// VerifiedRenditionSink receives fully verified progressive renditions as they
// complete storage upload and HEAD verification during transcoding. Calls are
// synchronous and block the next rendition encode until durable persistence is
// committed. Any error aborts the transcode pipeline.
type VerifiedRenditionSink interface {
	PersistVerifiedRendition(ctx context.Context, rendition Rendition) error
}

// ProgressiveProcessor is the processor capability that supports synchronous
// progressive rendition persistence as each rung finishes verification.
type ProgressiveProcessor interface {
	Processor
	TranscodeProgressive(ctx context.Context, object ObjectVersion, progress ProgressSink, renditions VerifiedRenditionSink) (TranscodeResult, error)
}

// Processor is the durable worker boundary for HLS processing. It returns
// trusted output metadata; clients never supply duration or rendition counts.
type Processor interface {
	Transcode(context.Context, ObjectVersion) (TranscodeResult, error)
}

type ServiceOptions struct {
	DB              *pgxpool.Pool
	Store           ObjectStore
	Outbox          *outbox.Writer
	Scanner         *ScannerAdapter
	UploadURLExpiry time.Duration
	MaxUploadBytes  int64
	OperatingMode   OperatingMode

	// AutoRecoveryStateAvailable reports that the database is at schema 45 or
	// later, so an accepted manual RetryEnhancements request can durably suppress
	// automatic scheduling in the same transaction as its outbox event.
	//
	// It is a capability gate, not a feature switch: the suppression is written
	// whenever the state exists, regardless of whether the automatic reconciler is
	// enabled, because a queued automatic task can outlive the flag being turned
	// off. Below schema 45 there is no scheduler state to suppress.
	AutoRecoveryStateAvailable bool

	// The per-kind file caps of spec 002 ([PROPOSAL] in the spec). Each is
	// optional and falls back to the Default* value in limits.go; composition
	// normally leaves them unset.
	AudioMaxBytes    int64
	DocumentMaxBytes int64
	ImageMaxBytes    int64

	Now func() time.Time
}

type CatalogueLoadRequest struct {
	AdminAccountID string
	OwnerKind      string
	OwnerID        string
	LogicalAssetID string
	Kind           AssetKind
	ContentType    string
	SizeBytes      int64
}

type CatalogueCompletionRequest struct {
	AdminAccountID       string
	AssetVersionID       string
	ProviderEventID      string
	StorageObjectKey     string
	StorageObjectVersion string
	ContentType          string
	SizeBytes            int64
	SHA256Hex            string
}

type OutOfBandScanEvidence struct {
	AdminAccountID       string
	AssetVersionID       string
	StorageObjectVersion string
	Method               string
	Provider             string
	Reference            string
}

const DefaultProcessingTimeout = 15 * time.Minute

const (
	DefaultWorkLeaseGrace = time.Minute
	MaxWorkAttempts       = 3
)
