package cache

// Actions sur des messages choisis dans la liste d'une boite a dossiers
// (Outlook) : de quoi les retrouver dans la boite pour les deplacer, et de
// quoi savoir qui les a envoyes pour s'en desabonner.

import (
	"sort"
	"strings"
)

// CiblesDuDossier : des messages choisis, dans leur dossier.
type CiblesDuDossier struct {
	Dossier Dossier
	Cibles  []CibleDossier
}

// CiblesParUIDs range par dossier les messages designes par leur numero du
// cache, avec de quoi verifier aupres du serveur que chacun est toujours le
// meme message. Les numeros inconnus sont ignores. Dossiers par nom, messages
// par UID IMAP.
func (c *Cache) CiblesParUIDs(uids []uint32) ([]CiblesDuDossier, error) {
	if tous, ok, err := c.DossierTous(); err != nil {
		return nil, err
	} else if ok {
		return c.ciblesDeTous(tous, uids)
	}
	parDossier := map[int64]*CiblesDuDossier{}
	for debut := 0; debut < len(uids); debut += lotSQL {
		part := uids[debut:min(debut+lotSQL, len(uids))]
		params := make([]any, len(part))
		for i, u := range part {
			params[i] = u
		}
		marques := strings.TrimSuffix(strings.Repeat("?,", len(part)), ",")
		rows, err := c.db.Query(`SELECT d.id, d.nom, d.role, d.uidvalidity, m.uid, m.gm_msgid, m.taille, x.uid_imap, m.date
			FROM messages m JOIN dossiers_messages x ON x.uid = m.uid JOIN dossiers d ON d.id = x.dossier
			WHERE m.uid IN (`+marques+`) AND m.gm_msgid <> 0`, params...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var d Dossier
			var x CibleDossier
			if err := rows.Scan(&d.ID, &d.Nom, &d.Role, &d.UIDValidity, &x.UID, &x.GmMsgID, &x.Taille, &x.UIDIMAP, &x.Date); err != nil {
				rows.Close()
				return nil, err
			}
			l := parDossier[d.ID]
			if l == nil {
				l = &CiblesDuDossier{Dossier: d}
				parDossier[d.ID] = l
			}
			l.Cibles = append(l.Cibles, x)
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	out := make([]CiblesDuDossier, 0, len(parDossier))
	for _, l := range parDossier {
		// Un meme numero donne deux fois ne compte qu'une fois.
		sort.Slice(l.Cibles, func(i, j int) bool { return l.Cibles[i].UIDIMAP < l.Cibles[j].UIDIMAP })
		uniques := l.Cibles[:0]
		for i, x := range l.Cibles {
			if i == 0 || x.UIDIMAP != l.Cibles[i-1].UIDIMAP {
				uniques = append(uniques, x)
			}
		}
		l.Cibles = uniques
		out = append(out, *l)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Dossier.Nom < out[j].Dossier.Nom })
	return out, nil
}

// ciblesDeTous : CiblesParUIDs pour une boite Gmail. Tous les messages sont
// dans son dossier unique, sous leur numero du cache.
func (c *Cache) ciblesDeTous(tous Dossier, uids []uint32) ([]CiblesDuDossier, error) {
	l := CiblesDuDossier{Dossier: tous}
	vus := map[uint32]bool{}
	for debut := 0; debut < len(uids); debut += lotSQL {
		part := uids[debut:min(debut+lotSQL, len(uids))]
		params := make([]any, len(part))
		for i, u := range part {
			params[i] = u
		}
		marques := strings.TrimSuffix(strings.Repeat("?,", len(part)), ",")
		rows, err := c.db.Query(`SELECT uid, gm_msgid, taille, date FROM messages
			WHERE uid IN (`+marques+`) AND gm_msgid <> 0`, params...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var x CibleDossier
			if err := rows.Scan(&x.UID, &x.GmMsgID, &x.Taille, &x.Date); err != nil {
				rows.Close()
				return nil, err
			}
			if x.UIDIMAP = x.UID; !vus[x.UID] {
				vus[x.UID] = true
				l.Cibles = append(l.Cibles, x)
			}
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	if len(l.Cibles) == 0 {
		return []CiblesDuDossier{}, nil
	}
	sort.Slice(l.Cibles, func(i, j int) bool { return l.Cibles[i].UIDIMAP < l.Cibles[j].UIDIMAP })
	return []CiblesDuDossier{l}, nil
}

// ExpediteurChoisi : un expediteur de messages choisis.
type ExpediteurChoisi struct {
	Adresse string
	Nom     string
	// Messages et Taille : tout ce que la carte montre de cet expediteur
	// (hors Purgatoire), pas seulement les messages choisis.
	Messages int
	Taille   int64
	// Dernier : numero du cache de son message recu le plus recent.
	Dernier uint32
}

// ExpediteursDe rend les expediteurs des messages recus parmi uids, ceux qui
// ont le plus de messages choisis d'abord, max au plus ; autres compte ceux
// qui depassent. Les messages envoyes ou en brouillon n'ont pas d'expediteur
// dont se desabonner, ni ceux de l'adresse sauf (celle du compte : un
// message qu'il s'est envoye, ou qui attend dans la boite d'envoi).
func (c *Cache) ExpediteursDe(uids []uint32, max int, sauf string) (liste []ExpediteurChoisi, autres int, err error) {
	choisis := map[string]int{}
	for debut := 0; debut < len(uids); debut += lotSQL {
		part := uids[debut:min(debut+lotSQL, len(uids))]
		params := make([]any, len(part))
		for i, u := range part {
			params[i] = u
		}
		marques := strings.TrimSuffix(strings.Repeat("?,", len(part)), ",")
		rows, err := c.db.Query("SELECT expediteur, COUNT(*) FROM messages WHERE uid IN ("+marques+") AND boite = 'recu' AND expediteur <> '' GROUP BY expediteur", params...)
		if err != nil {
			return nil, 0, err
		}
		for rows.Next() {
			var adresse string
			var n int
			if err := rows.Scan(&adresse, &n); err != nil {
				rows.Close()
				return nil, 0, err
			}
			if !strings.EqualFold(adresse, sauf) {
				choisis[adresse] += n
			}
		}
		if err := rows.Close(); err != nil {
			return nil, 0, err
		}
		if err := rows.Err(); err != nil {
			return nil, 0, err
		}
	}
	adresses := make([]string, 0, len(choisis))
	for a := range choisis {
		adresses = append(adresses, a)
	}
	sort.Slice(adresses, func(i, j int) bool {
		if choisis[adresses[i]] != choisis[adresses[j]] {
			return choisis[adresses[i]] > choisis[adresses[j]]
		}
		return adresses[i] < adresses[j]
	})
	if max > 0 && len(adresses) > max {
		autres = len(adresses) - max
		adresses = adresses[:max]
	}
	liste = make([]ExpediteurChoisi, 0, len(adresses))
	for _, a := range adresses {
		e := ExpediteurChoisi{Adresse: a}
		if err := c.db.QueryRow("SELECT COUNT(*), COALESCE(SUM(m.taille), 0), COALESCE(MAX(m.nom_expediteur), '') FROM messages m WHERE m.expediteur = ? AND "+horsPurgatoire, a).
			Scan(&e.Messages, &e.Taille, &e.Nom); err != nil {
			return nil, 0, err
		}
		if err := c.db.QueryRow("SELECT uid FROM messages WHERE expediteur = ? AND boite = 'recu' ORDER BY date DESC, uid DESC LIMIT 1", a).Scan(&e.Dernier); err != nil {
			return nil, 0, err
		}
		liste = append(liste, e)
	}
	return liste, autres, nil
}
