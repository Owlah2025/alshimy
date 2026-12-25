package publicsite

import (
	"context"

	"github.com/google/uuid"
)

// Playback is what the small player needs of the lesson that a device
// remembers. The device stores only the id, so the title it shows is always the
// one of a lesson that is public now (FR-005).
type Playback struct {
	ID       string  `json:"id"`
	SeriesID *string `json:"series_id"`
	Title    string  `json:"title"`
	// Subtitle is the series of a lesson, or the type of a standalone item.
	Subtitle string `json:"subtitle"`
	// Audio is nil while a public lesson has no sound, so that a device does not
	// take it for one that is not public and forget it.
	Audio       *File `json:"audio"`
	DurationSec *int  `json:"duration_sec"`
	// SoundIsFromVideo says that the sound has the clock of the lesson's film, so
	// a place in the one is the same place in the other.
	SoundIsFromVideo bool `json:"sound_is_from_video"`
	Page             Page `json:"-"`
}

// Page says which page of the site shows a record: a lesson has its series and
// its number, a standalone item its own address name.
type Page struct {
	SeriesSlug *string
	Number     *int
	Slug       *string
}

// Playback finds a public lesson by its id.
func (s *Store) Playback(ctx context.Context, id string) (Playback, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return Playback{}, ErrNotFound
	}
	var playback Playback
	var audio storedFile
	err = s.db.QueryRow(ctx, `
		SELECT i.id::text, i.series_id::text, i.title, COALESCE(s.title, t.name), s.slug, i.number, i.slug, i.duration_sec,
		       `+soundColumns+`
		  FROM public_items i
		  LEFT JOIN public_series s ON s.id = i.series_id
		  LEFT JOIN item_types t ON t.id = i.item_type_id`+soundTables+`
		 WHERE i.id = $1::uuid`, parsed.String(),
	).Scan(&playback.ID, &playback.SeriesID, &playback.Title, &playback.Subtitle,
		&playback.Page.SeriesSlug, &playback.Page.Number, &playback.Page.Slug, &playback.DurationSec, &audio.key, &audio.contentType, &audio.size,
		&playback.SoundIsFromVideo)
	if err := one(err, "a remembered lesson"); err != nil {
		return Playback{}, err
	}
	playback.Audio = s.file(audio)
	return playback, nil
}
