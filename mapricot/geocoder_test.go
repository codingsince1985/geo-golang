package mapricot

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/codingsince1985/geo-golang"
)

const fixture = `{"attribution":[{"source":"openaddresses","text":"OpenAddresses","url":"https://openaddresses.io"}],"results":[{"lat":45.52,"lon":-122.67,"label":"123 Test St, Portland, OR, USA","address":{"houseNumber":"123","street":"Test St","postalCode":"97204","locality":"Portland","county":"Multnomah","region":"Oregon","regionCode":"OR","country":"United States","countryCode":"US"}}]}`

func TestGeocode(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/search" || r.URL.Query().Get("q") != "123 Test & Main" || r.URL.Query().Get("limit") != "1" || r.Header.Get("Authorization") != "Bearer test-key" || strings.Contains(r.URL.RawQuery, "test-key") {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
		}
		fmt.Fprint(w, fixture)
	}))
	defer s.Close()
	loc, err := newClient("test-key", s.URL+"/").Geocode("123 Test & Main")
	if err != nil || loc == nil || loc.Lat != 45.52 || loc.Lng != -122.67 {
		t.Fatalf("location=%+v err=%v", loc, err)
	}
}

func TestReverseGeocode(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/reverse" || r.URL.Query().Get("lat") != "45.52" || r.URL.Query().Get("lon") != "-122.67" || r.URL.Query().Get("limit") != "1" || r.Header.Get("Authorization") != "Bearer reverse-key" {
			t.Errorf("unexpected reverse request: %s", r.URL)
		}
		fmt.Fprint(w, fixture)
	}))
	defer s.Close()
	got, err := newClient("reverse-key", s.URL+"/").ReverseGeocode(45.52, -122.67)
	want := geo.Address{FormattedAddress: "123 Test St, Portland, OR, USA", HouseNumber: "123", Street: "Test St", Postcode: "97204", City: "Portland", County: "Multnomah", State: "Oregon", StateCode: "OR", Country: "United States", CountryCode: "US"}
	if err != nil || got == nil || *got != want {
		t.Fatalf("address=%+v err=%v", got, err)
	}
}

func TestEmptyAndErrors(t *testing.T) {
	for _, tt := range []struct {
		name    string
		code    int
		body    string
		wantErr bool
	}{
		{"empty", 200, `{"results":[]}`, false},
		{"unauthorized", 401, `{"error":{"message":"test-key"}}`, true},
		{"quota", 429, `{}`, true},
		{"server", 503, `{}`, true},
		{"malformed", 200, `{`, true},
		{"missing-results", 200, `{}`, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.code)
				fmt.Fprint(w, tt.body)
			}))
			defer s.Close()
			c := newClient("test-key", s.URL+"/")
			loc, err := c.Geocode("test")
			if loc != nil || (err != nil) != tt.wantErr || (err != nil && strings.Contains(err.Error(), "test-key")) {
				t.Fatalf("location=%+v err=%v", loc, err)
			}
			addr, err := c.ReverseGeocode(0, 0)
			if addr != nil || (err != nil) != tt.wantErr {
				t.Fatalf("address=%+v err=%v", addr, err)
			}
		})
	}
}

func TestNoRedirect(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("authenticated redirect was followed")
	}))
	defer target.Close()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer s.Close()
	if _, err := newClient("test-key", s.URL+"/").Geocode("test"); err == nil {
		t.Fatal("expected redirect error")
	}
}

func TestTimeout(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer s.Close()
	c := newClient("test-key", s.URL+"/")
	c.httpClient.Timeout = 20 * time.Millisecond
	if _, err := c.Geocode("test"); !errors.Is(err, geo.ErrTimeout) {
		t.Fatalf("expected timeout, got %v", err)
	}
}

func TestMissingKey(t *testing.T) {
	if _, err := Geocoder("").Geocode("test"); err == nil {
		t.Fatal("expected missing key error")
	}
}
