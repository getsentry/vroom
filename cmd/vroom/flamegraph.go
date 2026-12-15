package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/getsentry/sentry-go"
	"github.com/julienschmidt/httprouter"

	"github.com/getsentry/vroom/internal/examples"
	"github.com/getsentry/vroom/internal/flamegraph"
	"github.com/getsentry/vroom/internal/metrics"
	"github.com/getsentry/vroom/internal/sentryutil"
)

type (
	postFlamegraphBody struct {
		Transaction     []examples.TransactionProfileCandidate `json:"transaction"`
		Continuous      []examples.ContinuousProfileCandidate  `json:"continuous"`
		GenerateMetrics bool                                   `json:"generate_metrics"`
	}
)

func (env *environment) postFlamegraph(w http.ResponseWriter, r *http.Request) {
	ctx, scope := sentryutil.EnsureScope(r.Context())
	downloadContext, cancel := context.WithTimeout(ctx, time.Second*10)
	defer cancel()

	ps := httprouter.ParamsFromContext(ctx)
	rawOrganizationID := ps.ByName("organization_id")
	organizationID, err := strconv.ParseUint(rawOrganizationID, 10, 64)
	if err != nil {
		sentry.CaptureException(ctx, err)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	scope.SetTag("organization_id", rawOrganizationID)

	var body postFlamegraphBody
	_, s := sentry.StartSpan(ctx, "Decoding data", sentry.WithOpName("processing"))
	err = json.NewDecoder(r.Body).Decode(&body)
	s.Finish()
	if err != nil {
		sentry.CaptureException(ctx, err)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	_, s = sentry.StartSpan(downloadContext, "processing", sentry.WithOpName("processing"))
	var ma *metrics.Aggregator
	if body.GenerateMetrics {
		agg := metrics.NewAggregator(maxUniqueFunctionsPerProfile, 5, minDepth)
		ma = &agg
	}
	speedscope, err := flamegraph.GetFlamegraphFromCandidates(
		s.Context(),
		env.storage,
		organizationID,
		body.Transaction,
		body.Continuous,
		readJobs,
		ma,
	)
	s.Finish()
	if err != nil {
		sentry.CaptureException(ctx, err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	_, s = sentry.StartSpan(ctx, "json.marshal", sentry.WithOpName("json.marshal"))
	defer s.Finish()
	b, err := json.Marshal(speedscope)
	if err != nil {
		sentry.CaptureException(ctx, err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b)
}
