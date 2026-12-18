package imap

// Recherche dans le texte des messages, faite par le serveur (SEARCH BODY)
// dans le dossier ouvert. Rien n'est telecharge : le serveur rend les UID des
// messages dont le corps contient les mots.
//
// IMAP ne porte en clair que de l'ASCII. Un mot accentue part en UTF-8, avec
// CHARSET UTF-8 et un litteral ; les serveurs qui ne connaissent que
// l'US-ASCII le refusent (Exchange et Outlook.com : « NO [BADCHARSET
// (US-ASCII)] »), ce que ErrJeuDeCaracteres signale a l'appelant.

import (
	"errors"
	"fmt"
	"strings"
)

// ErrJeuDeCaracteres : le serveur ne cherche que des mots en ASCII.
var ErrJeuDeCaracteres = errors.New("le serveur ne cherche que des mots sans accent")

func estASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 || s[i] < 0x20 || s[i] == 0x7f {
			return false
		}
	}
	return true
}

// RechercherCorps renvoie les UID des messages du dossier ouvert dont le
// texte contient tous les mots. ErrJeuDeCaracteres : un mot n'est pas en
// ASCII et le serveur refuse l'UTF-8 (a l'appelant de reessayer sans accents).
func (c *Client) RechercherCorps(mots []string) ([]uint32, error) {
	if len(mots) == 0 {
		return nil, errors.New("recherche sans mot")
	}
	ascii := true
	for _, m := range mots {
		if m == "" || strings.ContainsAny(m, "\r\n") {
			return nil, errors.New("mot de recherche invalide")
		}
		ascii = ascii && estASCII(m)
	}
	// ASCII, ou session UTF8=ACCEPT (les chaines entre guillemets y portent
	// de l'UTF-8, et CHARSET y est interdit).
	if ascii || c.utf8 {
		criteres := make([]string, len(mots))
		for i, m := range mots {
			criteres[i] = "BODY " + citer(m)
		}
		return c.RechercherUID(strings.Join(criteres, " "))
	}
	if c.sansUTF8 {
		return nil, ErrJeuDeCaracteres
	}
	// Chaque mot en litteral : la commande s'ecrit en plusieurs lignes, la
	// suivante a chaque invitation « + » du serveur.
	lignes := make([]string, 0, len(mots)+1)
	ligne := "UID SEARCH CHARSET UTF-8"
	for _, m := range mots {
		lignes = append(lignes, fmt.Sprintf("%s BODY {%d}", ligne, len(m)))
		ligne = m
	}
	lignes = append(lignes, ligne)
	var uids []uint32
	suivante := 1
	_, err := c.commandeSuite(lignes[0], func(e []noeud) {
		uids = append(uids, uidsDeRecherche(e)...)
	}, func(string) string {
		if suivante >= len(lignes) {
			return ""
		}
		suivante++
		return lignes[suivante-1]
	})
	var es *ErreurServeur
	if errors.As(err, &es) {
		// Refus du jeu de caracteres (NO [BADCHARSET]) ou de la syntaxe (BAD) :
		// ce serveur n'aura que de l'ASCII pour le reste de la session.
		c.sansUTF8 = true
		return nil, ErrJeuDeCaracteres
	}
	return uids, err
}
