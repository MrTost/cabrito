select site_id, name, base_url, category_paths, user_agent, provider_id, countries, cities, categories
from cabrito.formiga_scrape_site
where enabled = true
  and kind = $1
order by site_id
