package integration

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/repository/postgres"
)

type catalogRepos struct {
	categories *postgres.CategoryRepository
	products   *postgres.ProductRepository
	variants   *postgres.VariantRepository
	images     *postgres.ImageRepository
}

func newCatalogRepos(pool *pgxpool.Pool) catalogRepos {
	return catalogRepos{
		categories: postgres.NewCategoryRepository(pool),
		products:   postgres.NewProductRepository(pool),
		variants:   postgres.NewVariantRepository(pool),
		images:     postgres.NewImageRepository(pool),
	}
}

func (r catalogRepos) category(t *testing.T, name, slug string, parent *string) *domain.Category {
	c := &domain.Category{Name: name, Slug: slug, ParentID: parent}
	require.NoError(t, r.categories.Create(context.Background(), c))
	return c
}

func (r catalogRepos) product(t *testing.T, categoryID, name string, status domain.ProductStatus) *domain.Product {
	p := &domain.Product{CategoryID: categoryID, Name: name, Description: "d", BasePrice: 1000000, Status: status}
	require.NoError(t, r.products.Create(context.Background(), p))
	return p
}

func (r catalogRepos) variant(t *testing.T, productID, size, color, sku string, stock int) *domain.Variant {
	v := &domain.Variant{ProductID: productID, Size: size, Color: color, SKU: sku, Stock: stock}
	require.NoError(t, r.variants.Create(context.Background(), v))
	return v
}

func TestCategoryCreateListAndSoftDelete(t *testing.T) {
	ctx := context.Background()
	repos := newCatalogRepos(testPool(t))

	dresses := repos.category(t, "Dresses", "dresses", nil)
	maxi := repos.category(t, "Maxi", "maxi", &dresses.ID)

	got, err := repos.categories.FindByID(ctx, maxi.ID)
	require.NoError(t, err)
	require.NotNil(t, got.ParentID)
	assert.Equal(t, dresses.ID, *got.ParentID)

	hasChildren, err := repos.categories.HasChildren(ctx, dresses.ID)
	require.NoError(t, err)
	assert.True(t, hasChildren)

	list, err := repos.categories.List(ctx)
	require.NoError(t, err)
	assert.Len(t, list, 2)

	require.NoError(t, repos.categories.SoftDelete(ctx, maxi.ID))
	_, err = repos.categories.FindByID(ctx, maxi.ID)
	require.ErrorIs(t, err, domain.ErrNotFound)

	// The slug can be reused once the old category is deleted.
	repos.category(t, "Maxi again", "maxi", nil)
}

func TestCategorySlugMustBeUnique(t *testing.T) {
	repos := newCatalogRepos(testPool(t))
	repos.category(t, "Dresses", "dresses", nil)

	err := repos.categories.Create(context.Background(), &domain.Category{Name: "Other", Slug: "dresses"})

	require.ErrorIs(t, err, domain.ErrSlugTaken)
}

