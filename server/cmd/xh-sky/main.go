package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"net/url"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"xh-sky/server/internal/app"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/store"
	"xh-sky/server/internal/webserve"
)

// The optional test build supplies its guarded installation and application factory.
var prepareDatabase func(context.Context, *pgxpool.Pool, string) error
var newApplication = app.New
var installFixtures func(context.Context, *pgxpool.Pool) error

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if len(os.Args) > 1 && os.Args[1] == "web" {
		if e := serveWeb(ctx); e != nil {
			log.Fatal(e)
		}
		return
	}
	db, e := store.Open(ctx)
	if e != nil {
		log.Fatal(e)
	}
	defer db.Close()
	cmd := "api"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	if prepareDatabase != nil {
		if err := prepareDatabase(ctx, db, cmd); err != nil {
			log.Fatal(err)
		}
	}
	if cmd == "api" || cmd == "worker" {
		if _, err := published.Current(ctx, db); err != nil {
			log.Fatal("no published metadata; run xh-sky install: ", err)
		}
		// Runtime metadata comes from the latest publication. A dedicated connection
		// listens for later publications; requests also check the version.
		if err := meta.Load(ctx, db); err != nil {
			log.Fatal("load published metadata: ", err)
		}
		listenConfig := db.Config().ConnConfig
		go meta.Watch(ctx, func(ctx context.Context) (*pgx.Conn, error) {
			return pgx.ConnectConfig(ctx, listenConfig.Copy())
		}, log.Printf)
	}
	switch cmd {
	case "install":
		e = store.Install(ctx, db)
	case "migrate":
		e = store.Migrate(ctx, db)
	case "fixtures":
		if installFixtures == nil {
			log.Fatal("fixtures require the xhsky_testfixtures build")
		}
		e = installFixtures(ctx, db)
	case "publish":
		_, e = published.Publish(ctx, db, nil, "command line")
	case "worker":
		workers := 2
		if raw := os.Getenv("XHSKY_WORKERS"); raw != "" {
			workers, e = strconv.Atoi(raw)
			if e != nil || workers < 1 || workers > 4 {
				log.Fatal("XHSKY_WORKERS must be 1..4")
			}
		}
		workerDB := db
		config := db.Config()
		// A handler transaction and its independent heartbeat each need a connection.
		// Leave two more for scheduling and startup acknowledgements.
		if minimum := int32(workers*2 + 2); config.MaxConns < minimum {
			config.MaxConns = minimum
			workerDB, e = pgxpool.NewWithConfig(ctx, config)
			if e != nil {
				log.Fatal(e)
			}
			defer workerDB.Close()
			db.Close()
		}
		application := newApplication(workerDB)
		if err := application.EnsureImageCleanupSchedule(ctx); err != nil {
			log.Fatal(err)
		}
		service := application.System
		service.WorkerTag = os.Getenv("XHSKY_WORKER_TAG")
		// 分发数据: changed records of dispatchable tables go to the Redis cache.
		go func() { _ = application.RunDispatch(ctx) }()
		results := make(chan error, workers)
		for i := 0; i < workers; i++ {
			go func(index int) { results <- service.RunWorker(ctx, fmt.Sprintf("worker-%d-%d", os.Getpid(), index)) }(i)
		}
		for range workers {
			if err := <-results; err != nil {
				e = err
				stop()
			}
		}
	case "api":
		addr := os.Getenv("XHSKY_ADDR")
		if addr == "" {
			addr = "127.0.0.1:8090"
		}
		s := &http.Server{
			Addr:              addr,
			Handler:           newApplication(db),
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       20 * time.Second,
			WriteTimeout:      30 * time.Second,
			IdleTimeout:       60 * time.Second,
		}
		go func() {
			<-ctx.Done()
			c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = s.Shutdown(c)
		}()
		log.Printf("sky-xhsoft-bos API listening on %s", addr)
		e = s.ListenAndServe()
		if errors.Is(e, http.ErrServerClosed) {
			e = nil
		}
	default:
		log.Fatal("usage: xh-sky [api|web|worker|install|migrate|publish]")
	}
	if e != nil {
		log.Fatal(e)
	}
}

// serveWeb serves web/dist (XHSKY_WEB_DIST) on XHSKY_WEB_ADDR (default 0.0.0.0:5180) and proxies
// /api to XHSKY_API_URL (default http://127.0.0.1:8090). No database connection is needed.
func serveWeb(ctx context.Context) error {
	addr := os.Getenv("XHSKY_WEB_ADDR")
	if addr == "" {
		addr = "0.0.0.0:5180"
	}
	dist := os.Getenv("XHSKY_WEB_DIST")
	if dist == "" {
		dist = "../web/dist"
	}
	raw := os.Getenv("XHSKY_API_URL")
	if raw == "" {
		raw = "http://127.0.0.1:8090"
	}
	api, e := url.Parse(raw)
	if e != nil {
		return e
	}
	handler, e := webserve.Handler(dist, api)
	if e != nil {
		return e
	}
	s := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second}
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = s.Shutdown(c)
	}()
	log.Printf("sky-xhsoft-bos web listening on %s (dist %s, api %s)", addr, dist, raw)
	if e = s.ListenAndServe(); errors.Is(e, http.ErrServerClosed) {
		return nil
	}
	return e
}
