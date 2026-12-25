package media

// The per-file upload caps of spec 002 (FR-011, FR-012, FR-013), working
// defaults marked [PROPOSAL] in the spec: MP3 audio 500 MB, PDF documents
// 50 MB, cover images 5 MB. A film may have 4 GB (spec 005, FR-001) and a recorded
// answer 30 MB (spec 006, FR-020), which the database repeats.
const (
	DefaultVideoMaxBytes    int64 = 4 * 1024 * 1024 * 1024
	DefaultAudioMaxBytes    int64 = 500 * 1024 * 1024
	DefaultDocumentMaxBytes int64 = 50 * 1024 * 1024
	DefaultImageMaxBytes    int64 = 5 * 1024 * 1024
	VoiceMaxBytes           int64 = 30 * 1024 * 1024
)

// uploadLimits is the resolved cap set for one Service.
type uploadLimits struct {
	uploadMax   int64
	videoMax    int64
	audioMax    int64
	documentMax int64
	imageMax    int64
}

func resolveUploadLimits(options ServiceOptions) uploadLimits {
	limits := uploadLimits{
		uploadMax:   options.MaxUploadBytes,
		videoMax:    options.VideoMaxBytes,
		audioMax:    options.AudioMaxBytes,
		documentMax: options.DocumentMaxBytes,
		imageMax:    options.ImageMaxBytes,
	}
	if limits.videoMax <= 0 {
		limits.videoMax = DefaultVideoMaxBytes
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
	case KindVideo:
		bucket = l.videoMax
	case KindAudio:
		bucket = l.audioMax
	case KindDocument:
		bucket = l.documentMax
	case KindImage:
		bucket = l.imageMax
	case KindVoice:
		bucket = VoiceMaxBytes
	}
	if bucket > l.uploadMax {
		return l.uploadMax
	}
	return bucket
}
