package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"runtime/debug"
	"softside/forwardEmail"
	"softside/softmail"
)

func main() {
	runService()
}

func runService() {
	log.Println("Starting website")

	rawCtx := softmail.NewRawRequestCtx()
	// Run only one set of mail workers during the migration.
	if os.Getenv("SOFTSIDE_BACKGROUND_ENABLED") != "false" {
		if !rawCtx.DevMode {
			go softmail.StartSqs()
			go forwardEmail.StartSmtpServer()
		}
		go rawCtx.StartEmailScheduler()
	}

	// Start the website
	startWebsite()
}

func startWebsite() {
	// Check database connectivity without recording a page view.
	http.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		var result int
		_, err := softmail.SoftsideDB.WithContext(r.Context()).QueryOne(&result, "SELECT 1 FROM pg_catalog.pg_class WHERE oid = 'public.list_members'::regclass")
		if err != nil || result != 1 {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	registerHandler("/yes-please/", softmail.Resubscribe, false)
	registerHandler("/bye/", softmail.Unsubscribe, false)
	registerHandler("/join/", softmail.Join, false)
	registerHandler("/request-login-link/", softmail.RequestLoginLink, true)
	registerHandler("/favicon.ico", HandleFavicon, false)
	registerHandler("/gen_link", softmail.GenerateTrackingLink, false)
	registerHandler("/ping", softmail.TrackTimeOnPage, false)
	registerHandler("/", softmail.HandleNormalRequest, false)
	log.Fatal(http.ListenAndServe(":8080", nil))
}

func HandleFavicon(ctx *softmail.RequestContext) {
	http.Redirect(ctx.W, ctx.R, softmail.FavIconUrl, http.StatusTemporaryRedirect)
}

func registerHandler(pattern string, httpHandler func(ctx *softmail.RequestContext), initCtx bool) {
	http.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		ctx := softmail.NewRequestCtx(w, r, initCtx)
		defer func() {
			stack := debug.Stack()
			if r := recover(); r != nil {
				ctx.SendUserFacingError("ERROR processing pattern: "+pattern, fmt.Sprintf("%v\n%s", r, string(stack)))
			}
		}()

		httpHandler(ctx)
	})
}
