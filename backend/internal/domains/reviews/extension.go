package reviews

import (
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
)

type output[T any] struct{ Body T }

func op(method, path, id string) appcore.Operation {
	return appcore.Operation{Method: method, Path: path, OperationID: id}
}

type Extension struct {
	Handler
	api *appcore.API
}

type routes struct{ *appcore.API }

func (*Extension) Capability() string { return "reviews" }
func (e *Extension) Register(api *appcore.API) {
	e.api = api
	a := &routes{API: api}
	a.reviewRoutes()
	a.adminReviewRoutes()
	a.teacherNotesRoutes()
}
