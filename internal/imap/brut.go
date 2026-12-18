package imap

// Message entier (en-tetes et corps, tel que le serveur le garde), lu a la
// demande pour etre signale. Le message n'est pas marque comme lu.

import (
	"errors"
	"fmt"
	"strings"
)

// ErrTropGros : le message depasse la taille acceptee.
var ErrTropGros = errors.New("message trop volumineux")

// Brut lit en entier le message uid du dossier ouvert (Examiner), par
// BODY.PEEK. max : taille acceptee, en octets ; au-dela rien n'est rendu
// (ErrTropGros), et le serveur n'envoie jamais plus de max+1 octets.
// ErrMessageAbsent si le message n'est plus dans le dossier.
func (c *Client) Brut(uid uint32, max int) ([]byte, error) {
	if max <= 0 || max >= tailleMaxLitteral {
		return nil, fmt.Errorf("taille maximale hors bornes : %d", max)
	}
	var brut string
	present := false
	if _, err := c.commande(fmt.Sprintf("UID FETCH %d (UID BODY.PEEK[]<0.%d>)", uid, max+1), func(e []noeud) {
		if m, ok := pairesDuMessage(e, uid); ok {
			for k, v := range m {
				if strings.HasPrefix(k, "BODY[") && v.genre == 's' {
					brut, present = v.s, true
				}
			}
		}
	}); err != nil {
		return nil, err
	}
	if !present || brut == "" {
		return nil, ErrMessageAbsent
	}
	if len(brut) > max {
		return nil, ErrTropGros
	}
	return []byte(brut), nil
}
