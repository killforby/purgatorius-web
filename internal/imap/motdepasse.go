package imap

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ErrSansMotDePasse : le serveur n'accepte aucune connexion par mot de passe
// (ni AUTH=PLAIN ni LOGIN).
var ErrSansMotDePasse = errors.New("le serveur n'accepte pas la connexion par mot de passe")

// AuthentifierMotDePasse ouvre la session d'une boite IMAP ordinaire (Orange,
// Free, Infomaniak...) avec son identifiant et son mot de passe, puis recharge
// les capacites comme Authentifier.
//
// A la difference d'Authentifier (mot de passe d'application de Gmail, dont
// les espaces ne sont que de l'affichage), le mot de passe part tel qu'il a
// ete saisi, espaces et accents compris. AUTHENTICATE PLAIN quand le serveur
// l'annonce (tout caractere y passe, en base64) ; sinon LOGIN, entre
// guillemets pour de l'ASCII simple, en litteraux pour le reste. Ni le mot de
// passe ni la reponse SASL n'apparaissent dans une erreur.
func (c *Client) AuthentifierMotDePasse(identifiant, motDePasse string) error {
	if identifiant == "" || motDePasse == "" || strings.ContainsAny(identifiant+motDePasse, "\r\n\x00") {
		return errors.New("identifiants invalides")
	}
	if _, err := c.commande("CAPABILITY", nil); err != nil {
		return err
	}
	var err error
	switch {
	case c.Capacite("AUTH=PLAIN"):
		err = c.authentifierPlain(identifiant, motDePasse)
	case c.Capacite("LOGINDISABLED"):
		return ErrSansMotDePasse
	default:
		err = c.login(identifiant, motDePasse)
	}
	if err != nil {
		return err
	}
	return c.apresAuthentification()
}

// authentifierPlain : AUTHENTICATE PLAIN (RFC 4616), reponse avec la commande
// si le serveur annonce SASL-IR, apres son defi « + » sinon.
func (c *Client) authentifierPlain(identifiant, motDePasse string) error {
	reponse := base64.StdEncoding.EncodeToString([]byte("\x00" + identifiant + "\x00" + motDePasse))
	cmd := "AUTHENTICATE PLAIN"
	envoyee := false
	if c.Capacite("SASL-IR") {
		cmd += " " + reponse
		envoyee = true
	}
	_, err := c.commandeSuite(cmd, nil, func(string) string {
		if !envoyee {
			envoyee = true
			return reponse
		}
		return "*" // defi inattendu : l'echange est abandonne (RFC 3501)
	})
	return refusMotDePasse(err, motDePasse, reponse)
}

// login : commande LOGIN. Un identifiant ou un mot de passe qui sort de
// l'ASCII imprimable part en litteral (octets comptes), que tout serveur
// accepte, plutot qu'entre guillemets.
func (c *Client) login(identifiant, motDePasse string) error {
	if simple(identifiant) && simple(motDePasse) {
		_, err := c.commande("LOGIN "+citer(identifiant)+" "+citer(motDePasse), nil)
		return refusMotDePasse(err, motDePasse)
	}
	etape := 0
	_, err := c.commandeSuite("LOGIN {"+strconv.Itoa(len(identifiant))+"}", nil, func(string) string {
		etape++
		switch etape {
		case 1:
			return identifiant + " {" + strconv.Itoa(len(motDePasse)) + "}"
		case 2:
			return motDePasse
		}
		return ""
	})
	return refusMotDePasse(err, motDePasse)
}

// simple : ASCII imprimable seulement (ce qu'une chaine entre guillemets
// porte sans risque).
func simple(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7e {
			return false
		}
	}
	return true
}

// refusMotDePasse classe l'echec d'une connexion par mot de passe : le texte
// du serveur est nettoye des secrets (s'il recopiait la commande, il porterait
// le mot de passe, affiche ensuite dans l'interface), et un NO devient
// ErrAuthentification.
func refusMotDePasse(err error, secrets ...string) error {
	var es *ErreurServeur
	if err == nil || !errors.As(err, &es) {
		return err
	}
	es.Texte = borner(masquerJeton(es.Texte, secrets...), 300)
	if es.Statut == "NO" {
		return fmt.Errorf("%w (%s)", ErrAuthentification, es.Texte)
	}
	return err
}
