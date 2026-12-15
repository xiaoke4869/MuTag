package jobs

import (
	"context"
	"time"

	"mutag/internal/domain"
	"mutag/internal/storage"
)

type JobsService struct {
	store storage.Store
}

func New(store storage.Store) *JobsService {
	return &JobsService{store: store}
}

func (s *JobsService) List(ctx context.Context) ([]domain.Job, error) {
	return s.store.ListJobs(ctx)
}

func (s *JobsService) Add(ctx context.Context, kind, message string) (domain.Job, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	job := domain.Job{
		ID:        kind + "-" + now,
		Type:      kind,
		Status:    "pending",
		Message:   message,
		CreatedAt: now,
		UpdatedAt: now,
	}
	return job, s.store.UpsertJob(ctx, job)
}
