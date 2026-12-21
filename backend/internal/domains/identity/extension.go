package identity

import (
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
)

type output[T any] struct{ Body T }

func op(method, path, id string) appcore.Operation {
	return appcore.Operation{Method: method, Path: path, OperationID: id}
}

type routes struct {
	*appcore.API
	oidc *oidcClient
}

type Extension struct{}

func (*Extension) Capability() string { return "auth" }
func (*Extension) Register(api *appcore.API) {
	a := &routes{API: api}
	a.profileRoutes()
	a.accessRoutes()
}

type OIDC struct{}

func (*OIDC) Capability() string            { return "auth.oidc" }
func (*OIDC) Enabled(c appcore.Config) bool { return c.OIDCIssuer != "" }
func (*OIDC) Register(api *appcore.API) {
	a := &routes{API: api}
	if err := a.configureOIDC(); err != nil {
		api.FailRegistration(err)
		return
	}
	a.oidcRoutes()
}
