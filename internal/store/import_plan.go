package store

import (
	"fmt"
)

// ImportCatalog is one title or badge library entry from the archive.
// System marks the built-in「站长」badge (v0.27.0): the target site already
// owns that badge, so imports map to the local row instead of creating one.
type ImportCatalog struct {
	Name   string
	Color  string
	Icon   string
	System bool
}

// ImportUser is one member from users_public.json.
type ImportUser struct {
	Username      string
	DisplayName   string
	Status        string
	CreatedAt     string
	AvatarKey     string
	GrantedTitles []string
	WornTitle     string
	GrantedBadges []string
	WornBadge     string
}

// ImportImage is one image row attached to an imported note. The file
// variants are materialized through ImportHooks.CopyImage.
type ImportImage struct {
	BaseKey string
	Mime    string
	Width   int
	Height  int
}

// ImportReaction is one aggregated emoji count for an imported note.
type ImportReaction struct {
	Emoji string
	Count int
}

// ImportNote is one note from notes.json.
type ImportNote struct {
	Author     string
	Content    string
	Visibility string
	Tags       []string
	Pinned     bool
	CreatedAt  string
	UpdatedAt  string
	Reactions  []ImportReaction
	Images     []ImportImage
}

// ImportPlan is the validated archive ready to be applied.
type ImportPlan struct {
	// PasswordHash is the random argon2id hash assigned to newly created
	// members (the plaintext is discarded by the caller).
	PasswordHash string
	Users        []ImportUser
	Titles       []ImportCatalog
	Badges       []ImportCatalog
	Notes        []ImportNote
}

// ImportHooks materializes media files referenced by the plan. Both callbacks
// are invoked inside the database transaction; the caller is responsible for
// removing already-written directories when the import fails.
type ImportHooks struct {
	// CopyImage writes the variant files for baseKey into the scope directory
	// ("public" -> uploads, "private" -> private_uploads) and returns the
	// full / medium / thumb byte sizes.
	CopyImage func(scope, baseKey, mime string) (full, medium, thumb int64, err error)
	// CopyAvatar writes the avatar variants for avatarKey into avatars/.
	CopyAvatar func(avatarKey string) error
}

// ImportResult summarizes what an import changed, for the admin UI summary.
type ImportResult struct {
	UsersMatched      int
	UsersCreated      []string
	TitlesCreated     int
	BadgesCreated     int
	GrantsAdded       int
	NotesImported     int
	NotesSkipped      int
	ImagesImported    int
	ImagesSkipped     int
	ReactionsImported int
	AvatarsImported   int
	Warnings          []string
}

const maxImportedReactionRowsPerNote = 5000

func importColor(c string) string {
	switch c {
	case "auto", "primary", "secondary", "tertiary", "rose", "amber", "emerald", "sky", "violet":
		return c
	}
	return "auto"
}

func importNoteKey(userID int64, createdAt, content string) string {
	return fmt.Sprintf("%d\x00%s\x00%s", userID, createdAt, content)
}
