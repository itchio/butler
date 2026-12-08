package models

import (
	"testing"
	"time"

	"crawshaw.io/sqlite"
	itchio "github.com/itchio/go-itchio"
	"github.com/itchio/hades"
	"github.com/stretchr/testify/require"
)

func Test_MustPruneGamesSales(t *testing.T) {
	conn, err := sqlite.OpenConn("file::memory:?mode=memory", 0)
	require.NoError(t, err)
	t.Cleanup(func() { conn.Close() })
	require.NoError(t, HadesContext().AutoMigrate(conn))

	now := time.Now().UTC()
	sale := func(id int64) *itchio.Sale {
		return &itchio.Sale{
			ID:        id,
			Rate:      20,
			StartDate: now.Add(-time.Hour),
			EndDate:   now.Add(time.Hour),
		}
	}
	save := func(gameID int64, s *itchio.Sale) {
		MustSave(conn, &itchio.Game{ID: gameID, Sale: s}, hades.Assoc("Sale"))
	}
	cachedSale := func(gameID int64) *itchio.Sale {
		g := &itchio.Game{ID: gameID}
		MustPreloadGameSales(conn, g)
		return g.Sale
	}

	save(1, sale(10))
	save(2, sale(20))
	save(3, sale(30))
	require.NotNil(t, cachedSale(1))

	// game 1 comes back without a sale, game 2 with a newer one, game 3
	// isn't part of the response
	save(1, nil)
	save(2, sale(21))
	MustPruneGamesSales(conn, []*itchio.Game{
		{ID: 1},
		{ID: 2, Sale: sale(21)},
		nil,
	})

	require.Nil(t, cachedSale(1), "ended sale is dropped")
	require.EqualValues(t, 21, cachedSale(2).ID, "current sale is kept")
	require.EqualValues(t, 30, cachedSale(3).ID, "other games are untouched")

	var count int64
	MustExecRaw(conn, "SELECT count(*) FROM sales", func(stmt *sqlite.Stmt) error {
		count = stmt.ColumnInt64(0)
		return nil
	})
	require.EqualValues(t, 2, count)

	MustPruneGamesSales(conn, nil)
}
