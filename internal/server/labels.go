package server

import (
	"context"
	"fmt"
	"hash/fnv"
	"math/rand/v2"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
)

type labelInfoResponse struct {
	CacheControl string `header:"Cache-Control"`
	Body         labelInfo
}

type labelInfo struct {
	Name        string `json:"name" example:"maine-coon"`
	Description string `json:"description,omitempty" doc:"A short, silly description"`
	Count       int    `json:"count" example:"1901" doc:"Number of photos with this label"`
	Sample      catOut `json:"sample" doc:"A random photo with this label"`
}

func (s *Server) labelInfo(l *labelSet, name string) (*labelInfoResponse, error) {
	pool, err := l.get(name)
	if err != nil {
		return nil, err
	}
	out := s.labelOut(l, name)
	return &labelInfoResponse{CacheControl: "no-store", Body: labelInfo{out.Name, out.Description, out.Count, s.toJSON(pick(pool))}}, nil
}

// registerLabels adds the same endpoints for breeds and for coats: the list, a random one,
// and for one name its info, its photos page by page, and random photos.
func registerLabels[L any](api huma.API, s *Server, l *labelSet, tag string, list func([]labelOut) *L) {
	k, one := l.kind, l.one
	One := strings.ToUpper(one[:1]) + one[1:]
	huma.Register(api, huma.Operation{
		OperationID: "list" + tag, Method: http.MethodGet, Path: "/api/" + k,
		Summary: "The " + k + ", a silly description of each, and how many photos each has", Tags: []string{tag},
	}, func(_ context.Context, _ *struct{}) (*L, error) {
		names := make([]labelOut, 0, len(l.names))
		for _, n := range l.names {
			names = append(names, s.labelOut(l, n))
		}
		return list(names), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "random" + One, Method: http.MethodGet, Path: "/api/" + k + "/random",
		Summary: "A random " + one + ", with its description and a sample photo", Tags: []string{tag},
	}, func(_ context.Context, _ *struct{}) (*labelInfoResponse, error) {
		if len(l.names) == 0 {
			return nil, huma.Error404NotFound("no " + k + " yet")
		}
		return s.labelInfo(l, l.names[rand.IntN(len(l.names))])
	})

	huma.Register(api, huma.Operation{
		OperationID: "info" + One, Method: http.MethodGet, Path: "/api/" + k + "/{name}/info",
		Summary: "One " + one + ": its description, photo count and a sample photo", Tags: []string{tag},
	}, func(_ context.Context, in *NameParam) (*labelInfoResponse, error) {
		return s.labelInfo(l, in.Name)
	})

	huma.Register(api, huma.Operation{
		OperationID: "list" + One, Method: http.MethodGet, Path: "/api/" + k + "/{name}",
		Summary: "A page of one " + one + "'s photos, in id order", Tags: []string{tag},
	}, func(_ context.Context, in *struct {
		NameParam
		PageParams
	}) (*listResponse, error) {
		pool, err := l.get(in.Name)
		if err != nil {
			return nil, err
		}
		return s.page(pool, in.PageParams), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "randomOf" + One, Method: http.MethodGet, Path: "/api/" + k + "/{name}/random",
		Summary: "A random photo of one " + one, Tags: []string{tag},
	}, func(_ context.Context, in *NameParam) (*catResponse, error) {
		pool, err := l.get(in.Name)
		if err != nil {
			return nil, err
		}
		return &catResponse{CacheControl: "no-store", Body: s.toJSON(pick(pool))}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "severalOf" + One, Method: http.MethodGet, Path: "/api/" + k + "/{name}/random/{count}",
		Summary: "Up to 50 different random photos of one " + one, Tags: []string{tag},
	}, func(_ context.Context, in *struct {
		NameParam
		CountParam
	}) (*catsResponse, error) {
		pool, err := l.get(in.Name)
		if err != nil {
			return nil, err
		}
		return s.several(pool, in.Count), nil
	})
}

