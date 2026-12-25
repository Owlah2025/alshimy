package httpapi

import (
	"cmp"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Owlah2025/alshimy/backend/internal/content"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/media"
	"github.com/Owlah2025/alshimy/backend/internal/problem"
)

const mediaRequestBodyLimit int64 = 64 * 1024

type mediaHandlers struct {
	service   *media.Service
	publicURL func(key string) string
	// content is nil only in a router without the content admin.
	content *content.Service
}

// uploadIntentBody opens an upload. A film names the lesson it belongs to; the
// other kinds are attached when their form is saved. The size and type are the
// browser's claim: the stored bytes are checked against them before the file is
// usable.
type uploadIntentBody struct {
	ClientRequestID string          `json:"client_request_id" binding:"omitempty,uuid"`
	Kind            media.AssetKind `json:"kind" binding:"required,oneof=AUDIO DOCUMENT IMAGE VIDEO VOICE"`
	ItemID          string          `json:"item_id" binding:"omitempty,uuid"`
	Filename        string          `json:"filename" binding:"required,max=255"`
	ContentType     string          `json:"content_type" binding:"required"`
	Size            int64           `json:"size" binding:"required,gt=0"`
}

type mediaUploadBody struct {
	OwnerKind      string          `json:"owner_kind"`
	OwnerID        string          `json:"owner_id"`
	LogicalAssetID string          `json:"logical_asset_id"`
	Kind           media.AssetKind `json:"kind" binding:"required"`
	ContentType    string          `json:"content_type" binding:"required"`
	SizeBytes      int64           `json:"size_bytes" binding:"required,gt=0"`
}

type mediaCompletionBody struct {
	ProviderEventID      string `json:"provider_event_id" binding:"required"`
	StorageObjectKey     string `json:"storage_object_key" binding:"required"`
	StorageObjectVersion string `json:"storage_object_version" binding:"required"`
	ContentType          string `json:"content_type" binding:"required"`
	SizeBytes            int64  `json:"size_bytes" binding:"required,gt=0"`
	SHA256Hex            string `json:"sha256_hex" binding:"required"`
}

type mediaOutOfBandScanBody struct {
	StorageObjectVersion string `json:"storage_object_version" binding:"required"`
	Method               string `json:"method" binding:"required"`
	Provider             string `json:"provider" binding:"required"`
	Reference            string `json:"reference" binding:"required"`
}

// mountUploadRoutes mounts the file pipeline under /api/v1/admin/uploads
// (contracts/http-api.md). An upload is always resumable: the browser sends the
// file to storage in parts, so an interrupted one continues from the parts that
// arrived and an abandoned one is removed by the multipart cleanup (FR-011,
// FR-015). A small file is one part.
func mountUploadRoutes(admin *gin.RouterGroup, foundation *MediaFoundation, lessons *ContentFoundation, boundary adminBoundary) {
	h := &mediaHandlers{service: foundation.service, publicURL: foundation.publicURL}
	if lessons != nil {
		h.content = lessons.service
	}

	uploads := boundary.group(admin, "/uploads", identity.CapContentManagement)
	uploads.Use(seenByCaller())
	uploads.POST("", strictJSONMiddleware(func() any { return &uploadIntentBody{} }, mediaRequestBodyLimit), h.beginUpload)
	uploads.GET("/multipart/requests/:requestID", h.getMultipartRequest)
	uploads.GET("/:id", h.status)
	uploads.GET("/:id/multipart", h.getMultipartUpload)
	uploads.GET("/:id/multipart/verification", h.getMultipartVerification)
	uploads.POST("/:id/multipart/parts/:partNumber", h.presignUploadPart)
	uploads.POST("/:id/multipart/completions", strictJSONMiddleware(func() any { return &mediaMultipartCompletionBody{} }, mediaRequestBodyLimit), h.completeMultipartUpload)
	uploads.DELETE("/:id/multipart", h.abortMultipartUpload)

	// Re-running processing, and the two procedures of a deployment without
	// ordinary upload, also need ADMIN_OPERATIONS, as in 001.
	operations := uploads.Group("", requireCapability(boundary.principals, boundary.logger, identity.CapAdminOperations))
	operations.POST("/:id/retry", h.retry)
	operations.POST("/:id/out-of-band-scan-evidence", strictJSONMiddleware(func() any { return &mediaOutOfBandScanBody{} }, mediaRequestBodyLimit), h.recordOutOfBandScanEvidence)
	operations.POST("/catalogue-loads", strictJSONMiddleware(func() any { return &mediaUploadBody{} }, mediaRequestBodyLimit), h.beginCatalogueLoad)
	operations.POST("/catalogue-loads/:id/completions", strictJSONMiddleware(func() any { return &mediaCompletionBody{} }, mediaRequestBodyLimit), h.completeCatalogueLoad)
}

