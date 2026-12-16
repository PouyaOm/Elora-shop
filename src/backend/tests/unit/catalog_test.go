package unit

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/usecase"
)

// ---------- fakes ----------

type fakeCategories struct {
	byID         map[string]*domain.Category
	withProducts map[string]bool
	n            int
}

func newFakeCategories() *fakeCategories {
	return &fakeCategories{byID: map[string]*domain.Category{}, withProducts: map[string]bool{}}
}

func (f *fakeCategories) Create(_ context.Context, c *domain.Category) error {
	f.n++
	c.ID = fmt.Sprintf("cat-%d", f.n)
	stored := *c
	f.byID[c.ID] = &stored
	return nil
}

func (f *fakeCategories) FindByID(_ context.Context, id string) (*domain.Category, error) {
	c, ok := f.byID[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	copied := *c
	return &copied, nil
}

func (f *fakeCategories) List(context.Context) ([]domain.Category, error) {
	out := []domain.Category{}
	for _, c := range f.byID {
		out = append(out, *c)
	}
	return out, nil
}

func (f *fakeCategories) Update(_ context.Context, c *domain.Category) error {
	stored := *c
	f.byID[c.ID] = &stored
	return nil
}

func (f *fakeCategories) SoftDelete(_ context.Context, id string) error {
	delete(f.byID, id)
	return nil
}

func (f *fakeCategories) HasChildren(_ context.Context, id string) (bool, error) {
	for _, c := range f.byID {
		if c.ParentID != nil && *c.ParentID == id {
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeCategories) HasProducts(_ context.Context, id string) (bool, error) {
	return f.withProducts[id], nil
}

type fakeProducts struct{ exists map[string]bool }

func (f *fakeProducts) Create(_ context.Context, p *domain.Product) error {
	p.ID = "prod-1"
	return nil
}
func (f *fakeProducts) Exists(_ context.Context, id string) (bool, error) { return f.exists[id], nil }
func (f *fakeProducts) FindByID(context.Context, string) (*domain.Product, error) {
	return nil, domain.ErrNotFound
}
func (f *fakeProducts) List(context.Context, domain.ProductFilter) ([]domain.ProductSummary, int, error) {
	return nil, 0, nil
}
func (f *fakeProducts) Update(context.Context, *domain.Product) error { return nil }
func (f *fakeProducts) SoftDelete(context.Context, string) error       { return nil }

type fakeVariants struct{}

func (fakeVariants) Create(context.Context, *domain.Variant) error     { return nil }
func (fakeVariants) Update(context.Context, *domain.Variant) error     { return nil }
func (fakeVariants) SoftDelete(context.Context, string, string) error { return nil }

type fakeImages struct {
	byID    map[string]*domain.ProductImage
	n       int
	failAdd bool
}

func (f *fakeImages) Add(_ context.Context, img *domain.ProductImage) error {
	if f.failAdd {
		return errors.New("database is down")
	}
	f.n++
	img.ID = fmt.Sprintf("img-%d", f.n)
	img.SortOrder = f.n - 1
	stored := *img
	f.byID[img.ID] = &stored
	return nil
}

func (f *fakeImages) Find(_ context.Context, productID, imageID string) (*domain.ProductImage, error) {
	img, ok := f.byID[imageID]
	if !ok || img.ProductID != productID {
		return nil, domain.ErrNotFound
	}
	copied := *img
	return &copied, nil
}

func (f *fakeImages) Delete(_ context.Context, _, imageID string) error {
	delete(f.byID, imageID)
	return nil
}

type fakeStorage struct{ files map[string][]byte }

func (f *fakeStorage) Save(_ context.Context, name string, r io.Reader) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	f.files[name] = data
	return nil
}

func (f *fakeStorage) Delete(_ context.Context, name string) error {
	delete(f.files, name)
	return nil
}

// ---------- environment ----------

const productID = "11111111-1111-1111-1111-111111111111"

type catalogEnv struct {
	cats    *fakeCategories
	images  *fakeImages
	store   *fakeStorage
	catSvc  *usecase.CategoryService
	prodSvc *usecase.ProductService
}

func newCatalogEnv() *catalogEnv {
	e := &catalogEnv{
		cats:   newFakeCategories(),
		images: &fakeImages{byID: map[string]*domain.ProductImage{}},
		store:  &fakeStorage{files: map[string][]byte{}},
	}
	e.catSvc = usecase.NewCategoryService(e.cats)
	e.prodSvc = usecase.NewProductService(
		&fakeProducts{exists: map[string]bool{productID: true}},
		fakeVariants{}, e.images, e.cats, e.store,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)
	return e
}

func (e *catalogEnv) category(t *testing.T, name, slug string, parent *string) *domain.Category {
	c, err := e.catSvc.Create(context.Background(), usecase.CategoryInput{Name: name, Slug: slug, ParentID: parent})
	require.NoError(t, err)
	return c
}

// pngBytes is the PNG signature followed by padding: enough for content detection.
func pngBytes() []byte {
	return append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 64)...)
}

