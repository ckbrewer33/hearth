// Package weather shows the current conditions and the next five days, from
// Open-Meteo (free for non-commercial use, no API key; data CC BY 4.0).
//
// The server fetches the forecast, never the wall, and keeps it for
// 15 minutes, so however many screens are open, Open-Meteo sees about 100
// requests a day. If a fetch fails, the last forecast is served marked stale.
//
// API:
//
//	GET    /api/weather              the forecast, or {"configured": false}
//	GET    /api/weather/places?q=    search for a place by name
//	PUT    /api/weather/location     {"name", "latitude", "longitude", "units": "fahrenheit"|"celsius"}
//	DELETE /api/weather/location
package weather

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"math"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/ckbrewer33/hearth/internal/httpx"
	"github.com/ckbrewer33/hearth/internal/module"
	"github.com/ckbrewer33/hearth/internal/settings"
)

const (
	settingKey = "weather.location"
	freshFor   = 15 * time.Minute
)

type Location struct {
	Name      string  `json:"name"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Units     string  `json:"units"` // "fahrenheit" or "celsius"
}

// Forecast is what the wall shows. Condition is one of the icon names the
// web app knows: sun, moon, partly, cloud, fog, rain, snow, storm.
type Forecast struct {
	Configured bool      `json:"configured"`
	Location   *Location `json:"location,omitempty"`
	Now        *Now      `json:"now,omitempty"`
	Today      *Range    `json:"today,omitempty"`
	Days       []Day     `json:"days,omitempty"`
	FetchedAt  time.Time `json:"fetchedAt,omitzero"`
	// Stale is true when the latest fetch failed and this is an older forecast.
	Stale bool `json:"stale,omitempty"`
}

type Now struct {
	Temp      int    `json:"temp"`
	Condition string `json:"condition"`
	Summary   string `json:"summary"`
}

type Range struct {
	High int `json:"high"`
	Low  int `json:"low"`
}

type Day struct {
	Date      string `json:"date"` // YYYY-MM-DD, the location's local date
	Condition string `json:"condition"`
	High      int    `json:"high"`
	Low       int    `json:"low"`
}

type Module struct {
	settings    *settings.Store
	client      *http.Client
	forecastURL string
	geocodeURL  string
	now         func() time.Time

	mu    sync.Mutex
	cache *cached
}

type cached struct {
	location  Location
	forecast  Forecast
	fetchedAt time.Time
}

func New(s *settings.Store) *Module {
	return &Module{
		settings:    s,
		client:      &http.Client{Timeout: 10 * time.Second},
		forecastURL: "https://api.open-meteo.com/v1/forecast",
		geocodeURL:  "https://geocoding-api.open-meteo.com/v1/search",
		now:         time.Now,
	}
}

func (m *Module) Name() string      { return "weather" }
func (m *Module) Migrations() fs.FS { return module.NoTables } // its one setting lives in the settings store

func (m *Module) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/weather", m.handleForecast)
	mux.HandleFunc("GET /api/weather/places", m.handlePlaces)
	mux.HandleFunc("PUT /api/weather/location", m.handleSetLocation)
	mux.HandleFunc("DELETE /api/weather/location", m.handleClearLocation)
}

// ---- handlers ----

func (m *Module) handleForecast(w http.ResponseWriter, r *http.Request) {
	var loc Location
	found, err := m.settings.Get(settingKey, &loc)
	if err != nil {
		httpx.InternalError(w, "weather", err)
		return
	}
	if !found {
		httpx.JSON(w, http.StatusOK, Forecast{Configured: false})
		return
	}

	forecast, err := m.forecast(r.Context(), loc)
	if err != nil {
		httpx.Error(w, http.StatusBadGateway, "couldn't get the weather: "+err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, forecast)
}

func (m *Module) handlePlaces(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(q) < 2 {
		httpx.JSON(w, http.StatusOK, []Place{})
		return
	}
	places, err := m.searchPlaces(r.Context(), q)
	if err != nil {
		httpx.Error(w, http.StatusBadGateway, "couldn't search places: "+err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, places)
}

func (m *Module) handleSetLocation(w http.ResponseWriter, r *http.Request) {
	var loc Location
	if !httpx.Decode(w, r, &loc) {
		return
	}
	loc.Name = strings.TrimSpace(loc.Name)
	switch {
	case loc.Name == "" || len(loc.Name) > 120:
		httpx.Error(w, http.StatusBadRequest, "name is required")
		return
	case math.Abs(loc.Latitude) > 90 || math.Abs(loc.Longitude) > 180:
		httpx.Error(w, http.StatusBadRequest, "latitude or longitude is out of range")
		return
	case loc.Units != "fahrenheit" && loc.Units != "celsius":
		httpx.Error(w, http.StatusBadRequest, `units must be "fahrenheit" or "celsius"`)
		return
	}
	if err := m.settings.Set(settingKey, loc); err != nil {
		httpx.InternalError(w, "weather", err)
		return
	}
	httpx.JSON(w, http.StatusOK, loc)
}

func (m *Module) handleClearLocation(w http.ResponseWriter, r *http.Request) {
	if err := m.settings.Delete(settingKey); err != nil {
		httpx.InternalError(w, "weather", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- forecast ----

// forecast returns a cached forecast if it's fresh, otherwise fetches a new
// one, falling back to the cached one (marked stale) if the fetch fails.
func (m *Module) forecast(ctx context.Context, loc Location) (Forecast, error) {
	m.mu.Lock()
	defer m.mu.Unlock() // one fetch at a time; other requests wait for its result

	if m.cache != nil && m.cache.location == loc && m.now().Sub(m.cache.fetchedAt) < freshFor {
		return m.cache.forecast, nil
	}

	fresh, err := m.fetch(ctx, loc)
	if err != nil {
		if m.cache != nil && m.cache.location == loc {
			stale := m.cache.forecast
			stale.Stale = true
			return stale, nil
		}
		return Forecast{}, err
	}
	m.cache = &cached{location: loc, forecast: fresh, fetchedAt: fresh.FetchedAt}
	return fresh, nil
}

func (m *Module) fetch(ctx context.Context, loc Location) (Forecast, error) {
	q := url.Values{
		"latitude":         {fmt.Sprint(loc.Latitude)},
		"longitude":        {fmt.Sprint(loc.Longitude)},
		"current":          {"temperature_2m,weather_code,is_day"},
		"daily":            {"weather_code,temperature_2m_max,temperature_2m_min"},
		"temperature_unit": {loc.Units},
		"timezone":         {"auto"},
		"forecast_days":    {"6"},
	}
	var body struct {
		Current struct {
			Temperature float64 `json:"temperature_2m"`
			WeatherCode int     `json:"weather_code"`
			IsDay       int     `json:"is_day"`
		} `json:"current"`
		Daily struct {
			Time        []string  `json:"time"`
			WeatherCode []int     `json:"weather_code"`
			High        []float64 `json:"temperature_2m_max"`
			Low         []float64 `json:"temperature_2m_min"`
		} `json:"daily"`
	}
	if err := m.getJSON(ctx, m.forecastURL+"?"+q.Encode(), &body); err != nil {
		return Forecast{}, err
	}

	d := body.Daily
	n := len(d.Time)
	if n == 0 || len(d.WeatherCode) != n || len(d.High) != n || len(d.Low) != n {
		return Forecast{}, fmt.Errorf("unexpected forecast shape")
	}

	condition, summary := describe(body.Current.WeatherCode, body.Current.IsDay == 1)
	f := Forecast{
		Configured: true,
		Location:   &loc,
		Now:        &Now{Temp: round(body.Current.Temperature), Condition: condition, Summary: summary},
		Today:      &Range{High: round(d.High[0]), Low: round(d.Low[0])},
		FetchedAt:  m.now().UTC(),
	}
	for i := 1; i < n; i++ { // day 0 is today, shown above
		c, _ := describe(d.WeatherCode[i], true)
		f.Days = append(f.Days, Day{Date: d.Time[i], Condition: c, High: round(d.High[i]), Low: round(d.Low[i])})
	}
	return f, nil
}

// ---- place search ----

type Place struct {
	Name      string  `json:"name"`
	Region    string  `json:"region"`
	Country   string  `json:"country"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

func (m *Module) searchPlaces(ctx context.Context, q string) ([]Place, error) {
	var body struct {
		Results []struct {
			Name      string  `json:"name"`
			Admin1    string  `json:"admin1"`
			Country   string  `json:"country"`
			Latitude  float64 `json:"latitude"`
			Longitude float64 `json:"longitude"`
		} `json:"results"`
	}
	params := url.Values{"name": {q}, "count": {"8"}, "language": {"en"}, "format": {"json"}}
	if err := m.getJSON(ctx, m.geocodeURL+"?"+params.Encode(), &body); err != nil {
		return nil, err
	}
	places := []Place{}
	for _, r := range body.Results {
		places = append(places, Place{Name: r.Name, Region: r.Admin1, Country: r.Country, Latitude: r.Latitude, Longitude: r.Longitude})
	}
	return places, nil
}

func (m *Module) getJSON(ctx context.Context, u string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	res, err := m.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("open-meteo answered %s", res.Status)
	}
	return json.NewDecoder(res.Body).Decode(dst)
}

// ---- helpers ----

// describe turns a WMO weather code into an icon name and a few words.
// https://open-meteo.com/en/docs#weather_variable_documentation
func describe(code int, day bool) (condition, summary string) {
	switch code {
	case 0:
		if !day {
			return "moon", "Clear"
		}
		return "sun", "Sunny"
	case 1:
		if !day {
			return "moon", "Mostly clear"
		}
		return "sun", "Mostly sunny"
	case 2:
		return "partly", "Partly cloudy"
	case 3:
		return "cloud", "Cloudy"
	case 45, 48:
		return "fog", "Fog"
	case 51, 53, 55:
		return "rain", "Drizzle"
	case 56, 57, 66, 67:
		return "rain", "Freezing rain"
	case 61, 63, 65:
		return "rain", "Rain"
	case 80, 81, 82:
		return "rain", "Showers"
	case 71, 73, 75, 77:
		return "snow", "Snow"
	case 85, 86:
		return "snow", "Snow showers"
	case 95, 96, 99:
		return "storm", "Thunderstorms"
	}
	return "cloud", "Unknown"
}

func round(f float64) int { return int(math.Round(f)) }
