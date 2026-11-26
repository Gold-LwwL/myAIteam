package service

import (
	"context"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"time"

	"project-center/internal/database"
	"project-center/internal/id"
	"project-center/internal/model"
	"project-center/internal/repository"
	"project-center/internal/storage"
)

// ArtifactService stores attachments (screenshots, logs, test data, videos)
// on disk and records them in the artifacts table.
type ArtifactService struct {
	db   *database.DB
	root string
}

func NewArtifactService(db *database.DB, root string) *ArtifactService {
	return &ArtifactService{db: db, root: root}
}

type SaveArtifactInput struct {
	ProjectID    *string
	TestReportID *string
	BugID        *string
	TaskID       *string
	ArtifactType string
	Filename     string
	Data         []byte
}

// Save writes the attachment to storage and persists its metadata.
func (s *ArtifactService) Save(ctx context.Context, in SaveArtifactInput) (*model.Artifact, error) {
	name := filepath.Base(strings.TrimSpace(in.Filename))
	if name == "" || name == "." || name == "/" {
		return nil, &TxError{"invalid attachment filename"}
	}
	if len(in.Data) == 0 {
		return nil, &TxError{"attachment must not be empty"}
	}
	artifactType := strings.ToUpper(in.ArtifactType)
	switch artifactType {
	case "SCREENSHOT", "LOG", "TEST_DATA", "VIDEO", "OTHER":
	default:
		artifactType = "OTHER"
	}

	rel := filepath.Join("artifacts", time.Now().UTC().Format("2006/01/02"), id.New(), name)
	storedPath, err := storage.WriteFile(s.root, rel, in.Data)
	if err != nil {
		return nil, err
	}
	contentType := mime.TypeByExtension(filepath.Ext(name))
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	var artifact *model.Artifact
	if err := runTx(ctx, s.db, func(ctx context.Context, tx repository.DBTX) error {
		artifact = &model.Artifact{
			ID:           id.New(),
			ProjectID:    in.ProjectID,
			TestReportID: in.TestReportID,
			BugID:        in.BugID,
			TaskID:       in.TaskID,
			ArtifactType: artifactType,
			Filename:     name,
			StoredPath:   storedPath,
			SizeBytes:    int64(len(in.Data)),
			ContentType:  contentType,
		}
		return newArtifactRepo(tx).Create(ctx, artifact)
	}); err != nil {
		return nil, err
	}
	return artifact, nil
}

// ListByReport returns attachments for a test report.
func (s *ArtifactService) ListByReport(ctx context.Context, reportID string) ([]model.Artifact, error) {
	return newArtifactRepo(s.db).ListByReport(ctx, reportID)
}

// ListByBug returns attachments for a bug.
func (s *ArtifactService) ListByBug(ctx context.Context, bugID string) ([]model.Artifact, error) {
	return newArtifactRepo(s.db).ListByBug(ctx, bugID)
}

// GetContent returns the stored bytes for an artifact, enforcing that the path
// stays inside the configured storage root.
func (s *ArtifactService) GetContent(ctx context.Context, id string) ([]byte, *model.Artifact, error) {
	artifact, err := newArtifactRepo(s.db).Get(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	rootAbs, err := filepath.Abs(s.root)
	if err != nil {
		return nil, nil, err
	}
	storedAbs, err := filepath.Abs(artifact.StoredPath)
	if err != nil {
		return nil, nil, err
	}
	if storedAbs != rootAbs && !strings.HasPrefix(storedAbs, rootAbs+string(filepath.Separator)) {
		return nil, nil, &TxError{"artifact path escapes storage root"}
	}
	data, err := os.ReadFile(storedAbs)
	if err != nil {
		return nil, nil, err
	}
	return data, artifact, nil
}