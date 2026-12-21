// Package server implements the Jotty HTTP application: chi routes,
// middleware (recovery, headers, install gate, auth, CSRF, stats), SSR view
// models, handlers for pages, admin, /api/v1 and feeds, the AI persona
// scheduler and the self-update glue. Handlers validate input and delegate
// persistence to internal/store; they never issue SQL directly.
package server
