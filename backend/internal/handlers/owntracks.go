package handlers

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/wheresfrank/openfamily/backend/internal/middleware"
)

const ownTracksMaxBytes = 16 << 10

// IngestOwnTracks accepts a single OwnTracks HTTP location report. Identity
// comes exclusively from the authenticated Basic credential, not tracker IDs.
func (s *Server) IngestOwnTracks(w http.ResponseWriter, r *http.Request) {
	claims := middleware.ClaimsFromContext(r.Context())
	deviceID := middleware.BasicDeviceIDFromContext(r.Context())
	if claims == nil || deviceID == "" {
		writeError(w, http.StatusUnauthorized, "unauthenticated")
		return
	}
	if !s.allowLocationReport(w, claims.UserID) {
		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, ownTracksMaxBytes))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
		} else {
			writeError(w, http.StatusBadRequest, "invalid request body")
		}
		return
	}

	// json/v2 accepts exactly one value and rejects duplicate keys. Keep
	// extensions such as tid harmless without permitting case aliases for
	// the fields we do consume.
	var point struct {
		Type      string                    `json:"_type"`
		Lat       *float64                  `json:"lat"`
		Lon       *float64                  `json:"lon"`
		Timestamp int64                     `json:"tst"`
		Accuracy  *float64                  `json:"acc"`
		Altitude  *float64                  `json:"alt"`
		Speed     *float64                  `json:"vel"`
		Course    *float64                  `json:"cog"`
		Battery   *float64                  `json:"batt"`
		Extra     map[string]jsontext.Value `json:",embed"`
	}
	if err := json.Unmarshal(body, &point); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	for key := range point.Extra {
		switch strings.ToLower(key) {
		case "_type", "lat", "lon", "tst", "acc", "alt", "vel", "cog", "batt":
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
	}
	if point.Type != "location" {
		writeError(w, http.StatusBadRequest, "only OwnTracks location messages are supported")
		return
	}
	if point.Lat == nil || point.Lon == nil || point.Timestamp <= 0 {
		writeError(w, http.StatusBadRequest, "lat, lon and a positive integer tst are required")
		return
	}

	ts := time.Unix(point.Timestamp, 0).UTC()
	if point.Speed != nil {
		*point.Speed /= 3.6 // OwnTracks sends km/h; OpenFamily stores m/s.
	}
	s.ingestLocation(w, r, claims.UserID, locationReport{
		DeviceID: deviceID, TS: &ts, Lat: *point.Lat, Lon: *point.Lon,
		AccuracyMeters: point.Accuracy, AltitudeMeters: point.Altitude,
		SpeedMPS: point.Speed, HeadingDeg: point.Course, BatteryPct: point.Battery,
		Source: "owntracks",
	}, true)
}

func ackOwnTracks(w http.ResponseWriter) {
	writeJSON(w, http.StatusOK, []any{})
}
