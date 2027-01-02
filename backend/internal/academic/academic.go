// Package academic defines values shared by the catalog and review domains.
package academic

import (
	"context"
	"encoding/json"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
)

type Term struct {
	ID       string `json:"id" format:"uuid"`
	SchoolID string `json:"school_id" format:"uuid"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	StartsOn string `json:"starts_on" format:"date"`
	EndsOn   string `json:"ends_on" format:"date"`
	Status   string `json:"status" enum:"active,inactive"`
	Revision int32  `json:"revision"`
}

type Recommendation struct {
	Minimum                      int
	Average, Recommended, Strong float64
}

func (p Recommendation) Band(avg float64) string {
	switch {
	case avg >= p.Strong:
		return "strongly_recommended"
	case avg >= p.Recommended:
		return "recommended"
	case avg >= p.Average:
		return "average"
	case avg > 0:
		return "not_recommended"
	default:
		return "unrated"
	}
}

func Terms(ctx context.Context, q *sqlc.Queries, school string, admin bool) ([]Term, error) {
	data, err := q.Terms(ctx, sqlc.TermsParams{School: school, Admin: admin})
	if err != nil {
		return nil, err
	}
	var terms []Term
	err = json.Unmarshal(data, &terms)
	return terms, err
}