func TestProductWithVariantsAndImages(t *testing.T) {
	ctx := context.Background()
	repos := newCatalogRepos(testPool(t))
	cat := repos.category(t, "Dresses", "dresses", nil)
	p := repos.product(t, cat.ID, "Floral dress", domain.ProductActive)
	price := int64(1500000)

	repos.variant(t, p.ID, "M", "Red", "DRS-M-RED", 5)
	v2 := &domain.Variant{ProductID: p.ID, Size: "L", Color: "Red", SKU: "DRS-L-RED", Price: &price, Stock: 2}
	require.NoError(t, repos.variants.Create(ctx, v2))

	img1 := &domain.ProductImage{ProductID: p.ID, FilePath: "products/x/a.jpg"}
	img2 := &domain.ProductImage{ProductID: p.ID, FilePath: "products/x/b.jpg"}
	require.NoError(t, repos.images.Add(ctx, img1))
	require.NoError(t, repos.images.Add(ctx, img2))
	assert.Equal(t, 0, img1.SortOrder)
	assert.Equal(t, 1, img2.SortOrder)

	got, err := repos.products.FindByID(ctx, p.ID)
	require.NoError(t, err)
	assert.Equal(t, "Floral dress", got.Name)
	require.Len(t, got.Variants, 2)
	assert.Nil(t, got.Variants[0].Price)
	require.NotNil(t, got.Variants[1].Price)
	assert.Equal(t, price, *got.Variants[1].Price)
	require.Len(t, got.Images, 2)
	assert.Equal(t, "products/x/a.jpg", got.Images[0].FilePath)

	found, err := repos.images.Find(ctx, p.ID, img1.ID)
	require.NoError(t, err)
	assert.Equal(t, img1.FilePath, found.FilePath)

	require.NoError(t, repos.images.Delete(ctx, p.ID, img1.ID))
	_, err = repos.images.Find(ctx, p.ID, img1.ID)
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestVariantDuplicatesAreMapped(t *testing.T) {
	ctx := context.Background()
	repos := newCatalogRepos(testPool(t))
	cat := repos.category(t, "Dresses", "dresses", nil)
	p := repos.product(t, cat.ID, "Floral dress", domain.ProductActive)
	other := repos.product(t, cat.ID, "Plain dress", domain.ProductActive)
	repos.variant(t, p.ID, "M", "Red", "DRS-M-RED", 5)

	sameSizeColor := &domain.Variant{ProductID: p.ID, Size: "M", Color: "Red", SKU: "OTHER-SKU"}
	require.ErrorIs(t, repos.variants.Create(ctx, sameSizeColor), domain.ErrVariantExists)

	sameSKU := &domain.Variant{ProductID: other.ID, Size: "S", Color: "Blue", SKU: "DRS-M-RED"}
	require.ErrorIs(t, repos.variants.Create(ctx, sameSKU), domain.ErrSKUTaken)
}

func TestVariantUpdateAndSoftDelete(t *testing.T) {
	ctx := context.Background()
	repos := newCatalogRepos(testPool(t))
	cat := repos.category(t, "Dresses", "dresses", nil)
	p := repos.product(t, cat.ID, "Floral dress", domain.ProductActive)
	v := repos.variant(t, p.ID, "M", "Red", "DRS-M-RED", 5)

	v.Stock = 9
	require.NoError(t, repos.variants.Update(ctx, v))
	got, err := repos.products.FindByID(ctx, p.ID)
	require.NoError(t, err)
	assert.Equal(t, 9, got.Variants[0].Stock)

	// A variant cannot be changed through a different product.
	other := repos.product(t, cat.ID, "Plain dress", domain.ProductActive)
	wrong := *v
	wrong.ProductID = other.ID
	require.ErrorIs(t, repos.variants.Update(ctx, &wrong), domain.ErrNotFound)

	require.NoError(t, repos.variants.SoftDelete(ctx, p.ID, v.ID))
	got, err = repos.products.FindByID(ctx, p.ID)
	require.NoError(t, err)
	assert.Empty(t, got.Variants)

	// The size and color can be used again after deleting.
	repos.variant(t, p.ID, "M", "Red", "DRS-M-RED", 1)
}

func TestStockCannotGoNegative(t *testing.T) {
	repos := newCatalogRepos(testPool(t))
	cat := repos.category(t, "Dresses", "dresses", nil)
	p := repos.product(t, cat.ID, "Floral dress", domain.ProductActive)

	err := repos.variants.Create(context.Background(),
		&domain.Variant{ProductID: p.ID, Size: "M", Color: "Red", SKU: "X", Stock: -1})

	require.Error(t, err)
}

func TestProductListFiltersAndPaging(t *testing.T) {
	ctx := context.Background()
	repos := newCatalogRepos(testPool(t))
	dresses := repos.category(t, "Dresses", "dresses", nil)
	tops := repos.category(t, "Tops", "tops", nil)

	floral := repos.product(t, dresses.ID, "Floral dress", domain.ProductActive)
	repos.product(t, dresses.ID, "Plain dress", domain.ProductHidden)
	repos.product(t, tops.ID, "Silk top", domain.ProductActive)
	repos.variant(t, floral.ID, "M", "Red", "F-M-R", 4)
	repos.variant(t, floral.ID, "L", "Red", "F-L-R", 6)
	require.NoError(t, repos.images.Add(ctx, &domain.ProductImage{ProductID: floral.ID, FilePath: "products/f/1.jpg"}))

	all, total, err := repos.products.List(ctx, domain.ProductFilter{Page: 1, PageSize: 10})
	require.NoError(t, err)
	assert.Equal(t, 3, total)
	assert.Len(t, all, 3)

	byCategory, total, err := repos.products.List(ctx, domain.ProductFilter{Page: 1, PageSize: 10, CategoryID: dresses.ID})
	require.NoError(t, err)
	assert.Equal(t, 2, total)
	assert.Len(t, byCategory, 2)

	active, total, err := repos.products.List(ctx, domain.ProductFilter{Page: 1, PageSize: 10, Status: "active"})
	require.NoError(t, err)
	assert.Equal(t, 2, total)
	assert.Len(t, active, 2)

	searched, total, err := repos.products.List(ctx, domain.ProductFilter{Page: 1, PageSize: 10, Query: "FLORAL"})
	require.NoError(t, err)
	require.Equal(t, 1, total)
	assert.Equal(t, floral.ID, searched[0].ID)
	assert.Equal(t, 10, searched[0].TotalStock)
	assert.Equal(t, "products/f/1.jpg", searched[0].Thumbnail)

	// Search text is matched literally: "%" must not match everything.
	none, total, err := repos.products.List(ctx, domain.ProductFilter{Page: 1, PageSize: 10, Query: "%"})
	require.NoError(t, err)
	assert.Equal(t, 0, total)
	assert.Empty(t, none)

	page2, total, err := repos.products.List(ctx, domain.ProductFilter{Page: 2, PageSize: 2})
	require.NoError(t, err)
	assert.Equal(t, 3, total)
	assert.Len(t, page2, 1)
}

func TestSoftDeletedProductIsHidden(t *testing.T) {
	ctx := context.Background()
	repos := newCatalogRepos(testPool(t))
	cat := repos.category(t, "Dresses", "dresses", nil)
	p := repos.product(t, cat.ID, "Floral dress", domain.ProductActive)

	require.NoError(t, repos.products.SoftDelete(ctx, p.ID))

	_, err := repos.products.FindByID(ctx, p.ID)
	require.ErrorIs(t, err, domain.ErrNotFound)
	exists, err := repos.products.Exists(ctx, p.ID)
	require.NoError(t, err)
	assert.False(t, exists)
	_, total, err := repos.products.List(ctx, domain.ProductFilter{Page: 1, PageSize: 10})
	require.NoError(t, err)
	assert.Equal(t, 0, total)
	hasProducts, err := repos.categories.HasProducts(ctx, cat.ID)
	require.NoError(t, err)
	assert.False(t, hasProducts)
}

func TestProductUpdate(t *testing.T) {
	ctx := context.Background()
	repos := newCatalogRepos(testPool(t))
	dresses := repos.category(t, "Dresses", "dresses", nil)
	tops := repos.category(t, "Tops", "tops", nil)
	p := repos.product(t, dresses.ID, "Floral dress", domain.ProductActive)

	p.Name = "Floral maxi dress"
	p.CategoryID = tops.ID
	p.Status = domain.ProductHidden
	require.NoError(t, repos.products.Update(ctx, p))

	got, err := repos.products.FindByID(ctx, p.ID)
	require.NoError(t, err)
	assert.Equal(t, "Floral maxi dress", got.Name)
	assert.Equal(t, tops.ID, got.CategoryID)
	assert.Equal(t, domain.ProductHidden, got.Status)
}
