package imap

// En-tetes de liste de diffusion d'un message : ce qu'il annonce pour s'en
// desabonner (List-Unsubscribe, RFC 2369 ; List-Unsubscribe-Post, RFC 8058).
// Lus a la demande dans le dossier ouvert, sans marquer le message comme lu.

import (
	"fmt"
	"net/mail"
	"strings"
)

// EntetesListe : valeurs brutes des deux en-tetes ("" : absent).
type EntetesListe struct {
	Desinscription string // List-Unsubscribe
	Poste          string // List-Unsubscribe-Post
}

// EntetesListe lit les en-tetes de desinscription du message uid du dossier
// ouvert (Examiner). ErrMessageAbsent si le message n'y est plus.
func (c *Client) EntetesListe(uid uint32) (EntetesListe, error) {
	var brut string
	present := false
	if _, err := c.commande(fmt.Sprintf("UID FETCH %d (UID BODY.PEEK[HEADER.FIELDS (LIST-UNSUBSCRIBE LIST-UNSUBSCRIBE-POST)])", uid), func(e []noeud) {
		if m, ok := pairesDuMessage(e, uid); ok {
			present = true
			for k, v := range m {
				if strings.HasPrefix(k, "BODY[") && v.genre == 's' {
					brut = v.s
				}
			}
		}
	}); err != nil {
		return EntetesListe{}, err
	}
	if !present {
		return EntetesListe{}, ErrMessageAbsent
	}
	var e EntetesListe
	if m, err := mail.ReadMessage(strings.NewReader(brut + "\r\n")); err == nil {
		e.Desinscription, e.Poste = m.Header.Get("List-Unsubscribe"), m.Header.Get("List-Unsubscribe-Post")
	}
	return e, nil
}