// ---------- category tests ----------

func TestCategoryCanHaveOneLevelOfChildren(t *testing.T) {
	e := newCatalogEnv()
	dresses := e.category(t, "Dresses", "dresses", nil)

	child, err := e.catSvc.Create(context.Background(), usecase.CategoryInput{
		Name: "Maxi", Slug: "maxi", ParentID: &dresses.ID,
	})

	require.NoError(t, err)
	assert.Equal(t, dresses.ID, *child.ParentID)
}

func TestCategoryCannotBeNestedTwoLevels(t *testing.T) {
	e := newCatalogEnv()
	dresses := e.category(t, "Dresses", "dresses", nil)
	maxi := e.category(t, "Maxi", "maxi", &dresses.ID)

	_, err := e.catSvc.Create(context.Background(), usecase.CategoryInput{
		Name: "Floral", Slug: "floral", ParentID: &maxi.ID,
	})

	require.ErrorIs(t, err, domain.ErrInvalidParent)
}

func TestCategoryParentMustExist(t *testing.T) {
	e := newCatalogEnv()
	missing := "does-not-exist"

	_, err := e.catSvc.Create(context.Background(), usecase.CategoryInput{
		Name: "Maxi", Slug: "maxi", ParentID: &missing,
	})

	require.ErrorIs(t, err, domain.ErrInvalidParent)
}

func TestCategoryCannotBeItsOwnParent(t *testing.T) {
	e := newCatalogEnv()
	dresses := e.category(t, "Dresses", "dresses", nil)

	_, err := e.catSvc.Update(context.Background(), dresses.ID, usecase.CategoryInput{
		Name: "Dresses", Slug: "dresses", ParentID: &dresses.ID,
	})

	require.ErrorIs(t, err, domain.ErrInvalidParent)
}

func TestCategoryWithChildrenCannotBecomeAChild(t *testing.T) {
	e := newCatalogEnv()
	dresses := e.category(t, "Dresses", "dresses", nil)
	e.category(t, "Maxi", "maxi", &dresses.ID)
	tops := e.category(t, "Tops", "tops", nil)

	_, err := e.catSvc.Update(context.Background(), dresses.ID, usecase.CategoryInput{
		Name: "Dresses", Slug: "dresses", ParentID: &tops.ID,
	})

	require.ErrorIs(t, err, domain.ErrInvalidParent)
}

func TestCategoryWithChildrenCannotBeDeleted(t *testing.T) {
	e := newCatalogEnv()
	dresses := e.category(t, "Dresses", "dresses", nil)
	e.category(t, "Maxi", "maxi", &dresses.ID)

	err := e.catSvc.Delete(context.Background(), dresses.ID)

	require.ErrorIs(t, err, domain.ErrCategoryInUse)
}

func TestCategoryWithProductsCannotBeDeleted(t *testing.T) {
	e := newCatalogEnv()
	dresses := e.category(t, "Dresses", "dresses", nil)
	e.cats.withProducts[dresses.ID] = true

	err := e.catSvc.Delete(context.Background(), dresses.ID)

	require.ErrorIs(t, err, domain.ErrCategoryInUse)
}

