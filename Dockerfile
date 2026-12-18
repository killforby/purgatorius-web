# Purgatorius dans un bureau web (noVNC), pour un serveur sans ecran (Unraid,
# NAS...) : l'application s'ouvre dans un navigateur, sur le port 5800.
#
#   docker build -t purgatorius .
#   docker run -d --name purgatorius -p 5800:5800 -v /chemin/config:/config purgatorius
#
# Voir FORK.md pour les reglages (acces protege, identifiant Microsoft).
# Rien ici n'exige BuildKit : le constructeur classique de Docker suffit.

# --- Go : repris de l'image officielle. « 1.27 » y designe le dernier
# correctif de la serie (1.27.5, puis 1.27.6...) : chaque construction prend
# les corrections de securite de la bibliotheque standard parues depuis, sans
# rien changer ici. La serie doit etre celle de go.mod (verifie plus bas).
ARG GO_SERIE=1.27
FROM golang:${GO_SERIE} AS go

# --- Node.js : repris de l'image officielle (le depot demande Node 22+).
FROM node:22-bookworm-slim AS node

# --- Compilation. Meme distribution que l'image finale : le binaire est lie
# aux bibliotheques GTK et WebKitGTK qu'il y retrouvera.
FROM ubuntu:24.04 AS compilation
ARG WAILS_VERSION=v2.17.1
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates curl git build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev \
 && rm -rf /var/lib/apt/lists/*
COPY --from=node /usr/local/bin/node /usr/local/bin/node
COPY --from=node /usr/local/lib/node_modules /usr/local/lib/node_modules
RUN ln -s ../lib/node_modules/npm/bin/npm-cli.js /usr/local/bin/npm \
 && ln -s ../lib/node_modules/npm/bin/npx-cli.js /usr/local/bin/npx

COPY --from=go /usr/local/go /usr/local/go
# GOTOOLCHAIN=local : Go ne va pas chercher une autre version de lui-meme.
ENV PATH=/usr/local/go/bin:/root/go/bin:$PATH GOTOOLCHAIN=local

WORKDIR /src
# Les deux couches suivantes ne sont refaites que si go.mod ou go.sum changent.
COPY go.mod go.sum ./
# La serie de Go installee est-elle celle que go.mod demande ? Sinon la
# construction s'arrete ici, en disant quoi changer.
RUN voulu="$(awk '$1 == "go" { print $2 }' go.mod | cut -d. -f1,2)" \
 && eu="$(go env GOVERSION | sed 's/^go//' | cut -d. -f1,2)" \
 && if [ -z "$voulu" ] || [ "$voulu" != "$eu" ]; then echo "Go $eu installe, go.mod demande la serie $voulu : construire avec --build-arg GO_SERIE=$voulu" >&2; exit 1; fi \
 && go version
RUN go install "github.com/wailsapp/wails/v2/cmd/wails@${WAILS_VERSION}" && go mod download

COPY . .
# Tests du depot, a la demande : docker build --build-arg VERIFIER=1 ...
ARG VERIFIER=0
RUN if [ "$VERIFIER" = "1" ]; then go vet -tags webkit2_41 ./... && go test -tags webkit2_41 ./...; fi
# Memes options que la CI du depot (WebKitGTK 4.1). wails build installe et
# compile le front (npm ci, npm run build), puis le binaire.
RUN wails build -clean -tags webkit2_41

# --- Image finale : bureau web de jlesage/baseimage-gui et l'application.
FROM jlesage/baseimage-gui:ubuntu-24.04-v4
# Paquets systeme : WebKitGTK (qui amene GTK), les certificats, une police de
# secours, et dbus-x11, le bus de session D-Bus que demande GTK (sans lui, apt
# choisit dbus-user-session, qui tire systemd). Voir docker/paquets.sh.
COPY docker/paquets.sh /tmp/paquets.sh
RUN sh /tmp/paquets.sh ca-certificates dbus-x11 libwebkit2gtk-4.1-0 fonts-dejavu-core && rm /tmp/paquets.sh
COPY --from=compilation /src/build/bin/Purgatorius /opt/purgatorius/purgatorius
COPY docker/startapp.sh /startapp.sh
RUN chmod 755 /startapp.sh /opt/purgatorius/purgatorius && set-cont-env APP_NAME "Purgatorius"
