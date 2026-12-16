package usecase

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/repository"
	"github.com/PouyaOm/Elora-shop/internal/storage"
)

type ProductInput struct {
	CategoryID  string
	Name        string
	Description string
	BasePrice   int64
	Status      domain.ProductStatus
}

type VariantInput struct {
	Size  string
	Color string
	SKU   string
	Price *int64
	Stock int
}

// allowedImageTypes maps the detected content type to the file extension we store.
// The type is detected from the file content, never from the uploaded file name.
var allowedImageTypes = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
}

type ProductService struct {
	products   repository.ProductRepository
	variants   repository.VariantRepository
	images     repository.ImageRepository
	categories repository.CategoryRepository
	storage    storage.Storage
	log        *slog.Logger
}

func NewProductService(
	products repository.ProductRepository,
	variants repository.VariantRepository,
	images repository.ImageRepository,
	categories repository.CategoryRepository,
	store storage.Storage,
	log *slog.Logger,
) *ProductService {
	return &ProductService{
		products: products, variants: variants, images: images,
		categories: categories, storage: store, log: log,
	}
}

func (s *ProductService) checkCategory(ctx context.Context, id string) error {
	_, err := s.categories.FindByID(ctx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.ErrInvalidCategory
	}
	return err
}

func (s *ProductService) Create(ctx context.Context, in ProductInput) (*domain.Product, error) {
	if err := s.checkCategory(ctx, in.CategoryID); err != nil {
		return nil, err
	}
	p := &domain.Product{
		CategoryID:  in.CategoryID,
		Name:        strings.TrimSpace(in.Name),
		Description: strings.TrimSpace(in.Description),
		BasePrice:   in.BasePrice,
		Status:      in.Status,
	}
	if err := s.products.Create(ctx, p); err != nil {
		return nil, err
	}
	p.Variants = []domain.Variant{}
	p.Images = []domain.ProductImage{}
	return p, nil
}

func (s *ProductService) Get(ctx context.Context, id string) (*domain.Product, error) {
	return s.products.FindByID(ctx, id)
}

// List returns one page. Missing or out-of-range paging values are replaced by safe ones.
func (s *ProductService) List(ctx context.Context, f domain.ProductFilter) (*domain.ProductPage, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 {
		f.PageSize = 20
	}
	if f.PageSize > 100 {
		f.PageSize = 100
	}
	f.Query = strings.TrimSpace(f.Query)

	items, total, err := s.products.List(ctx, f)
	if err != nil {
		return nil, err
	}
	return &domain.ProductPage{Items: items, Page: f.Page, PageSize: f.PageSize, Total: total}, nil
}

func (s *ProductService) Update(ctx context.Context, id string, in ProductInput) (*domain.Product, error) {
	if err := s.checkCategory(ctx, in.CategoryID); err != nil {
		return nil, err
	}
	p := &domain.Product{
		ID:          id,
		CategoryID:  in.CategoryID,
		Name:        strings.TrimSpace(in.Name),
		Description: strings.TrimSpace(in.Description),
		BasePrice:   in.BasePrice,
		Status:      in.Status,
	}
	if err := s.products.Update(ctx, p); err != nil {
		return nil, err
	}
	return s.products.FindByID(ctx, id)
}

func (s *ProductService) Delete(ctx context.Context, id string) error {
	return s.products.SoftDelete(ctx, id)
}

// ---------- variants ----------

func (s *ProductService) requireProduct(ctx context.Context, id string) error {
	exists, err := s.products.Exists(ctx, id)
	if err != nil {
		return err
	}
	if !exists {
		return domain.ErrNotFound
	}
	return nil
}

func (s *ProductService) AddVariant(ctx context.Context, productID string, in VariantInput) (*domain.Variant, error) {
	if err := s.requireProduct(ctx, productID); err != nil {
		return nil, err
	}
	v := &domain.Variant{
		ProductID: productID,
		Size:      strings.TrimSpace(in.Size),
		Color:     strings.TrimSpace(in.Color),
		SKU:       strings.TrimSpace(in.SKU),
		Price:     in.Price,
		Stock:     in.Stock,
	}
	if err := s.variants.Create(ctx, v); err != nil {
		return nil, err
	}
	return v, nil
}

func (s *ProductService) UpdateVariant(ctx context.Context, productID, variantID string, in VariantInput) (*domain.Variant, error) {
	v := &domain.Variant{
		ID:        variantID,
		ProductID: productID,
		Size:      strings.TrimSpace(in.Size),
		Color:     strings.TrimSpace(in.Color),
		SKU:       strings.TrimSpace(in.SKU),
		Price:     in.Price,
		Stock:     in.Stock,
	}
	if err := s.variants.Update(ctx, v); err != nil {
		return nil, err
	}
	return v, nil
}

func (s *ProductService) DeleteVariant(ctx context.Context, productID, variantID string) error {
	return s.variants.SoftDelete(ctx, productID, variantID)
}

// ---------- images ----------

// AddImage checks that the content is a JPEG, PNG or WebP picture, stores it and records it.
// The caller must already have enforced the size limit.
func (s *ProductService) AddImage(ctx context.Context, productID string, r io.Reader) (*domain.ProductImage, error) {
	if err := s.requireProduct(ctx, productID); err != nil {
		return nil, err
	}

	head := make([]byte, 512)
	n, err := io.ReadFull(r, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return nil, err
	}
	head = head[:n]

	ext, ok := allowedImageTypes[http.DetectContentType(head)]
	if !ok {
		return nil, domain.ErrInvalidFile
	}

	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return nil, err
	}
	name := "products/" + productID + "/" + hex.EncodeToString(random) + ext

	if err := s.storage.Save(ctx, name, io.MultiReader(bytes.NewReader(head), r)); err != nil {
		return nil, err
	}

	img := &domain.ProductImage{ProductID: productID, FilePath: name}
	if err := s.images.Add(ctx, img); err != nil {
		// Do not leave an orphan file behind.
		if delErr := s.storage.Delete(ctx, name); delErr != nil {
			s.log.Warn("could not remove orphan image", "file", name, "error", delErr)
		}
		return nil, err
	}
	return img, nil
}

func (s *ProductService) DeleteImage(ctx context.Context, productID, imageID string) error {
	img, err := s.images.Find(ctx, productID, imageID)
	if err != nil {
		return err
	}
	if err := s.images.Delete(ctx, productID, imageID); err != nil {
		return err
	}
	if err := s.storage.Delete(ctx, img.FilePath); err != nil {
		s.log.Warn("could not remove image file", "file", img.FilePath, "error", err)
	}
	return nil
}
