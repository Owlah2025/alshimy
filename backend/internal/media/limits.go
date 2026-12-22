package media

// The per-file upload caps of spec 002 (FR-011, FR-012, FR-013), working
// defaults marked [PROPOSAL] in the spec: MP3 audio 500 MB, PDF documents
// 50 MB, cover images 5 MB. Video keeps the deployment's configured
// MAX_UPLOAD_SIZE_BYTES cap, and a thumbnail keeps ThumbnailMaxBytes.
const (
	DefaultAudioMaxBytes    int64 = 500 * 1024 * 1024
	DefaultDocumentMaxBytes int64 = 50 * 1024 * 1024
	DefaultImageMaxBytes    int64 = 5 * 1024 * 1024
)

// uploadLimits is the resolved cap set for one Service.
type uploadLimits struct {
	uploadMax   int64
	audioMax    int64
	documentMax int64
	imageMax    int64
}

func resolveUploadLimits(options ServiceOptions) uploadLimits {
	limits := uploadLimits{
		uploadMax:   options.MaxUploadBytes,
		audioMax:    options.AudioMaxBytes,
		documentMax: options.DocumentMaxBytes,
		imageMax:    options.ImageMaxBytes,
	}
	if limits.audioMax <= 0 {
		limits.audioMax = DefaultAudioMaxBytes
	}
	if limits.documentMax <= 0 {
		limits.documentMax = DefaultDocumentMaxBytes
	}
	if limits.imageMax <= 0 {
		limits.imageMax = DefaultImageMaxBytes
	}
	return limits
}

// perFile is the effective per-file bound for one kind. It never exceeds the
// deployment's configured ceiling: a kind cap tightens the limit, it cannot
// raise it above what the deployment allows.
func (l uploadLimits) perFile(kind AssetKind) int64 {
	bucket := l.uploadMax
	switch kind {
	case KindThumbnail:
		bucket = ThumbnailMaxBytes
	case KindAudio:
		bucket = l.audioMax
	case KindDocument:
		bucket = l.documentMax
	case KindImage:
		bucket = l.imageMax
	}
	if bucket > l.uploadMax {
		return l.uploadMax
	}
	return bucket
}