// beginUpload opens an upload, or returns the one already opened under the same
// client_request_id with the parts storage holds, so a closed tab can resume.
func (h *mediaHandlers) beginUpload(c *gin.Context) {
	body := c.MustGet(strictJSONBodyContextKey).(*uploadIntentBody)
	if body.ClientRequestID == "" {
		body.ClientRequestID = uuid.NewString()
	}
	request := media.UploadRequest{
		ClientRequestID: body.ClientRequestID, OwnerAccountID: c.GetString(ctxUserIDKey),
		Kind: body.Kind, ContentType: body.ContentType, SizeBytes: body.Size, Filename: body.Filename,
	}
	switch film := body.Kind == media.KindVideo; {
	case film && body.ItemID == "":
		writeContentProblem(c, &content.FieldError{Field: "item_id", Code: content.CodeRequired})
		return
	case film:
		h.beginFilm(c, body.ItemID, request)
		return
	case body.ItemID != "":
		writeContentProblem(c, &content.FieldError{Field: "item_id", Code: content.CodeInvalid})
		return
	}
	ticket, err := h.service.BeginMultipartUpload(c.Request.Context(), request)
	if err != nil {
		writeMediaProblem(c, err)
		return
	}
	c.JSON(http.StatusCreated, ticket)
}

// beginFilm opens the upload of a film for its lesson (005).
func (h *mediaHandlers) beginFilm(c *gin.Context, itemID string, request media.UploadRequest) {
	if h.content == nil {
		writeProblem(c, problem.DependencyUnavailable())
		return
	}
	request, err := h.content.ForLesson(c.Request.Context(), contentActor(c), itemID, request)
	if err != nil {
		writeContentProblem(c, err)
		return
	}
	ticket, err := h.service.BeginMultipartUpload(c.Request.Context(), request)
	var field *content.FieldError
	switch {
	case errors.As(err, &field):
		writeContentProblem(c, err)
	case err != nil:
		writeMediaProblem(c, err)
	default:
		c.JSON(http.StatusCreated, ticket)
	}
}

