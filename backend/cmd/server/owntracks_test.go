package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/wheresfrank/openfamily/backend/internal/auth"
	"github.com/wheresfrank/openfamily/backend/internal/handlers"
	mid "github.com/wheresfrank/openfamily/backend/internal/middleware"
	"github.com/wheresfrank/openfamily/backend/internal/sms"
)

func TestOwnTracksRequiresBasicAuth(t *testing.T) {
	r := chi.NewRouter()
	registerIngestRoutes(r, &handlers.Server{})
	for _, tc := range []struct {
		name, authorization, deviceHeader, query string
	}{
		{name: "missing"},
		{name: "bearer", authorization: "Bearer unsupported"},
		{name: "malformed Basic", authorization: "Basic !!!"},
		{name: "invalid UUID", authorization: "Basic bm90LWEtdXVpZDpmaXh0dXJl"},
		{name: "native header", deviceHeader: "11111111-1111-1111-1111-111111111111.fixture"},
		{name: "query", query: "?username=11111111-1111-1111-1111-111111111111&password=fixture"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/owntracks"+tc.query, nil)
			req.Header.Set("Authorization", tc.authorization)
			req.Header.Set(mid.DeviceKeyHeader, tc.deviceHeader)
			req.Header.Set("X-Limit-U", "11111111-1111-1111-1111-111111111111")
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != http.StatusUnauthorized || !strings.HasPrefix(w.Header().Get("WWW-Authenticate"), "Basic ") {
				t.Fatalf("got %d with challenge %q, want 401 Basic", w.Code, w.Header().Get("WWW-Authenticate"))
			}
		})
	}
}

