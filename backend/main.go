package main

import (
	"cabrito/api"
	"cabrito/database"
	"cabrito/formiga"
	"cabrito/logstream"
	"embed"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "formiga" {
		formiga.Run()
		return
	}

	if len(os.Args) > 1 && os.Args[1] == "ppv-probe" {
		if err := formiga.RunPpvProbe(os.Args[2:]); err != nil {
			log.Printf("ppv-probe: %v", err)
			os.Exit(1)
		}
		return
	}

	if len(os.Args) > 1 && os.Args[1] == "ppv-ingest" {
		if err := formiga.RunPpvIngestOnce(os.Args[2:]); err != nil {
			log.Printf("ppv-ingest: %v", err)
			os.Exit(1)
		}
		return
	}

	runCabritoServer()
}

func runCabritoServer() {
	log.SetOutput(io.MultiWriter(os.Stderr, logstream.Default))

	log.Println("Cabrito Server initiating")

	database.RunMigration()

	persist, dbPool := database.Create()
	defer dbPool.Close()

	mux := api.Create(persist)

	hostWebapp(mux)

	log.Println("Server is running on port 8080")

	err := http.ListenAndServe(":8080", mux)
	if err != nil {
		log.Fatal(err)
	}

	log.Println("Cabrito Server terminated")
}

//go:embed webapp/*
var webAppFiles embed.FS

//go:embed webapp/browser/index.html
var indexContent []byte

func hostWebapp(mux *http.ServeMux) {
	webApp, err := fs.Sub(webAppFiles, "webapp/browser")
	if err != nil {
		log.Fatal(err)
	}

	mux.Handle("/data/", http.StripPrefix("/data/", http.FileServer(http.Dir("data"))))
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.FS(webApp))))

	webAppServer := http.StripPrefix("/app/", http.FileServer(http.FS(webApp)))

	// Serve /app requests: static files when they exist, index.html otherwise
	mux.HandleFunc("/app/{anything...}", func(w http.ResponseWriter, r *http.Request) {
		if file := r.PathValue("anything"); file != "" && file != "index.html" {
			if info, err := fs.Stat(webApp, file); err == nil && !info.IsDir() {
				webAppServer.ServeHTTP(w, r)
				return
			}
		}

		w.Header().Set("Content-Type", "text/html")
		_, err := w.Write(indexContent)

		if err != nil {
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return
		}
	})

	// Redirect requests to /app for anything other than /api or /app or /static
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			// An /api/ path that matched no registered route. A silent 200
			// here once masked a route mismatch (the client saw success while
			// nothing happened); a real 404 surfaces typos immediately.
			http.NotFound(w, r)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/app/") &&
			!strings.HasPrefix(r.URL.Path, "/data/") &&
			!strings.HasPrefix(r.URL.Path, "/static/") {
			http.Redirect(w, r, "/app/", http.StatusFound)
		}
	})
}
