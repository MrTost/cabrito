select site_id, name, base_url, category_paths, user_agent, provider_id
from cabrito.formiga_scrape_site
where enabled = true
order by site_id
