// Package weather provides an optional, keyless Open-Meteo weather and geocoding
// client that incurs zero goroutines and zero network requests unless enabled.
package weather

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/aliaxy/ondee/server/internal/config"
	"github.com/aliaxy/ondee/server/internal/protocol"
)

const (
	defaultForecastURL  = "https://api.open-meteo.com/v1/forecast"
	defaultGeocodingURL = "https://geocoding-api.open-meteo.com/v1/search"
	httpTimeout         = 8 * time.Second
	maxResponseBytes    = 1 << 20 // 1 MiB
	maxSearchResults    = 6
)

// ErrInvalidQuery indicates a missing or empty search query or coordinate payload.
var ErrInvalidQuery = errors.New("invalid weather query")

// GeoResult represents one city match returned by Open-Meteo Geocoding.
type GeoResult struct {
	Name        string  `json:"name"`
	Admin1      string  `json:"admin1,omitempty"`
	Country     string  `json:"country,omitempty"`
	CountryCode string  `json:"country_code,omitempty"`
	Lat         float64 `json:"lat"`
	Lon         float64 `json:"lon"`
}

// Client queries Open-Meteo's keyless forecast and geocoding endpoints on demand.
type Client struct {
	httpClient       *http.Client
	forecastBaseURL  string
	geocodingBaseURL string
	nowFn            func() time.Time
}

// NewClient creates a keyless Open-Meteo HTTP client with bounded timeouts.
func NewClient() *Client {
	return &Client{
		httpClient:       &http.Client{Timeout: httpTimeout},
		forecastBaseURL:  defaultForecastURL,
		geocodingBaseURL: defaultGeocodingURL,
		nowFn:            time.Now,
	}
}

// NewClientWithBaseURLs creates a Client targeting custom base URLs (used in tests).
func NewClientWithBaseURLs(forecastURL, geocodingURL string, httpClient *http.Client) *Client {
	c := NewClient()
	if forecastURL != "" {
		c.forecastBaseURL = forecastURL
	}
	if geocodingURL != "" {
		c.geocodingBaseURL = geocodingURL
	}
	if httpClient != nil {
		c.httpClient = httpClient
	}
	return c
}

type openMeteoForecastResp struct {
	Current struct {
		Temperature2m       float64 `json:"temperature_2m"`
		ApparentTemperature float64 `json:"apparent_temperature"`
		IsDay               int     `json:"is_day"`
		WeatherCode         int     `json:"weather_code"`
	} `json:"current"`
	Daily struct {
		Temperature2mMax []float64 `json:"temperature_2m_max"`
		Temperature2mMin []float64 `json:"temperature_2m_min"`
	} `json:"daily"`
}

type openMeteoGeoResp struct {
	Results []struct {
		Name        string  `json:"name"`
		Admin1      string  `json:"admin1"`
		Country     string  `json:"country"`
		CountryCode string  `json:"country_code"`
		Latitude    float64 `json:"latitude"`
		Longitude   float64 `json:"longitude"`
	} `json:"results"`
}

