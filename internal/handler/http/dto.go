package http

import "github.com/leonilkuz-13/GoCore/internal/domain"

type MovieResponse struct {
	ID       int    `json:"id"`
	Title    string `json:"title"`
	Year     int    `json:"year"`
	Director string `json:"director"`
}

// MovieErrorResponse describes a single movie that could not be loaded.
// It is reported in the X-Movie-Errors response header: the body of
// /load-movies must stay a plain JSON array of movies.
type MovieErrorResponse struct {
	ID    int    `json:"id"`
	Error string `json:"error"`
}

type ErrorResponse struct {
	Error string `json:"error"`
}

func toMovieResponse(m domain.Movie) MovieResponse {
	return MovieResponse{
		ID:       m.ID,
		Title:    m.Title,
		Year:     m.Year,
		Director: m.Director,
	}
}

func toMovieResponses(movies []domain.Movie) []MovieResponse {
	responses := make([]MovieResponse, 0, len(movies))
	for _, m := range movies {
		responses = append(responses, toMovieResponse(m))
	}
	return responses
}

func toMovieErrorResponses(errs []domain.MovieError) []MovieErrorResponse {
	responses := make([]MovieErrorResponse, 0, len(errs))
	for _, e := range errs {
		responses = append(responses, MovieErrorResponse{
			ID:    e.ID,
			Error: e.Error,
		})
	}
	return responses
}
