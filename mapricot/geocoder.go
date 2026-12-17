// Package mapricot is a geo-golang based Mapricot geocode/reverse geocode client.
package mapricot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/codingsince1985/geo-golang"
)

const defaultURL = "https://api.mapricot.com/geocoding/v1/"

type client struct {
	key, baseURL string
	httpClient   *http.Client
}

type result struct {
	Label   string   `json:"label"`
	Lat     *float64 `json:"lat"`
	Lon     *float64 `json:"lon"`
	Address struct {
		HouseNumber string `json:"houseNumber"`
		Street      string `json:"street"`
		PostalCode  string `json:"postalCode"`
		Locality    string `json:"locality"`
		County      string `json:"county"`
		Region      string `json:"region"`
		RegionCode  string `json:"regionCode"`
		Country     string `json:"country"`
		CountryCode string `json:"countryCode"`
	} `json:"address"`
}

// Geocoder constructs a Mapricot geocoder. Use a server API key with the
// geocoding scope. Applications displaying results should provide the
// appropriate data-source credits: https://mapricot.com/docs/attribution/.
func Geocoder(key string) geo.Geocoder {
	return newClient(key, defaultURL)
}

func newClient(key, baseURL string) *client {
	return &client{
		key: key, baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: geo.DefaultTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func (c *client) Geocode(address string) (*geo.Location, error) {
	r, err := c.lookup("search", url.Values{"q": {address}})
	if err != nil || r == nil {
		return nil, err
	}
	if r.Lat == nil || r.Lon == nil {
		return nil, errors.New("mapricot: result missing coordinates")
	}
	return &geo.Location{Lat: *r.Lat, Lng: *r.Lon}, nil
}

func (c *client) ReverseGeocode(lat, lng float64) (*geo.Address, error) {
	r, err := c.lookup("reverse", url.Values{
		"lat": {strconv.FormatFloat(lat, 'f', -1, 64)},
		"lon": {strconv.FormatFloat(lng, 'f', -1, 64)},
	})
	if err != nil || r == nil {
		return nil, err
	}
	a := r.Address
	return &geo.Address{
		FormattedAddress: r.Label,
		HouseNumber:      a.HouseNumber,
		Street:           a.Street,
		Postcode:         a.PostalCode,
		City:             a.Locality,
		County:           a.County,
		State:            a.Region,
		StateCode:        a.RegionCode,
		Country:          a.Country,
		CountryCode:      strings.ToUpper(a.CountryCode),
	}, nil
}

func (c *client) lookup(path string, params url.Values) (*result, error) {
	if strings.TrimSpace(c.key) == "" {
		return nil, errors.New("mapricot: API key required")
	}
	params.Set("limit", "1")
	ctx, cancel := context.WithTimeout(context.Background(), geo.DefaultTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path+"?"+params.Encode(), nil)
	if err != nil {
		return nil, errors.New("mapricot: could not construct request")
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("User-Agent", "geo-golang/1.0")
	req.Header.Set("Accept", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, geo.ErrTimeout
		}
		return nil, errors.New("mapricot: request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		// Do not expose request URLs, keys, or raw response bodies in errors.
		return nil, fmt.Errorf("mapricot: HTTP %d", resp.StatusCode)
	}
	var data struct {
		Results []result `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, errors.New("mapricot: invalid response")
	}
	if data.Results == nil {
		return nil, errors.New("mapricot: response missing results")
	}
	if len(data.Results) == 0 {
		return nil, nil
	}
	return &data.Results[0], nil
}