func (h *mediaHandlers) beginCatalogueLoad(c *gin.Context) {
	body := c.MustGet(strictJSONBodyContextKey).(*mediaUploadBody)
	ticket, err := h.service.BeginCatalogueLoad(c.Request.Context(), media.CatalogueLoadRequest{
		AdminAccountID: c.GetString(ctxUserIDKey), OwnerKind: body.OwnerKind, OwnerID: body.OwnerID,
		LogicalAssetID: body.LogicalAssetID, Kind: body.Kind, ContentType: body.ContentType, SizeBytes: body.SizeBytes,
	})
	if err != nil {
		writeMediaProblem(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusCreated, gin.H{"asset_version_id": ticket.AssetVersionID, "upload_url": ticket.UploadURL, "storage_object_key": ticket.StorageObjectKey, "expires_at": ticket.ExpiresAt})
}

func (h *mediaHandlers) completeCatalogueLoad(c *gin.Context) {
	body := c.MustGet(strictJSONBodyContextKey).(*mediaCompletionBody)
	result, err := h.service.CompleteCatalogueLoad(c.Request.Context(), media.CatalogueCompletionRequest{
		AdminAccountID: c.GetString(ctxUserIDKey), AssetVersionID: c.Param("id"), ProviderEventID: body.ProviderEventID,
		StorageObjectKey: body.StorageObjectKey, StorageObjectVersion: body.StorageObjectVersion,
		ContentType: body.ContentType, SizeBytes: body.SizeBytes, SHA256Hex: body.SHA256Hex,
	})
	if err != nil {
		writeMediaProblem(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"asset_version_id": result.AssetVersionID, "state": result.State, "duplicate": result.Duplicate})
}

func (h *mediaHandlers) recordOutOfBandScanEvidence(c *gin.Context) {
	body := c.MustGet(strictJSONBodyContextKey).(*mediaOutOfBandScanBody)
	if err := h.service.RecordOutOfBandScanEvidence(c.Request.Context(), media.OutOfBandScanEvidence{
		AdminAccountID: c.GetString(ctxUserIDKey), AssetVersionID: c.Param("id"), StorageObjectVersion: body.StorageObjectVersion,
		Method: body.Method, Provider: body.Provider, Reference: body.Reference,
	}); err != nil {
		writeMediaProblem(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *mediaHandlers) status(c *gin.Context) {
	principal, ok := principalFrom(c)
	if !ok {
		writeProblem(c, problem.NotAuthorized())
		return
	}
	status, err := h.service.GetStatus(c.Request.Context(), c.Param("id"), media.Viewer{AccountID: principal.AccountID, Role: string(principal.Role)})
	if err != nil {
		writeMediaProblem(c, err)
		return
	}
	// Processing progress rides the status route the authoring client already
	// polls rather than a second endpoint. The three fields are reported
	// exactly as persisted — null when no attempt has measured anything — so a
	// client can distinguish "no observation yet" from "0% done".
	upload, failure, retryable := status.Upload()
	response := gin.H{
		"status":                      upload,
		"error":                       nil,
		"retryable":                   retryable,
		"filename":                    status.Filename,
		"content_type":                status.ContentType,
		"duration_sec":                status.DurationSec,
		"public_url":                  nil,
		"asset_version_id":            status.AssetVersionID,
		"logical_asset_id":            status.LogicalAssetID,
		"kind":                        status.Kind,
		"state":                       status.State,
		"size_bytes":                  status.SizeBytes,
		"trusted_duration_ms":         status.TrustedDurationMS,
		"created_at":                  status.CreatedAt,
		"deliverable":                 status.Deliverable(),
		"processing_stage":            status.ProcessingStage,
		"processing_progress_percent": status.ProcessingProgressPercent,
		"processing_updated_at":       status.ProcessingUpdatedAt,
		"failure_category":            status.FailureCategory,
	}
	if failure != "" {
		response["error"] = failure
	}
	// The address is unguessable and shown only here until the lesson, item or
	// series that holds the file is published (FR-014).
	if address := h.publicURL(status.PublicKey); address != "" && status.Kind != media.KindVideo {
		response["public_url"] = address
	}
	// A film also has its *upload*, in the words of its lesson, while the lesson
	// waits for it. Its address is told by the lesson and not here (005).
	if status.Kind == media.KindVideo && h.content != nil {
		film, err := h.content.VideoUploadOf(c.Request.Context(), status.AssetVersionID)
		if err != nil {
			writeContentProblem(c, err)
			return
		}
		response["upload"] = film
	}
	c.JSON(http.StatusOK, response)
}

func (h *mediaHandlers) retry(c *gin.Context) {
	if err := h.service.Retry(c.Request.Context(), media.RetryRequest{
		AssetVersionID: c.Param("id"), AdminAccountID: c.GetString(ctxUserIDKey), ActorDescriptor: c.GetString(ctxUserIDKey),
	}); err != nil {
		writeMediaProblem(c, err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"asset_version_id": c.Param("id"), "status": media.UploadProcessing})
}

func requireRole(role identity.Role) gin.HandlerFunc {
	return func(c *gin.Context) {
		principal, ok := principalFrom(c)
		if !ok || principal.Role != role {
			writeProblem(c, problem.NotAuthorized())
			return
		}
		c.Next()
	}
}

func writeMediaProblem(c *gin.Context, err error) {
	switch {
	case errors.Is(err, media.ErrNotFound):
		writeProblem(c, problem.NotFound())
	case errors.Is(err, media.ErrFileTooLarge):
		writeProblem(c, problem.ValidationFailed().WithViolations(problem.Violation{
			Code: "FILE_TOO_LARGE", Detail: "The file is larger than the limit for its kind.",
			Location: problem.LocationBody, Pointer: "#/size",
		}))
	case errors.Is(err, media.ErrFileTypeNotAllowed):
		writeProblem(c, problem.ValidationFailed().WithViolations(problem.Violation{
			Code: "FILE_TYPE_NOT_ALLOWED", Detail: "This kind does not accept files of this type.",
			Location: problem.LocationBody, Pointer: "#/content_type",
		}))
	case errors.Is(err, media.ErrValidation):
		writeProblem(c, mediaValidationProblem(err))
	case errors.Is(err, media.ErrUnavailable):
		writeProblem(c, problem.DependencyUnavailable())
	case errors.Is(err, media.ErrConcurrentModification):
		writeProblem(c, problem.StateConflict())
	case errors.Is(err, media.ErrNotAuthorized):
		writeProblem(c, problem.NotAuthorized())
	case errors.Is(err, media.ErrConflict):
		writeProblem(c, problem.UnsupportedStateTransition())
	default:
		writeProblem(c, problem.Internal(""))
	}
}

func mediaValidationProblem(err error) problem.Problem {
	var mismatch *media.ContentTypeMismatchError
	if !errors.As(err, &mismatch) {
		return problem.ValidationFailed()
	}

	detail := "The selected file does not match the required format. Choose a valid file."
	code := "VIDEO_CONTENT_TYPE_MISMATCH"
	if strings.EqualFold(mismatch.DeclaredContentType, "video/mp4") {
		code = "CONTENT_TYPE_MISMATCH"
		detail = "The selected file does not match the required MP4 format. Choose a valid MP4 video."
	}
	return problem.ValidationFailed().WithViolations(problem.Violation{
		Code:      code,
		Detail:    detail,
		Location:  problem.LocationBody,
		Pointer:   "/content_type",
		Parameter: "content_type",
	})
}

type mediaMultipartCompletionBody struct {
	UploadID             string                        `json:"upload_id"`
	ProviderEventID      string                        `json:"provider_event_id"`
	StorageObjectKey     string                        `json:"storage_object_key"`
	StorageObjectVersion string                        `json:"storage_object_version"`
	ContentType          string                        `json:"content_type"`
	SizeBytes            int64                         `json:"size_bytes"`
	SHA256Hex            string                        `json:"sha256_hex"`
	Parts                []mediaMultipartCompletedPart `json:"parts"`
}

type mediaMultipartCompletedPart struct {
	PartNumber int32  `json:"part_number"`
	ETag       string `json:"etag"`
}

func (h *mediaHandlers) presignUploadPart(c *gin.Context) {
	partStr := c.Param("partNumber")
	partNumber, err := strconv.ParseInt(partStr, 10, 32)
	if err != nil || partNumber < 1 || partNumber > 10000 {
		writeProblem(c, problem.ValidationFailed())
		return
	}

	url, err := h.service.PresignUploadPart(c.Request.Context(), media.MultipartSessionRequest{OwnerAccountID: c.GetString(ctxUserIDKey), AssetVersionID: c.Param("id")}, int32(partNumber))
	if err != nil {
		writeMediaProblem(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"url": url})
}

func (h *mediaHandlers) completeMultipartUpload(c *gin.Context) {
	body := c.MustGet(strictJSONBodyContextKey).(*mediaMultipartCompletionBody)
	parts := make([]media.MultipartCompletedPart, len(body.Parts))
	for i, p := range body.Parts {
		parts[i] = media.MultipartCompletedPart{
			PartNumber: p.PartNumber,
			ETag:       p.ETag,
		}
	}
	result, err := h.service.CompleteMultipartUpload(c.Request.Context(), media.CompleteMultipartRequest{
		OwnerAccountID:   c.GetString(ctxUserIDKey),
		AssetVersionID:   c.Param("id"),
		ProviderEventID:  body.ProviderEventID,
		StorageObjectKey: body.StorageObjectKey,
		ContentType:      body.ContentType,
		SizeBytes:        body.SizeBytes,
		SHA256Hex:        body.SHA256Hex,
		UploadID:         body.UploadID,
		Parts:            parts,
	})
	if err != nil {
		writeMediaProblem(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"asset_version_id":       result.AssetVersionID,
		"state":                  result.State,
		"duplicate":              result.Duplicate,
		"storage_object_version": result.StorageObjectVersion,
	})
}
func (h *mediaHandlers) abortMultipartUpload(c *gin.Context) {
	// A lesson that waits for a film would wait for nothing: a film is taken away
	// from its lesson, with its own route (005).
	if h.content != nil {
		if film, err := h.content.VideoUploadOf(c.Request.Context(), c.Param("id")); err != nil || film != nil {
			writeContentProblem(c, cmp.Or(err, content.ErrEditConflict))
			return
		}
	}
	if err := h.service.AbortMultipartUpload(c.Request.Context(), media.MultipartSessionRequest{OwnerAccountID: c.GetString(ctxUserIDKey), AssetVersionID: c.Param("id")}); err != nil {
		writeMediaProblem(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "aborted"})
}

func (h *mediaHandlers) getMultipartUpload(c *gin.Context) {
	ticket, err := h.service.GetMultipartUpload(c.Request.Context(), media.MultipartSessionRequest{OwnerAccountID: c.GetString(ctxUserIDKey), AssetVersionID: c.Param("id")})
	if err != nil {
		writeMediaProblem(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, ticket)
}

func (h *mediaHandlers) getMultipartRequest(c *gin.Context) {
	ticket, err := h.service.MultipartRequestSession(c.Request.Context(), c.GetString(ctxUserIDKey), c.Param("requestID"))
	if err != nil {
		writeMediaProblem(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, ticket)
}

func (h *mediaHandlers) getMultipartVerification(c *gin.Context) {
	result, err := h.service.GetMultipartCompletion(c.Request.Context(), media.MultipartSessionRequest{OwnerAccountID: c.GetString(ctxUserIDKey), AssetVersionID: c.Param("id")})
	if err != nil {
		writeMediaProblem(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"asset_version_id": result.AssetVersionID, "state": result.State, "duplicate": result.Duplicate, "storage_object_version": result.StorageObjectVersion})
}
