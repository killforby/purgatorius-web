#!/bin/sh
# Lancement de Purgatorius dans l'image Docker (bureau web). Les donnees
# (comptes, cache, journal purgatorius.log) vont sous /config/xdg/data/purgatorius.

# Rendu logiciel : pas de carte graphique dans le conteneur.
export WEBKIT_DISABLE_COMPOSITING_MODE=1
export WEBKIT_DISABLE_DMABUF_RENDERER=1
# Pas de bus d'accessibilite dans le conteneur : evite ses avertissements.
export NO_AT_BRIDGE=1

exec /opt/purgatorius/purgatorius
