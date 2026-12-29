package admin

import (
	"os"
	"strings"
	"testing"
)

// The behaviour is exercised against a real database by the contract test; this guards the part that is easy to lose.
func TestDeletingALeadRemovesItsConsultations(t *testing.T) {
	src, err := os.ReadFile("leaddelete.go")
	if err != nil || !strings.Contains(string(src), "delete from consultation_requests where inquiry_id = $1") {
		t.Fatal("consultations hold names and emails and must be erased with the lead")
	}
}
