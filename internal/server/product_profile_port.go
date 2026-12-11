package server

import (
	"context"

	productprofileapp "xianyu-go/internal/application/productprofile"
)

// ProductProfilesPort 定义货品档案管理 HTTP transport 所需的最小用例能力。
type ProductProfilesPort interface {
	List(context.Context, int64) ([]productprofileapp.Profile, error)
	Get(context.Context, int64, int64) (productprofileapp.Profile, error)
	Create(context.Context, int64, productprofileapp.Profile) (int64, error)
	Update(context.Context, int64, int64, productprofileapp.Profile) error
	Delete(context.Context, int64, int64) error
	Bind(context.Context, int64, int64, productprofileapp.Binding) error
	Unbind(context.Context, int64, int64, string, string) error
}

// productProfilesApplication 返回货品档案管理用例。
func (server *Server) productProfilesApplication() ProductProfilesPort {
	return server.applicationServiceSet().productProfiles
}
