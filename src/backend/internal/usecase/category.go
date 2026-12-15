package usecase

import (
	"context"
	"errors"
	"strings"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/repository"
)

type CategoryInput struct {
	Name     string
	Slug     string
	ParentID *string
}

type CategoryService struct {
	repo repository.CategoryRepository
}

func NewCategoryService(repo repository.CategoryRepository) *CategoryService {
	return &CategoryService{repo: repo}
}

func (s *CategoryService) List(ctx context.Context) ([]domain.Category, error) {
	return s.repo.List(ctx)
}

func (s *CategoryService) Get(ctx context.Context, id string) (*domain.Category, error) {
	return s.repo.FindByID(ctx, id)
}

func (s *CategoryService) Create(ctx context.Context, in CategoryInput) (*domain.Category, error) {
	if err := s.checkParent(ctx, "", in.ParentID); err != nil {
		return nil, err
	}
	c := &domain.Category{Name: strings.TrimSpace(in.Name), Slug: in.Slug, ParentID: in.ParentID}
	if err := s.repo.Create(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}

func (s *CategoryService) Update(ctx context.Context, id string, in CategoryInput) (*domain.Category, error) {
	if _, err := s.repo.FindByID(ctx, id); err != nil {
		return nil, err
	}
	if err := s.checkParent(ctx, id, in.ParentID); err != nil {
		return nil, err
	}
	c := &domain.Category{ID: id, Name: strings.TrimSpace(in.Name), Slug: in.Slug, ParentID: in.ParentID}
	if err := s.repo.Update(ctx, c); err != nil {
		return nil, err
	}
	return s.repo.FindByID(ctx, id)
}

// Delete refuses categories that still have subcategories or products.
func (s *CategoryService) Delete(ctx context.Context, id string) error {
	if _, err := s.repo.FindByID(ctx, id); err != nil {
		return err
	}
	hasChildren, err := s.repo.HasChildren(ctx, id)
	if err != nil {
		return err
	}
	hasProducts, err := s.repo.HasProducts(ctx, id)
	if err != nil {
		return err
	}
	if hasChildren || hasProducts {
		return domain.ErrCategoryInUse
	}
	return s.repo.SoftDelete(ctx, id)
}

// checkParent keeps the tree one level deep. selfID is empty when creating.
func (s *CategoryService) checkParent(ctx context.Context, selfID string, parentID *string) error {
	if parentID == nil {
		return nil
	}
	if *parentID == selfID {
		return domain.ErrInvalidParent
	}
	parent, err := s.repo.FindByID(ctx, *parentID)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.ErrInvalidParent
	}
	if err != nil {
		return err
	}
	if parent.ParentID != nil {
		return domain.ErrInvalidParent
	}
	if selfID != "" {
		// A category that already has children cannot become a child itself.
		hasChildren, err := s.repo.HasChildren(ctx, selfID)
		if err != nil {
			return err
		}
		if hasChildren {
			return domain.ErrInvalidParent
		}
	}
	return nil
}
