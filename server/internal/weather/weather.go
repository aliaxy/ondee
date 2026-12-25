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
	defaultForecastURL   = "https://api.open-meteo.com/v1/forecast"
	defaultAirQualityURL = "https://air-quality-api.open-meteo.com/v1/air-quality"
	defaultGeocodingURL  = "https://geocoding-api.open-meteo.com/v1/search"
	httpTimeout          = 8 * time.Second
	aqiSubTimeout        = 4 * time.Second
	maxResponseBytes     = 1 << 20 // 1 MiB
	maxSearchResults     = 6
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

// Client queries Open-Meteo's keyless forecast, air-quality, and geocoding endpoints on demand.
type Client struct {
	httpClient        *http.Client
	forecastBaseURL   string
	airQualityBaseURL string
	geocodingBaseURL  string
	nowFn             func() time.Time
}

// NewClient creates a keyless Open-Meteo HTTP client with bounded timeouts.
func NewClient() *Client {
	return &Client{
		httpClient:        &http.Client{Timeout: httpTimeout},
		forecastBaseURL:   defaultForecastURL,
		airQualityBaseURL: defaultAirQualityURL,
		geocodingBaseURL:  defaultGeocodingURL,
		nowFn:             time.Now,
	}
}

// NewClientWithBaseURLs creates a Client targeting custom base URLs (used in tests).
func NewClientWithBaseURLs(forecastURL, geocodingURL string, httpClient *http.Client) *Client {
	c := NewClient()
	c.airQualityBaseURL = ""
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

// SetAirQualityBaseURL overrides the Open-Meteo air-quality endpoint URL (used in tests).
func (c *Client) SetAirQualityBaseURL(u string) {
	c.airQualityBaseURL = u
}

type openMeteoForecastResp struct {
	Current struct {
		Time                string  `json:"time"`
		Temperature2m       float64 `json:"temperature_2m"`
		ApparentTemperature float64 `json:"apparent_temperature"`
		RelativeHumidity2m  float64 `json:"relative_humidity_2m"`
		WindSpeed10m        float64 `json:"wind_speed_10m"`
		UVIndex             float64 `json:"uv_index"`
		IsDay               int     `json:"is_day"`
		WeatherCode         int     `json:"weather_code"`
	} `json:"current"`
	Hourly struct {
		Time                     []string  `json:"time"`
		Temperature2m            []float64 `json:"temperature_2m"`
		WeatherCode              []int     `json:"weather_code"`
		PrecipitationProbability []int     `json:"precipitation_probability"`
		IsDay                    []int     `json:"is_day"`
	} `json:"hourly"`
	Daily struct {
		Time                        []string  `json:"time"`
		Temperature2mMax            []float64 `json:"temperature_2m_max"`
		Temperature2mMin            []float64 `json:"temperature_2m_min"`
		WeatherCode                 []int     `json:"weather_code"`
		PrecipitationProbabilityMax []int     `json:"precipitation_probability_max"`
		Sunrise                     []string  `json:"sunrise"`
		Sunset                      []string  `json:"sunset"`
	} `json:"daily"`
}

type openMeteoAQIResp struct {
	Current struct {
		USAQI float64 `json:"us_aqi"`
		PM25  float64 `json:"pm2_5"`
		PM10  float64 `json:"pm10"`
	} `json:"current"`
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
	q.Set("current", "temperature_2m,apparent_temperature,relative_humidity_2m,wind_speed_10m,uv_index,is_day,weather_code")
	q.Set("hourly", "temperature_2m,weather_code,precipitation_probability,is_day")
	q.Set("daily", "temperature_2m_max,temperature_2m_min,weather_code,precipitation_probability_max,sunrise,sunset")
	q.Set("timezone", "auto")
	q.Set("forecast_days", "4")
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
	info := &protocol.WeatherInfo{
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
		Humidity:  int(math.Round(raw.Current.RelativeHumidity2m)),
		WindSpeed: roundOneDecimal(raw.Current.WindSpeed10m),
		UVIndex:   roundOneDecimal(raw.Current.UVIndex),
	}
	if len(raw.Daily.Sunrise) > 0 {
		info.Sunrise = extractHHMM(raw.Daily.Sunrise[0])
	}
	if len(raw.Daily.Sunset) > 0 {
		info.Sunset = extractHHMM(raw.Daily.Sunset[0])
	}
	info.Hourly = buildHourlyForecast(&raw)
	info.Daily = buildDailyForecast(&raw)

	if c.airQualityBaseURL != "" {
		aqiCtx, cancel := context.WithTimeout(ctx, aqiSubTimeout)
		if aqi, pm25, pm10, ok := c.fetchAirQuality(aqiCtx, lat, lon); ok {
			info.AQI = aqi
			info.AQILabel = MapUSAQI(aqi)
			info.PM25 = roundOneDecimal(pm25)
			info.PM10 = roundOneDecimal(pm10)
		}
		cancel()
	}
	return info, nil
}

func (c *Client) fetchAirQuality(ctx context.Context, lat, lon float64) (aqi int, pm25, pm10 float64, ok bool) {
	u, err := url.Parse(c.airQualityBaseURL)
	if err != nil {
		return 0, 0, 0, false
	}
	q := u.Query()
	q.Set("latitude", strconv.FormatFloat(lat, 'f', 4, 64))
	q.Set("longitude", strconv.FormatFloat(lon, 'f', 4, 64))
	q.Set("current", "us_aqi,pm2_5,pm10")
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), http.NoBody)
	if err != nil {
		return 0, 0, 0, false
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, 0, 0, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, 0, 0, false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return 0, 0, 0, false
	}
	var raw openMeteoAQIResp
	if err := json.Unmarshal(body, &raw); err != nil {
		return 0, 0, 0, false
	}
	v := int(math.Round(raw.Current.USAQI))
	if v <= 0 && raw.Current.PM25 <= 0 && raw.Current.PM10 <= 0 {
		return 0, 0, 0, false
	}
	return max(v, 0), max(raw.Current.PM25, 0), max(raw.Current.PM10, 0), true
}

