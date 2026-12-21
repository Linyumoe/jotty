package server

import (
	"net/http"
	"path"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

func (a *App) buildRouter() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.GetHead)
	r.Use(a.mwRecover)
	r.Use(a.mwHeaders)
	r.Use(a.mwInstallGate)
	r.Use(a.mwAuth)
	r.Use(a.mwCSRF)
	r.Use(a.mwStats)

	r.Get("/__health", a.handleHealth)
	r.Get("/manifest.webmanifest", a.handleManifest)
	r.Get("/sw.js", a.handleServiceWorker)
	r.Get("/", a.handleHome)
	r.Get("/timeline", a.handleTimelineBatch)
	r.Get("/install", a.handleInstallGet)
	r.Post("/install", a.handleInstallPost)
	r.Get("/install.php", a.handleInstallGet)
	r.Post("/install.php", a.handleInstallPost)

	r.Get("/m/{id}", a.handleDetail)
	r.Post("/memo/new", a.handleMemoCreate)
	r.Post("/memo/{id}/edit", a.handleMemoEdit)
	r.Post("/memo/{id}/delete", a.handleMemoDelete)
	r.Post("/memo/{id}/pin", a.handleMemoPin)
	r.Post("/memo/{id}/react", a.handleMemoReact)
	r.Post("/memo/{id}/comments", a.handleCommentCreate)
	r.Post("/memo/{id}/comments/{cid}/delete", a.handleCommentDelete)
	r.Get("/u/{username}", a.handleProfile)
	r.Get("/search", a.handleSearch)
	r.Get("/feed.xml", a.handleFeed)
	r.Get("/media/{key}/{variant}", a.handleMedia)
	r.Get("/avatar/{key}/{variant}", a.handleAvatar)
	r.Post("/media/upload", a.handleMediaUpload)
	r.Post("/media/{key}/delete", a.handleMediaDelete)
	r.Post("/avatar/upload", a.handleAvatarUpload)
	r.Post("/avatar/reset", a.handleAvatarReset)

	r.Get("/login", a.handleLoginGet)
	r.Post("/login", a.handleLoginPost)
	r.Get("/register", a.handleRegisterGet)
	r.Post("/register", a.handleRegisterPost)
	r.Post("/logout", a.handleLogoutPost)
	r.Get("/owner/recover", a.handleRecoverGet)
	r.Post("/owner/recover", a.handleRecoverPost)

	r.Get("/settings", a.handleSettingsGet)
	r.Post("/settings/profile", a.handleSettingsProfile)
	r.Post("/settings/username", a.handleSettingsUsername)
	r.Post("/settings/password", a.handleSettingsPassword)
	r.Post("/settings/title", a.handleSettingsTitle)
	r.Post("/settings/badge", a.handleSettingsBadge)
	r.Get("/recycle", a.handleRecycle)
	r.Post("/recycle/action", a.handleRecycleAction)
	r.Post("/settings/tokens", a.handleSettingsTokenCreate)
	r.Post("/settings/tokens/{id}/revoke", a.handleSettingsTokenRevoke)

	r.Post("/api/preview", a.handlePreview)
	r.Route("/api/v1", func(ar chi.Router) {
		ar.Get("/me", a.handleAPIMe)
		ar.Get("/tags", a.handleAPITags)
		ar.Post("/memos", a.handleAPICreateMemo)
		ar.Get("/memos", a.handleAPIListMemos)
		ar.Get("/memos/{id}", a.handleAPIGetMemo)
		ar.Patch("/memos/{id}", a.handleAPIUpdateMemo)
		ar.Delete("/memos/{id}", a.handleAPIDeleteMemo)
		ar.Post("/memos/{id}/restore", a.handleAPIRestoreMemo)
		ar.Delete("/memos/{id}/purge", a.handleAPIPurgeMemo)
		ar.Post("/memos/{id}/pin", a.handleAPIPinMemo)
		ar.Put("/memos/{id}/reactions", a.handleAPIReactMemo)
	})

	r.Route("/admin", func(ar chi.Router) {
		ar.Use(a.mwOwner)
		ar.Get("/", a.handleAdminDashboard)
		ar.Get("/site", a.handleAdminSite)
		ar.Post("/site", a.handleAdminSitePost)
		ar.Post("/site/app-url", a.handleAdminSiteAppURL)
		ar.Get("/appearance", a.handleAdminAppearance)
		ar.Post("/appearance", a.handleAdminAppearancePost)
		ar.Get("/storage", a.handleAdminStorage)
		ar.Post("/storage", a.handleAdminStoragePost)
		ar.Get("/members", a.handleAdminMembers)
		ar.Post("/members/action", a.handleAdminMembersAction)
		ar.Post("/members/token", a.handleAdminMemberTokenCreate)
		ar.Get("/titles", a.handleAdminTitles)
		ar.Post("/titles/action", a.handleAdminTitlesAction)
		ar.Get("/badges", a.handleAdminBadges)
		ar.Post("/badges/action", a.handleAdminBadgesAction)
		ar.Get("/notes", a.handleAdminNotes)
		ar.Post("/notes/action", a.handleAdminNotesAction)
		ar.Get("/recycle", a.handleAdminRecycle)
		ar.Post("/recycle/action", a.handleRecycleAction)
		ar.Get("/export", a.handleAdminExport)
		ar.Post("/export", a.handleAdminExportPost)
		ar.Post("/import", a.handleAdminImportPost)
		ar.Get("/logs", a.handleAdminLogs)
		ar.Get("/system", a.handleAdminSystem)
		ar.Post("/system/listen", a.handleAdminSystemListen)
		ar.Get("/update", a.handleAdminUpdate)
		ar.Post("/update/check", a.handleAdminUpdateCheck)
		ar.Post("/update/apply", a.handleAdminUpdateApply)
		ar.Get("/ai", a.handleAdminAI)
		ar.Post("/ai/settings", a.handleAdminAISettingsPost)
		ar.Post("/ai/personas", a.handleAdminAIPersonaCreate)
		ar.Post("/ai/personas/{id}", a.handleAdminAIPersonaUpdate)
		ar.Post("/ai/personas/{id}/delete", a.handleAdminAIPersonaDelete)
		ar.Post("/ai/personas/{id}/speak", a.handleAdminAIPersonaSpeak)
		ar.Post("/ai/personas/{id}/avatar", a.handleAdminAIPersonaAvatar)
		ar.Post("/ai/personas/{id}/avatar/reset", a.handleAdminAIPersonaAvatarReset)
		ar.Post("/ai/cards", a.handleAdminAITopicAdd)
		ar.Post("/ai/cards/{id}/delete", a.handleAdminAITopicDelete)
		ar.Post("/ai/run", a.handleAdminAIRunNow)
	})

	r.Handle("/assets/*", a.staticHandler())
	r.NotFound(a.handleNotFound)
	r.MethodNotAllowed(a.handleNotFound)
	return r
}

func (a *App) staticHandler() http.Handler {
	files := http.FileServer(a.staticFS)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/assets/")
		if p == "" || strings.Contains(p, "..") {
			a.handleNotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		clone := r.Clone(r.Context())
		clone.URL.Path = "/" + strings.TrimPrefix(path.Clean("/"+p), "/")
		files.ServeHTTP(w, clone)
	})
}
