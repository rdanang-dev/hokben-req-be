package sanitize_test

import (
	"testing"

	"github.com/art3mis/hokben-req-backend/internal/pkg/sanitize"
	"github.com/stretchr/testify/assert"
)

func TestCleanTextAndHasXSSVector(t *testing.T) {
	assert.True(t, sanitize.HasXSSVector("<script>alert(1)</script>"))
	assert.True(t, sanitize.HasXSSVector(`<img src=x onerror=alert(1)>`))
	assert.True(t, sanitize.HasXSSVector(`javascript:alert(document.cookie)`))
	assert.False(t, sanitize.HasXSSVector("Pengadaan Bento Box Batch 14"))

	cleaned := sanitize.CleanText("  <b>Invoice</b> <script>alert(1)</script> #10  ")
	assert.Equal(t, "Invoice  #10", cleaned)

	assert.Equal(t, `100\%\_test\\path`, sanitize.EscapeLikePattern(` 100%_test\path `))
}
