package bitwarden

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

type fakeAPI struct {
	status    Status
	password  string
	unlocks   int
	lastPath  string
	lastQuery string
}

func newFakeAPI(t *testing.T, status Status) (*fakeAPI, *Client) {
	t.Helper()
	api := &fakeAPI{status: status, password: "correct"}
	srv := httptest.NewServer(api.handler())
	t.Cleanup(srv.Close)
	return api, newClient(srv.URL)
}

func (f *fakeAPI) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /status", func(w http.ResponseWriter, r *http.Request) {
		reply(w, map[string]any{"success": true, "data": map[string]any{"template": map[string]any{"status": f.status}}})
	})
	mux.HandleFunc("POST /unlock", func(w http.ResponseWriter, r *http.Request) {
		f.unlocks++
		var req struct {
			Password string `json:"password"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Password != f.password {
			reply(w, map[string]any{"success": false, "message": "Invalid master password."})
			return
		}
		f.status = StatusUnlocked
		reply(w, map[string]any{"success": true})
	})
	mux.HandleFunc("GET /object/fingerprint/me", func(w http.ResponseWriter, r *http.Request) {
		f.guarded(w, map[string]any{"success": true})
	})
	mux.HandleFunc("POST /sync", func(w http.ResponseWriter, r *http.Request) {
		f.guarded(w, map[string]any{"success": true})
	})
	mux.HandleFunc("GET /list/object/items", func(w http.ResponseWriter, r *http.Request) {
		f.lastQuery = r.URL.Query().Get("search")
		f.guarded(w, map[string]any{"success": true, "data": map[string]any{"data": []any{
			map[string]any{"id": "id-1", "name": "first"},
			map[string]any{"id": "id-2", "name": "second"},
		}}})
	})
	mux.HandleFunc("GET /object/item/{id}", func(w http.ResponseWriter, r *http.Request) {
		f.lastPath = r.PathValue("id")
		if f.lastPath == "missing" {
			reply(w, map[string]any{"success": false, "message": "Not found."})
			return
		}
		f.guarded(w, map[string]any{"success": true, "data": fixtureItem()})
	})
	mux.HandleFunc("GET /object/totp/{id}", func(w http.ResponseWriter, r *http.Request) {
		f.guarded(w, map[string]any{"success": true, "data": map[string]any{"object": "string", "data": "123456"}})
	})
	return mux
}

func (f *fakeAPI) guarded(w http.ResponseWriter, payload any) {
	if f.status != StatusUnlocked {
		reply(w, map[string]any{"success": false, "message": "Vault is locked."})
		return
	}
	reply(w, payload)
}

func reply(w http.ResponseWriter, payload any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(payload)
}

func fixtureItem() map[string]any {
	return map[string]any{
		"id":   "id-1",
		"name": "fixture",
		"login": map[string]any{
			"username": "login-user",
			"password": "login-pass",
		},
		"card": map[string]any{
			"cardholderName": "Card Holder", "brand": "Visa", "number": "4111",
			"expMonth": "12", "expYear": "2030", "code": "123",
		},
		"identity": map[string]any{
			"title": "Dr", "firstName": "Ada", "middleName": "K", "lastName": "Lovelace",
			"address1": "a1", "address2": "a2", "address3": "a3", "city": "Luzern",
			"state": "LU", "postalCode": "6000", "country": "CH", "company": "ACME",
			"email": "ada@example.com", "phone": "+41", "ssn": "756", "username": "identity-user",
			"passportNumber": "P1", "licenseNumber": "L1",
		},
		"fields": []any{map[string]any{"name": "api-key", "value": "abc", "type": 0}},
	}
}

func newUnstartedServer(ln net.Listener, api *fakeAPI) *httptest.Server {
	srv := httptest.NewUnstartedServer(api.handler())
	_ = srv.Listener.Close()
	srv.Listener = ln
	srv.Start()
	return srv
}
