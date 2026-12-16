package unit

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PouyaOm/Elora-shop/internal/storage"
)

func TestLocalStorageSavesAndDeletes(t *testing.T) {
	root := t.TempDir()
	store, err := storage.NewLocal(root)
	require.NoError(t, err)
	ctx := context.Background()

	require.NoError(t, store.Save(ctx, "products/p1/a.png", strings.NewReader("data")))
	got, err := os.ReadFile(filepath.Join(root, "products", "p1", "a.png"))
	require.NoError(t, err)
	assert.Equal(t, "data", string(got))

	require.NoError(t, store.Delete(ctx, "products/p1/a.png"))
	_, err = os.Stat(filepath.Join(root, "products", "p1", "a.png"))
	assert.True(t, os.IsNotExist(err))
}

func TestLocalStorageLeavesNoTempFiles(t *testing.T) {
	root := t.TempDir()
	store, err := storage.NewLocal(root)
	require.NoError(t, err)

	require.NoError(t, store.Save(context.Background(), "a/b.png", strings.NewReader("x")))

	entries, err := os.ReadDir(filepath.Join(root, "a"))
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, "b.png", entries[0].Name())
}

func TestLocalStorageRejectsPathsOutsideRoot(t *testing.T) {
	store, err := storage.NewLocal(t.TempDir())
	require.NoError(t, err)
	ctx := context.Background()

	for _, name := range []string{"../evil.png", "a/../../evil.png", "/etc/passwd", ".", ""} {
		assert.Error(t, store.Save(ctx, name, strings.NewReader("x")), name)
		assert.Error(t, store.Delete(ctx, name), name)
	}
}

func TestLocalStorageDeleteMissingFileIsNotAnError(t *testing.T) {
	store, err := storage.NewLocal(t.TempDir())
	require.NoError(t, err)

	require.NoError(t, store.Delete(context.Background(), "products/none/missing.png"))
}