// Use a migrated, disposable OpenFamily database (with PostGIS and TimescaleDB).
func TestOwnTracksLocationIngest(t *testing.T) {
	dsn := os.Getenv("OPENFAMILY_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("OPENFAMILY_TEST_DATABASE_URL not configured")
	}
	ctx := t.Context()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	fixture := func() (userID, deviceID, key string) {
		t.Helper()
		key, err := mid.GenerateDeviceIngestKey()
		if err != nil {
			t.Fatal(err)
		}
		err = pool.QueryRow(ctx, `INSERT INTO users (email, name, password_hash)
			VALUES (gen_random_uuid()::text || '@example.test', 'OwnTracks test', 'unused') RETURNING id`).Scan(&userID)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if _, err := pool.Exec(cleanup, `DELETE FROM audit_log WHERE user_id = $1`, userID); err != nil {
				t.Error(err)
			}
			if _, err := pool.Exec(cleanup, `DELETE FROM users WHERE id = $1`, userID); err != nil {
				t.Error(err)
			}
		})
		err = pool.QueryRow(ctx, `INSERT INTO devices (user_id, platform, ingest_key_hash)
			VALUES ($1, 'android', $2) RETURNING id`, userID, mid.EncodeIngestKeyHash(mid.HashDeviceIngestKey(key))).Scan(&deviceID)
		if err != nil {
			t.Fatal(err)
		}
		return userID, deviceID, key
	}
	user, device, key := fixture()
	otherUser, otherDevice, otherKey := fixture()
	tm := auth.NewTokenManager("test-only-signing-secret", time.Minute, time.Hour)
	srv := handlers.New(pool, tm, nil)
	srv.LocationLimit = sms.NewLimiter()
	r := chi.NewRouter()
	registerIngestRoutes(r, srv)

	post := func(path, id, password, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if id != "" {
			req.SetBasicAuth(id, password)
		} else if password != "" {
			req.Header.Set("Authorization", "Bearer "+password)
		} else {
			req.Header.Set(mid.DeviceKeyHeader, device+"."+key)
		}
		req.Header.Set("X-Limit-U", otherUser)
		req.Header.Set("X-Limit-D", otherDevice)
		req.Header.Set("X-Limit-TID", "ZZ")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	fix := func(ts int64, lat int) string {
		return fmt.Sprintf(`{"_type":"location","lat":%d,"lon":0,"tst":%d,"acc":0,"alt":-3,"vel":36,"cog":72,"batt":85,"tid":"ZZ","device_id":%q,"user_id":%q,"source":"untrusted"}`, lat, ts, otherDevice, otherUser)
	}
	stamp := time.Now().Add(-time.Minute).Unix()
	assertStatus := func(w *httptest.ResponseRecorder, status int, body string) {
		t.Helper()
		if w.Code != status || (body != "" && strings.TrimSpace(w.Body.String()) != body) {
			t.Fatalf("got %d %s, want %d %s", w.Code, w.Body, status, body)
		}
	}
	token, err := tm.IssueAccess(user, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	assertStatus(post("/owntracks", "", token, fix(stamp, 0)), 401, "")
	assertStatus(post("/owntracks", "", "", fix(stamp, 0)), 401, "")
	assertStatus(post("/owntracks", device, otherKey, fix(stamp, 0)), 401, "")
	assertStatus(post("/owntracks", otherDevice, key, fix(stamp, 0)), 401, "")
	assertStatus(post("/locations", device, key, fix(stamp, 0)), 401, "")

	for _, body := range []string{
		strings.Replace(fix(stamp, 0), `"_type":"location"`, `"_type":"transition"`, 1),
		strings.Replace(fix(stamp, 0), `"lat":0,`, "", 1),
		strings.Replace(fix(stamp, 0), `"lon":0,`, "", 1),
		strings.Replace(fix(stamp, 0), `"lat":0`, `"lat":null`, 1),
		strings.Replace(fix(stamp, 0), `"lat":0`, `"lat":"0"`, 1),
		`{"_type":"location","lat":0,"lon":0}`,
		`{"_type":"location","lat":0,"lon":0,"tst":0}`,
		`{"_type":"location","lat":0,"lon":0,"tst":-1}`,
		fmt.Sprintf(`{"_type":"location","lat":0,"lon":0,"tst":"%d"}`, stamp),
		`{"_type":"location","lat":0,"lon":0,"tst":null}`,
		fmt.Sprintf(`{"_type":"location","lat":0,"lon":0,"tst":%d.5}`, stamp),
		`{"_type":"location","lat":0,"lon":0,"tst":9223372036854775808}`,
		`{"_type":"location","lat":0,"lon":0,"tst":9223372036854775807}`,
		strings.Replace(fix(stamp, 0), `"lat":0`, `"lat":1,"lat":0`, 1),
		strings.Replace(fix(stamp, 0), `"lat":0`, `"LAT":1,"lat":0`, 1),
		strings.Replace(fix(stamp, 0), `"lat":0`, `"LAT":0`, 1),
		`[` + fix(stamp, 0) + `]`,
		fix(stamp, 0) + `{}`,
		fix(stamp, 91),
		fix(stamp-3600, 0),
		fix(stamp+3600, 0),
	} {
		w := post("/owntracks", device, key, body)
		if w.Code != 400 {
			t.Fatalf("invalid payload %s got %d %s", body, w.Code, w.Body)
		}
	}
	assertStatus(post("/owntracks", device, key, fix(stamp, 0)+strings.Repeat(" ", 64<<10)), 413, "")
	w := post("/owntracks", device, key, fix(stamp, 0))
	assertStatus(w, 200, "[]")
	if got := w.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	assertStatus(post("/owntracks", device, key, fix(stamp, 1)), 200, "[]")   // duplicate
	assertStatus(post("/owntracks", device, key, fix(stamp-1, 1)), 200, "[]") // out of order
	stationary := strings.Replace(fix(stamp+1, 0), `"batt":85`, `"batt":42`, 1)
	assertStatus(post("/owntracks", device, key, stationary), 200, "[]")

	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM locations WHERE device_id IN ($1, $2)`, device, otherDevice).Scan(&n); err != nil || n != 1 {
		t.Fatalf("history count = %d, err = %v, want 1", n, err)
	}
	var ts time.Time
	var lat, lon, acc, alt, speed, heading, battery float64
	var source string
	if err := pool.QueryRow(ctx, `SELECT ts, ST_Y(geom), ST_X(geom), accuracy_meters, altitude_meters, speed_mps, heading_deg, battery_pct, source
		FROM locations WHERE device_id = $1`, device).Scan(&ts, &lat, &lon, &acc, &alt, &speed, &heading, &battery, &source); err != nil {
		t.Fatal(err)
	}
	if ts.Unix() != stamp || lat != 0 || lon != 0 || acc != 0 || alt != -3 || speed != 10 || heading != 72 || battery != 85 || source != "owntracks" {
		t.Fatalf("unexpected stored fix: %v %v %v %v %v %v %v %v %q", ts, lat, lon, acc, alt, speed, heading, battery, source)
	}
	var currentDevice string
	var seen *time.Time
	if err := pool.QueryRow(ctx, `SELECT mp.device_id, mp.ts, d.last_seen, mp.battery_pct FROM member_positions mp
		JOIN devices d ON d.id = mp.device_id WHERE mp.user_id = $1`, user).Scan(&currentDevice, &ts, &seen, &battery); err != nil || currentDevice != device || ts.Unix() != stamp || seen == nil || battery != 42 {
		t.Fatalf("unexpected current position, err = %v", err)
	}

	native := func(at int64, lat int) string {
		return fmt.Sprintf(`{"device_id":%q,"lat":%d,"lon":0,"ts":%q}`, device, lat, time.Unix(at, 0).UTC().Format(time.RFC3339))
	}
	assertStatus(post("/locations", "", "", native(stamp, 1)), 400, "")
	assertStatus(post("/locations", "", token, native(stamp+2, 1)), 201, "")
	assertStatus(post("/locations", "", "", native(stamp+3, 1)), 200, fmt.Sprintf(`{"status":"deduplicated","ts":%q}`, time.Unix(stamp+3, 0).UTC().Format(time.RFC3339)))

	for i := 0; i < 120; i++ {
		post("/owntracks", device, key, fix(stamp, 0))
	}
	assertStatus(post("/locations", "", "", native(stamp+4, 2)), 429, "")
	assertStatus(post("/owntracks", device, key, fix(stamp+4, 2)), 429, "")
	assertStatus(post("/owntracks", otherDevice, otherKey, fix(stamp, 0)), 200, "[]")
	if _, err := pool.Exec(ctx, `UPDATE devices SET ingest_key_hash = NULL WHERE id = $1`, device); err != nil {
		t.Fatal(err)
	}
	assertStatus(post("/owntracks", device, key, fix(stamp, 0)), 401, "")
}
