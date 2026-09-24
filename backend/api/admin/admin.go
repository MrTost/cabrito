package admin

import (
	"cabrito/database"
)

type AdminApi struct {
	db *database.Persist
}

func Create(db *database.Persist) *AdminApi {
	return &AdminApi{db: db}
}