// Fetch retrieves current temperature, apparent temperature, day/night WMO icon,
// and daily hi/lo from Open-Meteo for the given coordinates.
func (c *Client) Fetch(ctx context.Context, lat, lon float64, unit, city string) (*protocol.WeatherInfo, error) {
	if lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		return nil, fmt.Errorf("%w: coordinates out of range", ErrInvalidQuery)
	}
	normUnit := strings.ToLower(strings.TrimSpace(unit))
	if normUnit != config.WeatherUnitF {
		normUnit = config.WeatherUnitC
	}

	u, err := url.Parse(c.forecastBaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse forecast url: %w", err)
	}
	q := u.Query()
	q.Set("latitude", strconv.FormatFloat(lat, 'f', 4, 64))
	q.Set("longitude", strconv.FormatFloat(lon, 'f', 4, 64))
	q.Set("current", "temperature_2m,apparent_temperature,is_day,weather_code")
	q.Set("daily", "temperature_2m_max,temperature_2m_min")
	q.Set("timezone", "auto")
	q.Set("forecast_days", "1")
	if normUnit == config.WeatherUnitF {
		q.Set("temperature_unit", "fahrenheit")
	}
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("build forecast request: %w", err)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch forecast: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("open-meteo forecast returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("read forecast body: %w", err)
	}

	var raw openMeteoForecastResp
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("decode forecast json: %w", err)
	}

	hi := raw.Current.Temperature2m
	lo := raw.Current.Temperature2m
	if len(raw.Daily.Temperature2mMax) > 0 {
		hi = raw.Daily.Temperature2mMax[0]
	}
	if len(raw.Daily.Temperature2mMin) > 0 {
		lo = raw.Daily.Temperature2mMin[0]
	}

	icon, cond := MapWMO(raw.Current.WeatherCode, raw.Current.IsDay != 0)
	now := c.nowFn()
	return &protocol.WeatherInfo{
		Temp:      roundOneDecimal(raw.Current.Temperature2m),
		Unit:      normUnit,
		Code:      raw.Current.WeatherCode,
		Icon:      icon,
		Condition: cond,
		Hi:        roundOneDecimal(hi),
		Lo:        roundOneDecimal(lo),
		FeelsLike: roundOneDecimal(raw.Current.ApparentTemperature),
		City:      strings.TrimSpace(city),
		FetchedAt: now.Unix(),
	}, nil
}

// SearchCity queries Open-Meteo Geocoding by city name (works even when weather.enabled is false).
func (c *Client) SearchCity(ctx context.Context, query, lang string) ([]GeoResult, error) {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: empty search query", ErrInvalidQuery)
	}

	u, err := url.Parse(c.geocodingBaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse geocoding url: %w", err)
	}
	q := u.Query()
	q.Set("name", trimmed)
	q.Set("count", strconv.Itoa(maxSearchResults))
	q.Set("format", "json")
	if l := strings.ToLower(strings.TrimSpace(lang)); l == "zh" || l == "en" {
		q.Set("language", l)
	}
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("build geocoding request: %w", err)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch geocoding: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("open-meteo geocoding returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("read geocoding body: %w", err)
	}

	var raw openMeteoGeoResp
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("decode geocoding json: %w", err)
	}

	out := make([]GeoResult, 0, len(raw.Results))
	for _, r := range raw.Results {
		out = append(out, GeoResult{
			Name:        strings.TrimSpace(r.Name),
			Admin1:      strings.TrimSpace(r.Admin1),
			Country:     strings.TrimSpace(r.Country),
			CountryCode: strings.TrimSpace(r.CountryCode),
			Lat:         roundFourDecimals(r.Latitude),
			Lon:         roundFourDecimals(r.Longitude),
		})
	}
	return out, nil
}

// MapWMO converts a WMO weather interpretation code plus Open-Meteo is_day flag
// into one of the canonical Canvas vector icon tokens and a concise condition label.
func MapWMO(code int, isDay bool) (icon, condition string) {
	switch code {
	case 0:
		if isDay {
			return "sun", "Clear"
		}
		return "moon", "Clear"
	case 1, 2:
		return "partly_cloudy", "Partly Cloudy"
	case 3:
		return "cloud", "Cloudy"
	case 45, 48:
		return "fog", "Fog"
	case 51, 53, 55, 56, 57:
		return "rain", "Drizzle"
	case 61, 63, 65, 66, 67, 80, 81, 82:
		return "rain", "Rain"
	case 71, 73, 75, 77, 85, 86:
		return "snow", "Snow"
	case 95, 96, 99:
		return "storm", "Storm"
	default:
		return "cloud", "Cloudy"
	}
}

func roundOneDecimal(v float64) float64 {
	return math.Round(v*10) / 10
}

func roundFourDecimals(v float64) float64 {
	return math.Round(v*10000) / 10000
}
