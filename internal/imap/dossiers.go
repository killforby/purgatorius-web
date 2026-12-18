package imap

import (
	"errors"
	"strconv"
	"strings"
)

// Lecture d'une boite a dossiers (Outlook.com) : IMAP standard seulement,
// sans les extensions de Gmail. Les messages n'y ont ni X-GM-MSGID ni
// libelles ; chaque dossier a sa propre numerotation (UID, UIDVALIDITY).

// elementsFetchStandard : ce qu'on lit de chaque message, sans extension.
// BODY.PEEK ne marque pas le message comme lu.
const elementsFetchStandard = "(UID RFC822.SIZE INTERNALDATE FLAGS BODYSTRUCTURE BODY.PEEK[HEADER.FIELDS (FROM SUBJECT TO CC)])"

// elementsFetchSansStructure : repli pour un message dont le serveur ne sait
// pas calculer la structure (pieces jointes alors inconnues).
const elementsFetchSansStructure = "(UID RFC822.SIZE INTERNALDATE FLAGS BODY.PEEK[HEADER.FIELDS (FROM SUBJECT TO CC)])"

// RecupererStandard lit les metadonnees des messages d'UID dans ensemble, dans
// le dossier ouvert, et appelle rappel pour chacun. Comme Recuperer, sans les
// elements propres a Gmail : GmMsgID, GmThrID et Libelles restent vides.
// sansStructure renonce a BODYSTRUCTURE (voir elementsFetchSansStructure).
//
// Seules les reponses completes (UID et taille) sont transmises : un FETCH non
// sollicite (drapeaux changes ailleurs) n'est pas un message.
func (c *Client) RecupererStandard(ensemble string, sansStructure bool, rappel func(Message)) error {
	elements := elementsFetchStandard
	if sansStructure {
		elements = elementsFetchSansStructure
	}
	_, err := c.commande("UID FETCH "+ensemble+" "+elements, func(e []noeud) {
		if len(e) >= 3 && strings.EqualFold(e[1].s, "FETCH") && e[2].genre == 'l' && porte(e[2].l, "UID", "RFC822.SIZE", "INTERNALDATE") {
			if m := analyserFetch(e[2].l, c.utf8); m.UID != 0 {
				rappel(m)
			}
		}
	})
	return err
}

// Drapeaux lit l'etat lu / non lu de tous les messages du dossier ouvert et
// appelle rappel pour chacun. Remplace le rattrapage CONDSTORE (Changements)
// sur les serveurs qui ne l'ont pas : la lecture est complete a chaque fois,
// mais ne porte que sur les drapeaux.
func (c *Client) Drapeaux(rappel func(uid uint32, lu bool)) error {
	_, err := c.commande("UID FETCH 1:* (UID FLAGS)", func(e []noeud) {
		if len(e) < 3 || !strings.EqualFold(e[1].s, "FETCH") || e[2].genre != 'l' || !porte(e[2].l, "UID", "FLAGS") {
			return
		}
		var uid uint32
		lu := false
		for i := 0; i+1 < len(e[2].l); i += 2 {
			switch strings.ToUpper(e[2].l[i].s) {
			case "UID":
				u, _ := strconv.ParseUint(e[2].l[i+1].s, 10, 32)
				uid = uint32(u)
			case "FLAGS":
				for _, f := range e[2].l[i+1].l {
					if strings.EqualFold(f.s, `\Seen`) {
						lu = true
					}
				}
			}
		}
		if uid != 0 {
			rappel(uid, lu)
		}
	})
	return err
}

// Empreintes lit la taille et la date de reception des messages d'UID dans
// ensemble, dans le dossier ouvert : UID -> message (UID, Taille, Date). De
// quoi verifier, avant de modifier la boite, qu'un UID designe toujours le
// message que le cache connait. Les UID absents du dossier n'y sont pas.
func (c *Client) Empreintes(ensemble string) (map[uint32]Message, error) {
	out := map[uint32]Message{}
	_, err := c.commande("UID FETCH "+ensemble+" (UID RFC822.SIZE INTERNALDATE)", func(e []noeud) {
		if len(e) >= 3 && strings.EqualFold(e[1].s, "FETCH") && e[2].genre == 'l' && porte(e[2].l, "UID", "INTERNALDATE") {
			if m := analyserFetch(e[2].l, c.utf8); m.UID != 0 {
				out[m.UID] = m
			}
		}
	})
	return out, err
}

// SupprimerDefinitivement efface du dossier ouvert (SELECT) les messages
// d'UID dans ensemble : drapeau \Deleted puis UID EXPUNGE (RFC 4315), qui ne
// purge que ces UID la, pas les autres messages deja marques. Seul le vidage
// de la corbeille l'emploie (paquet synchro, ViderCorbeilleDossiers).
func (c *Client) SupprimerDefinitivement(ensemble string) error {
	if !c.Capacite("UIDPLUS") {
		return errors.New("extension UIDPLUS absente")
	}
	if _, err := c.commande("UID STORE "+ensemble+` +FLAGS.SILENT (\Deleted)`, nil); err != nil {
		return err
	}
	_, err := c.commande("UID EXPUNGE "+ensemble, nil)
	return err
}
