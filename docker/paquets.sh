#!/bin/sh
# Installe les paquets systeme de l'image Docker (appele par le Dockerfile).
#
# L'image de base (jlesage/baseimage-gui) ne cree ses utilisateurs et groupes
# qu'au demarrage du conteneur, et son /var/log pointe vers /config/log, absent
# pendant la construction. Des paquets Ubuntu comptent sur les deux
# (fontconfig-config fait "chown root:staff", d'autres ecrivent dans /var/log).
# Le temps de l'installation, on leur donne les comptes standard d'Ubuntu et un
# vrai /var/log, puis tout est remis comme l'image de base l'avait laisse.
set -eu

mettre_de_cote() {
    if [ -e "$1" ] || [ -L "$1" ]; then mv "$1" "$1.construction"; fi
}

remettre() {
    rm -rf "$1"
    if [ -e "$1.construction" ] || [ -L "$1.construction" ]; then mv "$1.construction" "$1"; fi
}

mettre_de_cote /etc/passwd
mettre_de_cote /etc/group
mettre_de_cote /var/log
cp /usr/share/base-passwd/passwd.master /etc/passwd
cp /usr/share/base-passwd/group.master /etc/group
mkdir -p /var/log

apt-get update
DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends "$@"
rm -rf /var/lib/apt/lists/*

remettre /etc/passwd
remettre /etc/group
remettre /var/log
