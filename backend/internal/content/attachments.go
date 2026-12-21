package content

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/media"
)

// Attachment is one PDF of a lesson or item, in the admin's order.
type Attachment struct {
	ID        string `json:"id"`
	ItemID    string `json:"item_id"`
	Title     string `json:"title"`
	SortOrder int    `json:"sort_order"`
	Version   int    `json:"version"`
	File      *File  `json:"file"`

	assetID string
}

type AttachmentInput struct {
	AssetID Optional[string] `json:"asset_id"`
	Title   Optional[string] `json:"title"`
}

const attachmentSQL = `SELECT id::text, item_id::text, asset_id::text, title, sort_order, version FROM item_attachments `

func scanAttachment(row pgx.CollectableRow) (Attachment, error) {
	var a Attachment
	err := row.Scan(&a.ID, &a.ItemID, &a.assetID, &a.Title, &a.SortOrder, &a.Version)
	return a, err
}

// lockOwner holds a live item while its attachments change.
func lockOwner(ctx context.Context, tx pgx.Tx, itemID string) error {
	if err := knownID(itemID); err != nil {
		return err
	}
	_, err := one(ctx, tx, pgx.RowTo[string], `SELECT id::text FROM items WHERE id = $1::uuid AND deleted_at IS NULL FOR UPDATE`, itemID)
	return err
}

func (s *Service) AddAttachment(ctx context.Context, actor Actor, itemID string, input AttachmentInput) (Item, error) {
	err := s.write(ctx, func(tx pgx.Tx) error {
		if err := lockOwner(ctx, tx, itemID); err != nil {
			return err
		}
		title, err := requiredText("title", input.Title.Value, maxTitle)
		if err != nil {
			return err
		}
		id := uuid.NewString()
		if _, err := media.AttachTx(ctx, tx, input.AssetID.Value, media.KindDocument, ownerItemAttachment, id); err != nil {
			if errors.Is(err, media.ErrNotAttachable) {
				return &FieldError{"asset_id", CodeFileNotReady}
			}
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO item_attachments (id, item_id, asset_id, title, sort_order)
			SELECT $1::uuid, $2::uuid, $3::uuid, $4, COALESCE(max(sort_order), 0) + 1 FROM item_attachments WHERE item_id = $2::uuid
		`, id, itemID, input.AssetID.Value, title); err != nil {
			return fmt.Errorf("adding attachment: %w", err)
		}
		return s.audit(ctx, tx, actor, "ATTACHMENT_CREATED", "ATTACHMENT", id, 1,
			map[string]any{"item_id": itemID, "asset_id": input.AssetID.Value, "title": title})
	})
	if err != nil {
		return Item{}, err
	}
	return s.GetItem(ctx, itemID)
}

func lockAttachment(ctx context.Context, tx pgx.Tx, id string, version int) (Attachment, error) {
	if err := knownID(id); err != nil {
		return Attachment{}, err
	}
	itemID, err := one(ctx, tx, pgx.RowTo[string], `SELECT item_id::text FROM item_attachments WHERE id = $1::uuid`, id)
	if err != nil {
		return Attachment{}, err
	}
	if err := lockOwner(ctx, tx, itemID); err != nil {
		return Attachment{}, err
	}
	attachment, err := one(ctx, tx, scanAttachment, attachmentSQL+`WHERE id = $1::uuid FOR UPDATE`, id)
	if err != nil {
		return Attachment{}, err
	}
	if attachment.Version != version {
		return Attachment{}, ErrEditConflict
	}
	return attachment, nil
}

func (s *Service) RenameAttachment(ctx context.Context, actor Actor, id string, version int, input AttachmentInput) (Item, error) {
	var itemID string
	err := s.write(ctx, func(tx pgx.Tx) error {
		if input.AssetID.Set {
			return &FieldError{"asset_id", CodeInvalid}
		}
		before, err := lockAttachment(ctx, tx, id, version)
		if err != nil {
			return err
		}
		itemID = before.ItemID
		title, err := requiredText("title", input.Title.Value, maxTitle)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE item_attachments SET title = $2, version = version + 1, updated_at = now() WHERE id = $1::uuid`, id, title); err != nil {
			return fmt.Errorf("renaming attachment: %w", err)
		}
		diff := changes{}
		diff.add("title", before.Title, title)
		return s.audit(ctx, tx, actor, "ATTACHMENT_UPDATED", "ATTACHMENT", id, version+1, map[string]any{"item_id": itemID, "changes": diff})
	})
	if err != nil {
		return Item{}, err
	}
	return s.GetItem(ctx, itemID)
}

func (s *Service) RemoveAttachment(ctx context.Context, actor Actor, id string, version int) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		attachment, err := lockAttachment(ctx, tx, id, version)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM item_attachments WHERE id = $1::uuid`, id); err != nil {
			return fmt.Errorf("removing attachment: %w", err)
		}
		if err := media.RetireTx(ctx, tx, s.now(), attachment.assetID); err != nil {
			return err
		}
		return s.audit(ctx, tx, actor, "ATTACHMENT_DELETED", "ATTACHMENT", id, version,
			map[string]any{"item_id": attachment.ItemID, "asset_id": attachment.assetID, "title": attachment.Title})
	})
}

func (s *Service) OrderAttachments(ctx context.Context, actor Actor, itemID string, ids []string) (Item, error) {
	err := s.write(ctx, func(tx pgx.Tx) error {
		if err := lockOwner(ctx, tx, itemID); err != nil {
			return err
		}
		current, err := collect(ctx, tx, pgx.RowTo[string], `SELECT id::text FROM item_attachments WHERE item_id = $1::uuid`, itemID)
		if err != nil {
			return err
		}
		if err := sameSet(current, ids); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE item_attachments a SET sort_order = o.position, updated_at = now()
			FROM unnest($1::uuid[]) WITH ORDINALITY AS o(id, position) WHERE a.id = o.id`, ids); err != nil {
			return fmt.Errorf("ordering attachments: %w", err)
		}
		return s.audit(ctx, tx, actor, "ATTACHMENT_REORDERED", "ITEM_ATTACHMENTS", itemID, 0, map[string]any{"order": ids})
	})
	if err != nil {
		return Item{}, err
	}
	return s.GetItem(ctx, itemID)
}
