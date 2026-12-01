//go:build integration

package awx

import (
	"errors"
	"log"
	"net/http"
	"os"
	"testing"
)

type TestRow struct {
	data   map[string]interface{}
	params map[string]string
}

var (
	awxHostname string
	awxUsername string
	awxPassword string

	awxClient *AWX

	// skipIntegrationTests is true when no AWX instance is configured. Unit
	// tests still run, integration tests skip themselves.
	skipIntegrationTests bool

	credentialsServiceTestTable = []*TestRow{
		{
			data: map[string]interface{}{
				"credential_type": 5,
				"inputs": map[string]interface{}{
					"username": "badusername",
					"password": "badpassword",
				},
				"name":         "credential_01",
				"organization": 1,
			},
			params: map[string]string{},
		},
	}
)

func TestMain(m *testing.M) {
	awxHostname = os.Getenv("GOAWX_HOSTNAME")
	awxUsername = os.Getenv("GOAWX_USERNAME")
	awxPassword = os.Getenv("GOAWX_PASSWORD")

	if awxHostname == "" || awxUsername == "" || awxPassword == "" {
		log.Printf("AWX credentials not set, skipping integration tests")
		skipIntegrationTests = true
		os.Exit(m.Run())
	}

	var err error
	awxClient, err = NewAWX(awxHostname, awxUsername, awxPassword, nil)
	if err != nil {
		log.Printf("could not connect to AWX, skipping integration tests: %v", err)
		skipIntegrationTests = true
		os.Exit(m.Run())
	}

	os.Exit(m.Run())
}

func TestCredentialsService(t *testing.T) {
	if skipIntegrationTests {
		t.Skip("AWX credentials not provided (GOAWX_HOSTNAME, GOAWX_USERNAME, GOAWX_PASSWORD)")
	}

	const updatedName = "credential_x"

	for _, tt := range credentialsServiceTestTable {
		// Local copy per iteration: the shared table must stay untouched,
		// otherwise -count=2 and additional rows break the expectations.
		originalName, _ := tt.data["name"].(string)

		createData := make(map[string]interface{}, len(tt.data))
		for k, v := range tt.data {
			createData[k] = v
		}

		// Mockoon's CRUD routes do not assign numeric ids: without a crudKey in
		// the body a random UUID string is generated, which cannot be decoded
		// into Credential.ID (int). Real AWX ignores this field (DRF read-only).
		if _, ok := createData["id"]; !ok {
			createData["id"] = 1
		}

		// Cleanup is registered on the outer t, so it runs after all subtests.
		// It tolerates a 404 because the Delete subtest may already have run.
		var created *Credential
		t.Cleanup(func() {
			if created == nil {
				return
			}
			if err := awxClient.CredentialsService.DeleteCredentialsByID(created.ID, map[string]string{}); err != nil {
				var awxErr *AWXError
				if !errors.As(err, &awxErr) || awxErr.StatusCode != 404 {
					t.Logf("cleanup: could not delete credential %d: %v", created.ID, err)
				}
			}
		})

		t.Run("Create", func(t *testing.T) {
			var err error
			created, err = awxClient.CredentialsService.CreateCredentials(createData, tt.params)
			if err != nil {
				t.Fatalf("could not create credential: %v", err)
			}
			if created == nil {
				t.Fatal("create returned no credential")
			}
			if created.ID == 0 {
				t.Error("create returned credential without ID")
			}

			if created.Name != originalName {
				t.Errorf("Expecting %s but got %s", originalName, created.Name)
			}
		})

		t.Run("Fetch", func(t *testing.T) {
			if created == nil {
				t.Skip("create failed, nothing to fetch")
			}

			fetchResponse, err := awxClient.CredentialsService.GetCredentialsByID(created.ID, map[string]string{})
			if err != nil {
				t.Fatalf("could not fetch credential: %v", err)
			}
			if fetchResponse == nil {
				t.Fatal("fetch returned no credential")
			}

			// Checking the ID catches mocks and endpoints which return a
			// different object than the one that was asked for.
			if fetchResponse.ID != created.ID {
				t.Errorf("fetch returned ID %d, want %d", fetchResponse.ID, created.ID)
			}
			if fetchResponse.Name != originalName {
				t.Errorf("Expecting %s but got %s", originalName, fetchResponse.Name)
			}
		})

		t.Run("Delete", func(t *testing.T) {
			if created == nil {
				t.Skip("create failed, nothing to delete")
			}

			id := created.ID
			if err := awxClient.CredentialsService.DeleteCredentialsByID(id, map[string]string{}); err != nil {
				t.Fatalf("could not delete credential: %v", err)
			}

			// A deleted object must not be readable anymore. This also exercises
			// the non-2xx path end to end.
			_, err := awxClient.CredentialsService.GetCredentialsByID(id, map[string]string{})
			if err == nil {
				t.Fatal("credential still readable after delete")
			}

			var awxErr *AWXError
			if !errors.As(err, &awxErr) {
				t.Fatalf("expected *AWXError, got %T: %v", err, err)
			}
			if awxErr.StatusCode != http.StatusNotFound {
				t.Errorf("StatusCode = %d, want 404", awxErr.StatusCode)
			}
		})
	}
}
