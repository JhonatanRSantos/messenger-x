package types

import (
	"github.com/jackc/pgx/v5/pgxpool"
)

type SQLDB struct {
	*pgxpool.Pool
}
