package weather

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ckbrewer33/hearth/internal/apitest"
	"github.com/ckbrewer33/hearth/internal/settings"
)

// fakeOpenMeteo answers like Open-Meteo, and can be told to fail.
type fakeOpenMeteo struct {
	calls   atomic.Int32
	failing atomic.Bool
	lastURL atomic.Value
}

func (f *fakeOpenMeteo) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.calls.Add(1)
	f.lastURL.Store(r.URL.String())
	if f.failing.Load() {
		http.Error(w, "down", http.StatusServiceUnavailable)
		return
	}
	switch r.URL.Path {
	case "/forecast":
		w.Write([]byte(`{
			"current": {"time": "2026-12-04T16:00", "temperature_2m": 40.6, "weather_code": 2, "is_day": 1},
			"daily": {
				"time": ["2026-12-04", "2026-12-05", "2026-12-06", "2026-12-07", "2026-12-08", "2026-12-09"],
				"weather_code": [2, 61, 3, 0, 71, 95],
				"temperature_2m_max": [46.2, 44, 39, 42, 48, 51],
				"temperature_2m_min": [33.4, 31, 30, 29, 34, 36]
			}
		}`))
	case "/search":
		if r.URL.Query().Get("name") == "nowhere" {
			w.Write([]byte(`{"generationtime_ms": 0.5}`)) // Open-Meteo omits "results" when nothing matches
			return
		}
		w.Write([]byte(`{"results": [{"name": "Springfield", "admin1": "Illinois", "country": "United States", "latitude": 39.8, "longitude": -89.64}]}`))
	default:
		http.NotFound(w, r)
	}
}

func setup(t *testing.T) (http.Handler, *fakeOpenMeteo, *time.Time) {
	t.Helper()
	fake := &fakeOpenMeteo{}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)

	conn := apitest.Open(t)
	store := settings.New(conn)
	m := New(store)
	m.forecastURL = srv.URL + "/forecast"
	m.geocodeURL = srv.URL + "/search"
	clock := time.Date(2026, 12, 4, 16, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return clock }
	return apitest.Serve(t, conn, store, m), fake, &clock
}

func TestNotConfiguredUntilALocationIsSet(t *testing.T) {
	api, fake, _ := setup(t)
	got := apitest.Decode[Forecast](t, apitest.Expect(t, api, 200, "GET", "/api/weather", ""))
	if got.Configured || fake.calls.Load() != 0 {
		t.Fatalf("got %+v after %d calls", got, fake.calls.Load())
	}
}

func TestForecast(t *testing.T) {
	api, fake, _ := setup(t)
	apitest.Expect(t, api, 200, "PUT", "/api/weather/location",
		`{"name":"Springfield","latitude":39.8,"longitude":-89.64,"units":"fahrenheit"}`)

	f := apitest.Decode[Forecast](t, apitest.Expect(t, api, 200, "GET", "/api/weather", ""))
	if !f.Configured || f.Now.Temp != 41 || f.Now.Condition != "partly" || f.Today.High != 46 || f.Today.Low != 33 {
		t.Fatalf("now/today wrong: %+v %+v %+v", f, f.Now, f.Today)
	}
	if len(f.Days) != 5 || f.Days[0].Date != "2026-12-05" || f.Days[0].Condition != "rain" || f.Days[4].Condition != "storm" {
		t.Fatalf("days wrong: %+v", f.Days)
	}
	if u := fake.lastURL.Load().(string); !strings.Contains(u, "temperature_unit=fahrenheit") || !strings.Contains(u, "latitude=39.8") {
		t.Fatalf("request was %s", u)
	}
}

func TestForecastIsCachedThenServedStaleWhenTheFetchFails(t *testing.T) {
	api, fake, clock := setup(t)
	apitest.Expect(t, api, 200, "PUT", "/api/weather/location",
		`{"name":"Springfield","latitude":39.8,"longitude":-89.64,"units":"celsius"}`)

	apitest.Expect(t, api, 200, "GET", "/api/weather", "")
	apitest.Expect(t, api, 200, "GET", "/api/weather", "")
	if n := fake.calls.Load(); n != 1 {
		t.Fatalf("fresh forecast fetched %d times, want 1", n)
	}

	*clock = clock.Add(20 * time.Minute)
	fake.failing.Store(true)
	f := apitest.Decode[Forecast](t, apitest.Expect(t, api, 200, "GET", "/api/weather", ""))
	if !f.Stale || f.Now == nil {
		t.Fatalf("want a stale forecast, got %+v", f)
	}
}

func TestFirstFetchFailing(t *testing.T) {
	api, fake, _ := setup(t)
	fake.failing.Store(true)
	apitest.Expect(t, api, 200, "PUT", "/api/weather/location",
		`{"name":"Springfield","latitude":39.8,"longitude":-89.64,"units":"celsius"}`)
	apitest.Expect(t, api, http.StatusBadGateway, "GET", "/api/weather", "")
}

func TestPlaceSearch(t *testing.T) {
	api, _, _ := setup(t)
	places := apitest.Decode[[]Place](t, apitest.Expect(t, api, 200, "GET", "/api/weather/places?q=spring", ""))
	if len(places) != 1 || places[0].Region != "Illinois" {
		t.Fatalf("places %+v", places)
	}
	none := apitest.Decode[[]Place](t, apitest.Expect(t, api, 200, "GET", "/api/weather/places?q=nowhere", ""))
	if len(none) != 0 {
		t.Fatalf("want no places, got %+v", none)
	}
}

func TestBadLocations(t *testing.T) {
	api, _, _ := setup(t)
	for _, body := range []string{
		`{"name":"","latitude":1,"longitude":1,"units":"celsius"}`,
		`{"name":"x","latitude":91,"longitude":1,"units":"celsius"}`,
		`{"name":"x","latitude":1,"longitude":1,"units":"kelvin"}`,
	} {
		apitest.Expect(t, api, 400, "PUT", "/api/weather/location", body)
	}
}
