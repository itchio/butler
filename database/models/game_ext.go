package models

import (
	"time"

	"crawshaw.io/sqlite"
	itchio "github.com/itchio/go-itchio"
	"github.com/itchio/hades"
	"xorm.io/builder"
)

// Game is defined in `go-itchio`, but helper functions are here

func GameByID(conn *sqlite.Conn, id int64) *itchio.Game {
	var g itchio.Game
	if MustSelectOne(conn, &g, builder.Eq{"id": id}) {
		return &g
	}
	return nil
}

func MustPreloadGameSales(conn *sqlite.Conn, g *itchio.Game) {
	games := []*itchio.Game{g}
	MustPreloadGamesSales(conn, games)
}

func MustPreloadGamesSales(conn *sqlite.Conn, games []*itchio.Game) {
	// TODO: paginate if games is too large?

	var gameIDs []interface{}
	gamesByID := make(map[int64]*itchio.Game)
	for _, g := range games {
		if g != nil {
			gameIDs = append(gameIDs, g.ID)
			gamesByID[g.ID] = g
		}
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)

	var sales []*itchio.Sale

	conds := builder.And(
		builder.In("sales.game_id", gameIDs...),
		builder.Gt{"sales.end_date": now},
		builder.Lt{"sales.start_date": now},
	)
	search := hades.Search{}.GroupBy("sales.game_id").OrderBy("sales.rate DESC")
	MustSelect(conn, &sales, conds, search)

	for _, s := range sales {
		if g := gamesByID[s.GameID]; g != nil {
			g.Sale = s
		}
	}
}

// MustPruneGamesSales cleans up cached sales for input games. Should only be
// used with row results from API endpoints that return a sale attribute on the
// game
func MustPruneGamesSales(conn *sqlite.Conn, games []*itchio.Game) {
	var gameIDs []interface{}
	var keptSaleIDs []interface{}
	for _, g := range games {
		if g == nil {
			continue
		}
		gameIDs = append(gameIDs, g.ID)
		if g.Sale != nil {
			keptSaleIDs = append(keptSaleIDs, g.Sale.ID)
		}
	}
	if len(gameIDs) == 0 {
		return
	}

	cond := builder.Cond(builder.In("game_id", gameIDs...))
	if len(keptSaleIDs) > 0 {
		cond = builder.And(cond, builder.NotIn("id", keptSaleIDs...))
	}
	MustDelete(conn, &itchio.Sale{}, cond)
}
