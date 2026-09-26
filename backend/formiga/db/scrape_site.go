package db

import (
	"context"
	_ "embed"
)

// ScrapeSite is a source an ingestion task pulls from. Only the source's
// identity, location and optional country/category allowlists are
// configured here; how to parse it (HTML markup, CSV columns, whatever) is
// the owning task's own code, since that's inherently source-specific. Kind
// says which task owns a row (matches that task's id), so unrelated tasks
// sharing this table don't try to process each other's rows.
type ScrapeSite struct {
	SiteId        string
	Name          string
	BaseUrl       string
	CategoryPaths []string
	UserAgent     string
	ProviderId    string
	// Countries and Categories are optional allowlists a task can apply to
	// narrow what it ingests; an empty list means no restriction.
	Countries  []string
	Categories []string
}

//go:embed sql/listEnabledScrapeSites.sql
var sqlListEnabledScrapeSites string

func (db *Persist) ListEnabledScrapeSites(kind string) ([]ScrapeSite, error) {
	ctx := context.Background()

	rows, err := db.pool.Query(ctx, sqlListEnabledScrapeSites, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var sites []ScrapeSite
	for rows.Next() {
		var site ScrapeSite
		if err := rows.Scan(
			&site.SiteId,
			&site.Name,
			&site.BaseUrl,
			&site.CategoryPaths,
			&site.UserAgent,
			&site.ProviderId,
			&site.Countries,
			&site.Categories,
		); err != nil {
			return nil, err
		}
		sites = append(sites, site)
	}

	return sites, rows.Err()
}
