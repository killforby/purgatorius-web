#!/bin/sh
# notes-version.sh VERSION [FICHIER]
#
# Ecrit les notes de la version VERSION, telles que le journal des versions
# (CHANGELOG.md par defaut) les donne : le texte qui suit le titre
# « ## VERSION », suivi ou non d'une date entre parentheses, jusqu'au titre de
# la version suivante.
#
# Sort en erreur si la version n'a pas d'entree ou si son entree est vide : le
# flux de publication (image-web.yml) s'en sert pour refuser de publier une
# version sans notes, puis pour ecrire sa page « Releases ».
set -eu

version="${1:-}"
fichier="${2:-CHANGELOG.md}"

case "$version" in
  '' | *[!0-9.]*)
    echo "usage : notes-version.sh VERSION [FICHIER]  (VERSION : 1.2.3)" >&2
    exit 2
    ;;
esac
if [ ! -r "$fichier" ]; then
  echo "$fichier introuvable" >&2
  exit 1
fi

# Un titre « ## » ouvre ou ferme l'entree ; seul le titre exact de la version
# compte (« 1.0.1 » n'est pas « 1.0.10 »). Les lignes vides du debut sont
# sautees ; celles de la fin tombent avec la substitution de commande.
notes="$(awk -v v="$version" '
  { sub(/\r$/, "") }
  /^## / {
    titre = substr($0, 4)
    sub(/[ \t]+$/, "", titre)
    dans = (titre == v || index(titre, v " ") == 1)
    debut = 0
    next
  }
  dans {
    if (!debut && $0 ~ /^[ \t]*$/) next
    debut = 1
    print
  }
' "$fichier")"

if [ -z "$notes" ]; then
  echo "$fichier n'a pas d'entree pour la version $version (titre attendu : « ## $version (date) », suivi de ses notes)" >&2
  exit 1
fi
printf '%s\n' "$notes"