func TestEmptyCategoryCanBeDeleted(t *testing.T) {
	e := newCatalogEnv()
	dresses := e.category(t, "Dresses", "dresses", nil)

	require.NoError(t, e.catSvc.Delete(context.Background(), dresses.ID))

	_, err := e.catSvc.Get(context.Background(), dresses.ID)
	require.ErrorIs(t, err, domain.ErrNotFound)
}

// ---------- product tests ----------

func TestProductNeedsExistingCategory(t *testing.T) {
	e := newCatalogEnv()

	_, err := e.prodSvc.Create(context.Background(), usecase.ProductInput{
		CategoryID: "missing", Name: "Floral dress", BasePrice: 1200000, Status: domain.ProductActive,
	})

	require.ErrorIs(t, err, domain.ErrInvalidCategory)
}

func TestProductIsCreatedWithEmptyVariantsAndImages(t *testing.T) {
	e := newCatalogEnv()
	dresses := e.category(t, "Dresses", "dresses", nil)

	p, err := e.prodSvc.Create(context.Background(), usecase.ProductInput{
		CategoryID: dresses.ID, Name: "  Floral dress ", BasePrice: 1200000, Status: domain.ProductActive,
	})

	require.NoError(t, err)
	assert.Equal(t, "Floral dress", p.Name)
	assert.NotNil(t, p.Variants)
	assert.Empty(t, p.Variants)
}

// ---------- image tests ----------

func TestAddImageStoresPNGUnderProductFolder(t *testing.T) {
	e := newCatalogEnv()

	img, err := e.prodSvc.AddImage(context.Background(), productID, strings.NewReader(string(pngBytes())))

	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(img.FilePath, "products/"+productID+"/"))
	assert.True(t, strings.HasSuffix(img.FilePath, ".png"))
	assert.Equal(t, pngBytes(), e.store.files[img.FilePath])
}

func TestAddImageRejectsNonImage(t *testing.T) {
	e := newCatalogEnv()

	_, err := e.prodSvc.AddImage(context.Background(), productID, strings.NewReader("this is just text"))

	require.ErrorIs(t, err, domain.ErrInvalidFile)
	assert.Empty(t, e.store.files)
}

func TestAddImageRejectsEmptyFile(t *testing.T) {
	e := newCatalogEnv()

	_, err := e.prodSvc.AddImage(context.Background(), productID, strings.NewReader(""))

	require.ErrorIs(t, err, domain.ErrInvalidFile)
}

func TestAddImageNeedsExistingProduct(t *testing.T) {
	e := newCatalogEnv()

	_, err := e.prodSvc.AddImage(context.Background(), "22222222-2222-2222-2222-222222222222", strings.NewReader(string(pngBytes())))

	require.ErrorIs(t, err, domain.ErrNotFound)
	assert.Empty(t, e.store.files)
}

func TestAddImageRemovesFileWhenRecordFails(t *testing.T) {
	e := newCatalogEnv()
	e.images.failAdd = true

	_, err := e.prodSvc.AddImage(context.Background(), productID, strings.NewReader(string(pngBytes())))

	require.Error(t, err)
	assert.Empty(t, e.store.files)
}

func TestDeleteImageRemovesRecordAndFile(t *testing.T) {
	e := newCatalogEnv()
	img, err := e.prodSvc.AddImage(context.Background(), productID, strings.NewReader(string(pngBytes())))
	require.NoError(t, err)

	require.NoError(t, e.prodSvc.DeleteImage(context.Background(), productID, img.ID))

	assert.Empty(t, e.store.files)
	assert.Empty(t, e.images.byID)
}

func TestDeleteImageOfAnotherProductIsNotFound(t *testing.T) {
	e := newCatalogEnv()
	img, err := e.prodSvc.AddImage(context.Background(), productID, strings.NewReader(string(pngBytes())))
	require.NoError(t, err)

	err = e.prodSvc.DeleteImage(context.Background(), "22222222-2222-2222-2222-222222222222", img.ID)

	require.ErrorIs(t, err, domain.ErrNotFound)
	assert.Len(t, e.store.files, 1)
}
