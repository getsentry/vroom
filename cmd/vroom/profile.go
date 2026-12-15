package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/getsentry/sentry-go"
	"github.com/google/uuid"
	"github.com/julienschmidt/httprouter"
	"google.golang.org/api/googleapi"

	"github.com/getsentry/vroom/internal/profile"
	"github.com/getsentry/vroom/internal/sentryutil"
	"github.com/getsentry/vroom/internal/storageutil"
)

const (
	maxUniqueFunctionsPerProfile = 100
	unsampledProfileID           = "00000000000000000000000000000000"
)

func (env *environment) getRawProfile(w http.ResponseWriter, r *http.Request) {
	ctx, scope := sentryutil.EnsureScope(r.Context())

	ps := httprouter.ParamsFromContext(ctx)
	rawOrganizationID := ps.ByName("organization_id")
	organizationID, err := strconv.ParseUint(rawOrganizationID, 10, 64)
	if err != nil {
		sentry.CaptureException(ctx, err)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	scope.SetTag("organization_id", rawOrganizationID)

	rawProjectID := ps.ByName("project_id")
	projectID, err := strconv.ParseUint(rawProjectID, 10, 64)
	if err != nil {
		sentry.CaptureException(ctx, err)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	scope.SetTag("project_id", rawProjectID)

	profileID := ps.ByName("profile_id")
	_, err = uuid.Parse(profileID)
	if err != nil {
		sentry.CaptureException(ctx, err)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	scope.SetTag("profile_id", profileID)
	_, s := sentry.StartSpan(ctx, "Read profile from GCS", sentry.WithOpName("profile.read"))

	var p profile.Profile
	err = storageutil.UnmarshalCompressed(
		ctx,
		env.storage,
		profile.StoragePath(organizationID, projectID, profileID),
		&p,
	)
	s.Finish()
	if err != nil {
		if errors.Is(err, storageutil.ErrObjectNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var e *googleapi.Error
		if ok := errors.As(err, &e); ok {
			scope.SetContext("Google Cloud Storage Error", map[string]interface{}{
				"body":    e.Body,
				"code":    e.Code,
				"details": e.Details,
				"message": e.Message,
			})
		}
		sentry.CaptureException(ctx, err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	_, s = sentry.StartSpan(ctx, "json.marshal", sentry.WithOpName("json.marshal"))
	defer s.Finish()
	b, err := json.Marshal(p)
	if err != nil {
		sentry.CaptureException(ctx, err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=3600, immutable")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b)
}

func (env *environment) getProfile(w http.ResponseWriter, r *http.Request) {
	ctx, scope := sentryutil.EnsureScope(r.Context())

	qs := r.URL.Query()
	ps := httprouter.ParamsFromContext(ctx)
	rawOrganizationID := ps.ByName("organization_id")
	organizationID, err := strconv.ParseUint(rawOrganizationID, 10, 64)
	if err != nil {
		sentry.CaptureException(ctx, err)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	scope.SetTag("organization_id", rawOrganizationID)

	rawProjectID := ps.ByName("project_id")
	projectID, err := strconv.ParseUint(rawProjectID, 10, 64)
	if err != nil {
		sentry.CaptureException(ctx, err)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	scope.SetTag("project_id", rawProjectID)

	profileID := ps.ByName("profile_id")
	_, err = uuid.Parse(profileID)
	if err != nil {
		sentry.CaptureException(ctx, err)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	scope.SetTag("profile_id", profileID)
	_, s := sentry.StartSpan(ctx, "Read profile from GCS", sentry.WithOpName("profile.read"))

	var p profile.Profile
	err = storageutil.UnmarshalCompressed(
		ctx,
		env.storage,
		profile.StoragePath(organizationID, projectID, profileID),
		&p,
	)
	s.Finish()
	if err != nil {
		if errors.Is(err, storageutil.ErrObjectNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var e *googleapi.Error
		if ok := errors.As(err, &e); ok {
			scope.SetContext("Google Cloud Storage Error", map[string]interface{}{
				"body":    e.Body,
				"code":    e.Code,
				"details": e.Details,
				"message": e.Message,
			})
		}
		sentry.CaptureException(ctx, err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	scope.SetTag("platform", string(p.Platform()))

	_, s = sentry.StartSpan(ctx, "json.marshal", sentry.WithOpName("json.marshal"))
	defer s.Finish()

	var i interface{}

	if format := qs.Get("format"); format == "sample" && p.IsSampleFormat() {
		scope.SetTag("format", "sample")
		i = p
	} else {
		scope.SetTag("format", "speedscope")
		o, err := p.Speedscope()
		if err != nil {
			sentry.CaptureException(ctx, err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		i = o
	}

	b, err := json.Marshal(i)
	if err != nil {
		sentry.CaptureException(ctx, err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=3600, immutable")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b)
}
