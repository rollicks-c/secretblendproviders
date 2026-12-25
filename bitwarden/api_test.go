package bitwarden

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStatus(t *testing.T) {
	for _, status := range []Status{StatusUnlocked, StatusLocked, StatusUnauthenticated} {
		_, client := newFakeAPI(t, status)
		got, err := client.Status()
		require.NoError(t, err)
		assert.Equal(t, status, got)
	}
}

func TestIsLocked(t *testing.T) {
	cases := []struct {
		status  Status
		locked  bool
		wantErr error
	}{
		{StatusUnlocked, false, nil},
		{StatusLocked, true, nil},
		{StatusUnauthenticated, true, ErrUnauthenticated},
	}
	for _, tc := range cases {
		_, client := newFakeAPI(t, tc.status)
		locked, err := client.IsLocked()
		assert.Equal(t, tc.locked, locked, tc.status)
		assert.ErrorIs(t, err, tc.wantErr, tc.status)
	}
}

func TestIsLocked_UnknownStatus(t *testing.T) {
	_, client := newFakeAPI(t, Status("weird"))
	locked, err := client.IsLocked()
	assert.True(t, locked)
	assert.ErrorContains(t, err, "weird")
}

func TestUnlock(t *testing.T) {
	api, client := newFakeAPI(t, StatusLocked)

	assert.EqualError(t, client.Unlock("wrong"), "Invalid master password.")
	assert.Equal(t, StatusLocked, api.status)

	require.NoError(t, client.Unlock("correct"))
	assert.Equal(t, StatusUnlocked, api.status)
}

func TestCheck(t *testing.T) {
	_, locked := newFakeAPI(t, StatusLocked)
	assert.EqualError(t, locked.Check(), "Vault is locked.")

	_, unlocked := newFakeAPI(t, StatusUnlocked)
	assert.NoError(t, unlocked.Check())
}

func TestGetItem(t *testing.T) {
	api, client := newFakeAPI(t, StatusUnlocked)

	item, err := client.GetItem("id/with slash")
	require.NoError(t, err)
	assert.Equal(t, "id/with slash", api.lastPath)
	assert.Equal(t, "fixture", item.Name)
	assert.Equal(t, "login-pass", item.Login.Password)
	assert.Equal(t, "4111", item.Card.Number)
	assert.Equal(t, "Ada", item.Identity.FirstName)
	assert.Equal(t, []ItemField{{Name: "api-key", Value: "abc"}}, item.Fields)

	_, err = client.GetItem("missing")
	assert.ErrorContains(t, err, "Not found.")
}

func TestGetTOTP(t *testing.T) {
	_, client := newFakeAPI(t, StatusUnlocked)
	totp, err := client.GetTOTP("id-1")
	require.NoError(t, err)
	assert.Equal(t, "123456", totp.Data)

	_, locked := newFakeAPI(t, StatusLocked)
	_, err = locked.GetTOTP("id-1")
	assert.ErrorContains(t, err, "Vault is locked.")
}

func TestFind_EscapesExpression(t *testing.T) {
	api, client := newFakeAPI(t, StatusUnlocked)
	items, err := client.Find("git lab&x=1")
	require.NoError(t, err)
	assert.Equal(t, "git lab&x=1", api.lastQuery)
	assert.Len(t, items, 2)
	assert.Equal(t, "id-2", items[1].Id)

	_, locked := newFakeAPI(t, StatusLocked)
	_, err = locked.Find("x")
	assert.ErrorContains(t, err, "Vault is locked.")
}

func TestSync(t *testing.T) {
	_, client := newFakeAPI(t, StatusUnlocked)
	assert.NoError(t, client.Sync())

	_, locked := newFakeAPI(t, StatusLocked)
	assert.ErrorContains(t, locked.Sync(), "Vault is locked.")
}

func TestLoadSecret(t *testing.T) {
	_, client := newFakeAPI(t, StatusUnlocked)
	cases := map[string]string{
		"username": "login-user", "password": "login-pass",
		"cardholderName": "Card Holder", "brand": "Visa", "number": "4111",
		"expMonth": "12", "expYear": "2030", "code": "123",
		"title": "Dr", "firstName": "Ada", "middleName": "K", "lastName": "Lovelace",
		"address1": "a1", "address2": "a2", "address3": "a3", "city": "Luzern",
		"state": "LU", "postalCode": "6000", "country": "CH", "company": "ACME",
		"email": "ada@example.com", "phone": "+41", "ssn": "756",
		"passportNumber": "P1", "licenseNumber": "L1",
	}
	for key, want := range cases {
		got, err := client.LoadSecret("id-1/" + key)
		require.NoError(t, err, key)
		assert.Equal(t, want, got, key)
	}
}

func TestLoadSecret_Errors(t *testing.T) {
	_, client := newFakeAPI(t, StatusUnlocked)

	_, err := client.LoadSecret("no-key")
	assert.ErrorContains(t, err, "invalid uri")

	_, err = client.LoadSecret("id-1/unknown")
	assert.ErrorContains(t, err, "invalid key")

	_, err = client.LoadSecret("missing/password")
	assert.ErrorContains(t, err, "Not found.")
}

func TestRequest_ServerDown(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	client := newClient(srv.URL)
	srv.Close()

	_, err := client.Status()
	assert.Error(t, err)
}

func TestRequest_InvalidJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("not json"))
	}))
	defer srv.Close()

	_, err := newClient(srv.URL).Status()
	assert.ErrorContains(t, err, "failed to parse response")
}
