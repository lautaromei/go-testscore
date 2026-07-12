package detect

import (
	"testing"

	"github.com/lautaromei/testscore/internal/model"
)

func TestDeclaresIntegration(t *testing.T) {
	cases := []struct {
		name string
		file string
		fn   string
		want bool
	}{
		// Test name convention.
		{"name marker e2e", "auth_test.go", "TestLoginE2E", true},
		{"name marker integration", "auth_test.go", "TestIntegrationFlow", true},
		// File base name convention.
		{"base e2e suffix", "auth_e2e_test.go", "TestLogin", true},
		{"base integration_test", "notifications/integration_test.go", "TestSetup", true},
		// Enclosing directory convention (the fix): an e2e/ or integration/
		// directory declares intent even when file and test name do not.
		{"e2e dir", "e2e/playwright/auth_test.go", "TestAuth", true},
		{"integration dir", "test/integration/db_test.go", "TestQuery", true},
		{"e2e dir absolute", "/src/mod/e2e/server/basic_test.go", "TestBasic", true},
		// A feature package whose name merely contains the marker must NOT count:
		// only an exact e2e/integration directory segment declares intent.
		{"integrations feature dir", "internal/integrations/slack_test.go", "TestSend", false},
		{"plain unit test", "internal/auth/auth_test.go", "TestLogin", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := declaresIntegration(model.TestFunc{File: tc.file, Name: tc.fn})
			if got != tc.want {
				t.Errorf("declaresIntegration(file=%q, name=%q) = %v, want %v", tc.file, tc.fn, got, tc.want)
			}
		})
	}
}
