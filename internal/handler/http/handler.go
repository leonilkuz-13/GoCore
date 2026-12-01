package http

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/leonilkuz-13/GoCore/internal/domain"
	httpSwagger "github.com/swaggo/http-swagger"
)

// maxErrorHeaderBytes keeps X-Movie-Errors within a safe header size;
// larger payloads fall back to X-Movie-Errors-Ids.
const maxErrorHeaderBytes = 4 << 10

type MovieService interface {
	LoadMovies(ctx context.Context, from, to int) (domain.LoadMoviesResult, error)
	GetLastMovie(ctx context.Context) (domain.Movie, error)
}

type Handler struct {
	service MovieService
}

func NewHandler(service MovieService) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/load-movies", h.loadMovies)
	mux.HandleFunc("/last-movie", h.lastMovie)
	mux.Handle("/swagger/", httpSwagger.WrapHandler)
	return mux
}

// loadMovies godoc
//
//	@Summary		Load movies by ID range
//	@Description	Loads movies from the external service in the inclusive range [from, to]. The body is a JSON array of successfully loaded movies; per-movie failures are listed in the X-Movie-Errors response header.
//	@Tags			movies
//	@Produce		json
//	@Param			from	query		int	true	"First movie ID (at least 1)"	minimum(1)
//	@Param			to		query		int	true	"Last movie ID (greater than or equal to from)"	minimum(1)
//	@Success		200		{array}		MovieResponse
//	@Header			200		{string}	X-Movie-Errors	"JSON array of per-movie loading errors, omitted when every movie was loaded"
//	@Failure		400		{object}	ErrorResponse	"Invalid from or to"
//	@Failure		500		{object}	ErrorResponse	"Internal server error"
//	@Failure		502		{object}	ErrorResponse	"External movie service error"
//	@Failure		504		{object}	ErrorResponse	"External movie service timeout"
//	@Router			/load-movies [get]
func (h *Handler) loadMovies(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}

	from, to, err := parseRange(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	result, err := h.service.LoadMovies(r.Context(), from, to)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	writeMovieErrors(w, result.Errors)
	writeJSON(w, http.StatusOK, toMovieResponses(result.Movies))
}

// lastMovie godoc
//
//	@Summary		Get the last available movie
//	@Description	Finds and returns the last available movie on the external service.
//	@Tags			movies
//	@Produce		json
//	@Success		200	{object}	MovieResponse
//	@Failure		404	{object}	ErrorResponse	"Movie not found"
//	@Failure		500	{object}	ErrorResponse	"Internal server error"
//	@Failure		502	{object}	ErrorResponse	"External movie service error"
//	@Failure		504	{object}	ErrorResponse	"External movie service timeout"
//	@Router			/last-movie [get]
func (h *Handler) lastMovie(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}

	movie, err := h.service.GetLastMovie(r.Context())
	if err != nil {
		writeServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, toMovieResponse(movie))
}

func parseRange(r *http.Request) (int, int, error) {
	fromValue := r.URL.Query().Get("from")
	toValue := r.URL.Query().Get("to")
	if fromValue == "" || toValue == "" {
		return 0, 0, errors.New("from and to query parameters are required")
	}

	from, err := strconv.Atoi(fromValue)
	if err != nil {
		return 0, 0, errors.New("from must be an integer")
	}
	to, err := strconv.Atoi(toValue)
	if err != nil {
		return 0, 0, errors.New("to must be an integer")
	}
	if from < 1 {
		return 0, 0, errors.New("from must be at least 1")
	}
	if to < from {
		return 0, 0, errors.New("to must be greater than or equal to from")
	}

	return from, to, nil
}

func writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		writeError(w, http.StatusGatewayTimeout, "external movie service timeout")
	case errors.Is(err, domain.ErrInvalidArgument):
		writeError(w, http.StatusBadRequest, "invalid movie ID range")
	case errors.Is(err, domain.ErrNotFound):
		writeError(w, http.StatusNotFound, "movie not found")
	case errors.Is(err, domain.ErrUpstream):
		writeError(w, http.StatusBadGateway, "external movie service error")
	default:
		writeError(w, http.StatusInternalServerError, "internal server error")
	}
}

func methodNotAllowed(w http.ResponseWriter) {
	w.Header().Set("Allow", http.MethodGet)
	writeError(w, http.StatusMethodNotAllowed, "method not allowed")
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, ErrorResponse{Error: message})
}

// writeMovieErrors reports per-movie loading failures without breaking the
// JSON array contract of /load-movies. The header value is size-limited;
// full details are always logged.
func writeMovieErrors(w http.ResponseWriter, errs []domain.MovieError) {
	if len(errs) == 0 {
		return
	}

	ids := make([]string, 0, len(errs))
	for _, e := range errs {
		ids = append(ids, strconv.Itoa(e.ID))
		log.Printf("load movie %d: %s", e.ID, e.Error)
	}

	payload, err := json.Marshal(toMovieErrorResponses(errs))
	if err != nil {
		w.Header().Set("X-Movie-Errors-Ids", strings.Join(ids, ","))
		return
	}
	if len(payload) > maxErrorHeaderBytes {
		w.Header().Set("X-Movie-Errors-Ids", strings.Join(ids, ","))
		return
	}
	w.Header().Set("X-Movie-Errors", string(payload))
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("write response: %v", err)
	}
}