// Labels a photo can't show, so a quiz can't ask for them.
var notGuessable = map[string]bool{"domestic-shorthair": true, "domestic-mediumhair": true, "domestic-longhair": true, "polydactyl": true}

type quizResponse struct {
	CacheControl string `header:"Cache-Control"`
	Body         struct {
		ID      int      `json:"id" example:"4321"`
		Image   string   `json:"image" format:"uri" doc:"The photo to guess"`
		Choices []string `json:"choices" doc:"Four breeds in random order, one of them right"`
		Answer  string   `json:"answer" example:"siamese" doc:"The right choice; hide it from your players"`
	}
}

type statsResponse struct {
	CacheControl string `header:"Cache-Control"`
	Body         struct {
		Total      int            `json:"total" example:"135240"`
		Categories map[string]int `json:"categories" doc:"Cats per category"`
		Types      map[string]int `json:"types" doc:"Cats per image type"`
		Breeds     int            `json:"breeds" doc:"Number of breeds"`
		Coats      int            `json:"coats" doc:"Number of coat colours and patterns"`
	}
}

func (s *Server) registerFun(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "quiz", Method: http.MethodGet, Path: "/api/quiz",
		Summary: "Guess the breed: a photo and four choices", Tags: []string{"Fun"},
		Description: "The breed is picked first, evenly, so rare breeds come up as often as common ones.",
	}, func(_ context.Context, _ *struct{}) (*quizResponse, error) {
		var breeds []string
		for _, b := range s.breeds.names {
			if !notGuessable[b] {
				breeds = append(breeds, b)
			}
		}
		if len(breeds) < 4 {
			return nil, huma.Error404NotFound("not enough breeds for a quiz yet")
		}
		rand.Shuffle(len(breeds), func(i, j int) { breeds[i], breeds[j] = breeds[j], breeds[i] })
		choices := breeds[:4]
		answer := choices[0]
		c := pick(s.breeds.by[answer])
		rand.Shuffle(4, func(i, j int) { choices[i], choices[j] = choices[j], choices[i] })
		out := &quizResponse{CacheControl: "no-store"}
		out.Body.ID, out.Body.Image, out.Body.Choices, out.Body.Answer = c.ID, s.imageURL(c), choices, answer
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "catOfTheDay", Method: http.MethodGet, Path: "/api/cats/daily",
		Summary: "Cat of the day: the same cat for everyone until midnight UTC", Tags: []string{"Fun"},
	}, func(_ context.Context, _ *struct{}) (*catResponse, error) {
		now := time.Now().UTC()
		c := s.cats[dayIndex(now, len(s.cats))]
		midnight := now.Truncate(24 * time.Hour).Add(24 * time.Hour)
		return &catResponse{CacheControl: fmt.Sprintf("public, max-age=%d", int(midnight.Sub(now).Seconds())), Body: s.toJSON(c)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "stats", Method: http.MethodGet, Path: "/api/stats",
		Summary: "How many cats, by category and image type", Tags: []string{"Fun"},
	}, func(_ context.Context, _ *struct{}) (*statsResponse, error) {
		out := &statsResponse{CacheControl: "public, max-age=3600"}
		out.Body.Total, out.Body.Breeds, out.Body.Coats = len(s.cats), len(s.breeds.names), len(s.coats.names)
		out.Body.Categories, out.Body.Types = map[string]int{}, map[string]int{}
		for name, pool := range s.byCat {
			out.Body.Categories[name] = len(pool)
		}
		for _, c := range s.cats {
			out.Body.Types[c.Type]++
		}
		return out, nil
	})
}

// dayIndex picks the same cat all day: a hash of the UTC date, so consecutive days aren't neighbours.
func dayIndex(t time.Time, n int) int {
	h := fnv.New64a()
	h.Write([]byte(t.UTC().Format(time.DateOnly)))
	return int(h.Sum64() % uint64(n))
}
