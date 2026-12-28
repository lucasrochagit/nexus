package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidName(t *testing.T) {
	t.Run("Should return true if name is valid", func(t *testing.T) {
		names := []string{"checkout-api", "new_checkout-flow", "v2", "-"}
		for _, name := range names {
			assert.True(t, ValidName(name))
		}
	})
	t.Run("Should return false if name is invalid", func(t *testing.T) {
		names := []string{
			"",
			"Checkout",
			"a b",
			"a:b",
			"{a}",
			"a.b",
			"a/b",
			"a\n",
			"promoção",
		}
		for _, name := range names {
			assert.False(t, ValidName(name))
		}
	})
}
