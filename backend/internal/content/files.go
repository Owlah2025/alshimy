package content

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/media"
)

type fileSet map[string]File

func (f fileSet) get(id *string) *File {
	if id == nil {
		return nil
	}
	file, ok := f[*id]
	if !ok {
		return nil
	}
	return &file
}

func (s *Service) files(ctx context.Context, db querier, ids ...*string) (fileSet, error) {
	wanted := []string{}
	for _, id := range ids {
		if id != nil {
			wanted = append(wanted, *id)
		}
	}
	set := fileSet{}
	if len(wanted) == 0 {
		return set, nil
	}
	files, err := collect(ctx, db, func(row pgx.CollectableRow) (File, error) {
		var f File
		var key *string
		err := row.Scan(&f.AssetID, &f.Filename, &f.ContentType, &f.SizeBytes, &f.DurationSec, &key)
		if key != nil {
			if address := s.publicURL(*key); address != "" {
				f.URL = &address
			}
		}
		return f, err
	}, `SELECT id::text, original_filename, content_type, size_bytes, duration_sec, public_key
		  FROM media_asset_versions WHERE id = ANY($1::uuid[])`, wanted)
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		set[f.AssetID] = f
	}
	return set, nil
}

type attached struct {
	id       *string
	duration *int
	changed  bool
}

// swapFile applies one file field of an edit: it attaches the new file and
// retires the one it replaces, or only retires on null. An unset field, or the
// file already there, changes nothing.
func (s *Service) swapFile(ctx context.Context, tx pgx.Tx, actor Actor, field string, current *string, wanted Optional[string],
	kind media.AssetKind, ownerKind, ownerID string,
) (attached, error) {
	if !wanted.Set || (wanted.Null && current == nil) || (!wanted.Null && current != nil && *current == wanted.Value) {
		return attached{id: current}, nil
	}
	result := attached{changed: true}
	if !wanted.Null {
		duration, err := media.AttachTx(ctx, tx, wanted.Value, kind, ownerKind, ownerID)
		if errors.Is(err, media.ErrNotAttachable) {
			return attached{}, &FieldError{field, CodeFileNotReady}
		}
		if err != nil {
			return attached{}, err
		}
		result.id, result.duration = &wanted.Value, duration
		if err := s.audit(ctx, tx, actor, "ASSET_ATTACHED", "MEDIA_ASSET_VERSION", wanted.Value, 0,
			map[string]any{"owner_kind": ownerKind, "owner_id": ownerID, "replaces": value(current)}); err != nil {
			return attached{}, err
		}
	}
	if current != nil {
		if err := media.RetireTx(ctx, tx, s.now(), *current); err != nil {
			return attached{}, err
		}
	}
	return result, nil
}

// SwapFile is swapFile for a record that another package keeps, and returns the
// file the record has now.
func (s *Service) SwapFile(ctx context.Context, tx pgx.Tx, actor Actor, field string, current *string, wanted Optional[string],
	kind media.AssetKind, ownerKind, ownerID string,
) (*string, error) {
	file, err := s.swapFile(ctx, tx, actor, field, current, wanted, kind, ownerKind, ownerID)
	return file.id, err
}

// Files are the files of a record that another package keeps, by their ids.
func (s *Service) Files(ctx context.Context, ids ...*string) (map[string]File, error) {
	return s.files(ctx, s.db, ids...)
}
