// Package frontend embarque l'interface compilee (frontend/dist) pour la
// version web (cmd/purgatorius-web). La version bureau l'embarque de son
// cote, depuis main.go.
package frontend

import "embed"

// Dist : le dossier dist, tel que « npm run build » l'a produit.
//
//go:embed all:dist
var Dist embed.FS
