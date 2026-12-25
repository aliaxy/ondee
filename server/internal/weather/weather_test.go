package weather

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestClientFetchAndDayNightIcons(t *testing.T) {
	var isDayResp int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("latitude") != "31.2304" || r.URL.Query().Get("longitude") != "121.4737" {
			t.Errorf("unexpected coords query: %s", r.URL.RawQuery)
		}
		if isDayResp == 1 {
			_, _ = w.Write([]byte(`{
				"current":{"temperature_2m":23.46,"apparent_temperature":24.14,"is_day":1,"weather_code":0},
				"daily":{"temperature_2m_max":[27.8],"temperature_2m_min":[18.2]}
			}`))
		} else {
			_, _ = w.Write([]byte(`{
				"current":{"temperature_2m":16.2,"apparent_temperature":15.8,"is_day":0,"weather_code":0},
				"daily":{"temperature_2m_max":[24.0],"temperature_2m_min":[14.5]}
			}`))
		}
	}))
	defer srv.Close()

	c := NewClientWithBaseURLs(srv.URL, srv.URL, srv.Client())
	fixedNow := time.Unix(1735000000, 0)
	c.nowFn = func() time.Time { return fixedNow }

	isDayResp = 1
	dayInfo, err := c.Fetch(t.Context(), 31.2304, 121.4737, "c", "Shanghai")
	if err != nil {
		t.Fatalf("Fetch day: %v", err)
	}
	if dayInfo.Icon != "sun" || dayInfo.Temp != 23.5 || dayInfo.Hi != 27.8 || dayInfo.Lo != 18.2 || dayInfo.FeelsLike != 24.1 || dayInfo.City != "Shanghai" || dayInfo.FetchedAt != 1735000000 {
		t.Fatalf("unexpected day weather: %+v", dayInfo)
	}

	isDayResp = 0
	nightInfo, err := c.Fetch(t.Context(), 31.2304, 121.4737, "f", "Shanghai")
	if err != nil {
		t.Fatalf("Fetch night: %v", err)
	}
	if nightInfo.Icon != "moon" || nightInfo.Unit != "f" {
		t.Fatalf("expected moon icon & fahrenheit unit, got %+v", nightInfo)
	}
}

func TestClientSearchCity(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("name") != "Shanghai" {
			t.Errorf("unexpected search name: %s", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{
			"results":[
				{"name":"Shanghai","admin1":"Shanghai","country":"China","country_code":"CN","latitude":31.22222,"longitude":121.45806}
			]
		}`))
	}))
	defer srv.Close()

	c := NewClientWithBaseURLs(srv.URL, srv.URL, srv.Client())
	res, err := c.SearchCity(t.Context(), "Shanghai", "zh")
	if err != nil {
		t.Fatalf("SearchCity: %v", err)
	}
	if len(res) != 1 || res[0].Name != "Shanghai" || res[0].CountryCode != "CN" || res[0].Lat != 31.2222 || res[0].Lon != 121.4581 {
		t.Fatalf("unexpected geocoding results: %+v", res)
	}

	if _, err := c.SearchCity(t.Context(), "   ", "zh"); err == nil {
		t.Fatal("expected blank search query to fail")
	}
}

func TestMapWMOCoverage(t *testing.T) {
	cases := []struct {
		code  int
		isDay bool
		icon  string
	}{
		{0, true, "sun"},
		{0, false, "moon"},
		{2, true, "partly_cloudy"},
		{3, false, "cloud"},
		{45, true, "fog"},
		{61, true, "rain"},
		{73, false, "snow"},
		{95, true, "storm"},
	}
	for _, tc := range cases {
		icon, cond := MapWMO(tc.code, tc.isDay)
		if icon != tc.icon || cond == "" {
			t.Fatalf("MapWMO(%d, %v) = (%q, %q), want icon %q", tc.code, tc.isDay, icon, cond, tc.icon)
		}
	}
}

func TestBuildHourlyForecastOneHourStep(t *testing.T) {
	raw := &openMeteoForecastResp{}
	raw.Current.Time = "2026-12-25T18:00"
	raw.Hourly.Time = []string{
		"2026-12-25T17:00",
		"2026-12-25T18:00",
		"2026-12-25T19:00",
		"2026-12-25T20:00",
		"2026-12-25T21:00",
		"2026-12-25T22:00",
		"2026-12-25T23:00",
		"2026-12-26T00:00",
		"2026-12-26T01:00",
		"2026-12-26T02:00",
	}
	raw.Hourly.Temperature2m = []float64{15, 14, 13.4, 12.6, 12, 11, 10.5, 10, 9.2, 9}
	raw.Hourly.WeatherCode = []int{0, 61, 61, 3, 2, 0, 0, 0, 0, 0}
	raw.Hourly.IsDay = []int{1, 1, 0, 0, 0, 0, 0, 0, 0, 0}
	raw.Hourly.PrecipitationProbability = []int{10, 70, 60, 20, 0, 0, 0, 0, 0, 0}

	got := buildHourlyForecast(raw)
	if len(got) != 8 {
		t.Fatalf("len(hourly) = %d, want 8", len(got))
	}
	wantTimes := []string{"18:00", "19:00", "20:00", "21:00", "22:00", "23:00", "00:00", "01:00"}
	for i, wt := range wantTimes {
		if got[i].Time != wt {
			t.Fatalf("hourly[%d].Time = %q, want %q", i, got[i].Time, wt)
		}
	}
	if got[0].Icon != "rain" || got[0].Pop != 70 || got[4].Icon != "moon" {
		t.Fatalf("unexpected hourly entries: %+v", got)
	}
}