func extractHHMM(iso string) string {
	idx := strings.IndexByte(iso, 'T')
	if idx < 0 || idx+6 > len(iso) {
		return ""
	}
	return iso[idx+1 : idx+6]
}

func buildHourlyForecast(raw *openMeteoForecastResp) []protocol.WeatherHour {
	n := min(len(raw.Hourly.Time), len(raw.Hourly.Temperature2m))
	if n == 0 {
		return nil
	}
	curTime := raw.Current.Time
	start := 0
	if curTime != "" {
		for i := range n {
			if raw.Hourly.Time[i] >= curTime {
				start = i
				break
			}
		}
	}
	// Sample up to 8 upcoming slots at 1-hour intervals for an Apple Weather hourly strip.
	const maxSlots = 8
	const step = 1
	out := make([]protocol.WeatherHour, 0, maxSlots)
	for i := start; i < n && len(out) < maxSlots; i += step {
		code := 0
		if i < len(raw.Hourly.WeatherCode) {
			code = raw.Hourly.WeatherCode[i]
		}
		isDay := true
		if i < len(raw.Hourly.IsDay) {
			isDay = raw.Hourly.IsDay[i] != 0
		}
		pop := 0
		if i < len(raw.Hourly.PrecipitationProbability) {
			pop = max(raw.Hourly.PrecipitationProbability[i], 0)
		}
		icon, _ := MapWMO(code, isDay)
		hh := extractHHMM(raw.Hourly.Time[i])
		if hh == "" {
			hh = raw.Hourly.Time[i]
		}
		out = append(out, protocol.WeatherHour{
			Time: hh,
			Temp: roundOneDecimal(raw.Hourly.Temperature2m[i]),
			Icon: icon,
			Pop:  pop,
		})
	}
	return out
}

func buildDailyForecast(raw *openMeteoForecastResp) []protocol.WeatherDay {
	n := min(len(raw.Daily.Time), min(len(raw.Daily.Temperature2mMax), len(raw.Daily.Temperature2mMin)))
	if n == 0 {
		return nil
	}
	if n > 4 {
		n = 4
	}
	out := make([]protocol.WeatherDay, 0, n)
	for i := range n {
		code := 0
		if i < len(raw.Daily.WeatherCode) {
			code = raw.Daily.WeatherCode[i]
		}
		pop := 0
		if i < len(raw.Daily.PrecipitationProbabilityMax) {
			pop = max(raw.Daily.PrecipitationProbabilityMax[i], 0)
		}
		icon, _ := MapWMO(code, true)
		out = append(out, protocol.WeatherDay{
			Date: raw.Daily.Time[i],
			Hi:   roundOneDecimal(raw.Daily.Temperature2mMax[i]),
			Lo:   roundOneDecimal(raw.Daily.Temperature2mMin[i]),
			Icon: icon,
			Pop:  pop,
		})
	}
	return out
}

// MapUSAQI maps a US EPA Air Quality Index score to a concise standard label.
func MapUSAQI(aqi int) string {
	switch {
	case aqi <= 50:
		return "Good"
	case aqi <= 100:
		return "Moderate"
	case aqi <= 150:
		return "Sensitive"
	case aqi <= 200:
		return "Unhealthy"
	case aqi <= 300:
		return "Very Unhealthy"
	default:
		return "Hazardous"
	}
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
