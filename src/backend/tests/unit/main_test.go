package unit

import (
	"fmt"
	"os"
	"testing"

	"github.com/PouyaOm/Elora-shop/internal/http/dto"
)

func TestMain(m *testing.M) {
	if err := dto.RegisterValidators(); err != nil {
		fmt.Fprintln(os.Stderr, "register validators:", err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}
