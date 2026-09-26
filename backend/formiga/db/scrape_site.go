package db

import (
	"context"
	_ "embed"
)

// ScrapeSite is a site a scraper task can crawl. Only the site's identity
// and location are configured here; how to parse its markup is the
// scraper task's own code, since that's inherently site-specific.
type ScrapeSite struct {
	SiteId        string
	Name          string
	BaseUrl       string
	CategoryPaths []string
	UserAgent     string
	ProviderId    string
}

//go:embed sql/listEnabledScrapeSites.sql
var sqlListEnabledScrapeSites string

func (db *Persist) ListEnabledScrapeSites() ([]ScrapeSite, error) {
	ctx := context.Background()

	rows, err := db.pool.Query(ctx, sqlListEnabledScrapeSites)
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
		); err != nil {
			return nil, err
		}
		sites = append(sites, site)
	}

	return sites, rows.Err()
}
