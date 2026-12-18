package imap

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

// ErrSansXOAUTH2 : le serveur n'annonce pas le mecanisme XOAUTH2.
var ErrSansXOAUTH2 = errors.New("le serveur n'annonce pas AUTH=XOAUTH2")

// AuthentifierOAuth ouvre la session avec un jeton d'acces OAuth 2.0
// (AUTHENTICATE XOAUTH2, le mecanisme de Microsoft et de Google), puis
// recharge les capacites comme Authentifier.
//
// La reponse SASL part avec la commande quand le serveur annonce SASL-IR,
// sinon apres son defi « + ». En cas de refus, certains serveurs envoient
// d'abord un defi d'erreur (JSON en base64) : on y repond par une ligne vide
// et le serveur conclut par NO. Ni le jeton ni la reponse SASL n'apparaissent
// dans une erreur.
func (c *Client) AuthentifierOAuth(adresse, jeton string) error {
	if adresse == "" || jeton == "" || strings.ContainsAny(adresse+jeton, "\r\n\x01") {
		return errors.New("identifiants invalides")
	}
	if _, err := c.commande("CAPABILITY", nil); err != nil {
		return err
	}
	if !c.Capacite("AUTH=XOAUTH2") {
		return ErrSansXOAUTH2
	}
	reponse := base64.StdEncoding.EncodeToString([]byte("user=" + adresse + "\x01auth=Bearer " + jeton + "\x01\x01"))
	cmd := "AUTHENTICATE XOAUTH2"
	envoyee := false
	if c.Capacite("SASL-IR") {
		cmd += " " + reponse
		envoyee = true
	}
	motif := "" // defi d'erreur du serveur, decode
	_, err := c.commandeSuite(cmd, nil, func(defi string) string {
		if !envoyee {
			envoyee = true
			return reponse
		}
		if b, errB := base64.StdEncoding.DecodeString(defi); errB == nil {
			motif = string(b)
		}
		return ""
	})
	if err != nil {
		var es *ErreurServeur
		if errors.As(err, &es) {
			texte := es.Texte
			if motif != "" {
				texte += " " + motif
			}
			es.Texte = borner(masquerJeton(texte, jeton, reponse), 300)
			if es.Statut == "NO" {
				return fmt.Errorf("%w (%s)", ErrAuthentification, es.Texte)
			}
		}
		return err
	}
	return c.apresAuthentification()
}

// masquerJeton retire le jeton et la reponse SASL d'un texte venu du serveur.
func masquerJeton(texte string, secrets ...string) string {
	for _, s := range secrets {
		if s != "" {
			texte = strings.ReplaceAll(texte, s, "***")
		}
	}
	return texte
}

// borner coupe un texte a n octets (texte du serveur affiche dans l'IHM).
func borner(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "") + "…"
}
