package cache

import (
	"sort"
	"strings"
)

// Libelles d'une boite Gmail. La synchro range, pour chaque message, les
// libelles que Gmail lui donne : ceux de l'utilisateur et ceux du systeme
// (\Inbox, \Sent, \Draft, \Starred, \Important...). La liste du flanc en fait
// l'equivalent de la liste des dossiers d'une boite Outlook : chaque libelle
// avec ce que la carte en montre, et un clic pour ne garder que ses messages
// (Mots.Libelle). Un message qui porte deux libelles compte sous les deux,
// comme dans Gmail : les nombres de la liste ne s'additionnent pas.

// LibellesSysteme : libelles du systeme proposes dans la liste, dans l'ordre
// ou elle les montre. Les autres libelles du systeme n'y sont pas.
var LibellesSysteme = []string{LibelleReception, `\Sent`, `\Draft`, `\Starred`, `\Important`}

// LibelleReception : le libelle que Gmail donne aux messages de la boite de
// reception.
const LibelleReception = `\Inbox`

// LigneLibelle : un libelle et ce que la carte en montre.
type LigneLibelle struct {
	// Libelle : valeur a passer a Mots.Libelle (LibelleSans pour les
	// messages sans libelle).
	Libelle string `json:"libelle"`
	Nombre  int    `json:"nombre"`
	Taille  int64  `json:"taille"`
}

// ListeLibelles : les libelles de la boite, avec ce que la carte montre de
// chacun (messages hors Purgatoire, memes filtres boite, lecture et recherche
// que Carte ; le filtre par libelle de m est ignore, la liste sert a le
// choisir). Les libelles du systeme d'abord, puis ceux de l'utilisateur par
// nom, puis « sans libelle ». Un libelle dont tous les messages sont filtres
// ou au Purgatoire y reste, a zero.
func (c *Cache) ListeLibelles(boite, lecture string, m Mots) ([]LigneLibelle, error) {
	if err := portee(boite, lecture, nil); err != nil {
		return nil, err
	}
	m.Libelle = ""
	ou, params := clause(boite, lecture, nil)
	ou, params = m.filtrer(ou, params)
	rows, err := c.db.Query(`SELECT l.libelle, COUNT(m.uid), COALESCE(SUM(m.taille), 0)
		FROM libelles l
		LEFT JOIN messages m ON m.uid = l.uid AND `+strings.TrimPrefix(ou, " WHERE ")+`
		GROUP BY l.libelle`, params...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rang := map[string]int{}
	for i, l := range LibellesSysteme {
		rang[l] = i
	}
	systeme := make([]*LigneLibelle, len(LibellesSysteme))
	var perso []LigneLibelle
	for rows.Next() {
		var l LigneLibelle
		if err := rows.Scan(&l.Libelle, &l.Nombre, &l.Taille); err != nil {
			return nil, err
		}
		switch i, connu := rang[l.Libelle]; {
		case connu:
			systeme[i] = &l
		case strings.HasPrefix(l.Libelle, `\`) || l.Libelle == "":
			// Autre libelle du systeme : pas dans la liste.
		default:
			perso = append(perso, l)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(perso, func(i, j int) bool {
		a, b := Plier(perso[i].Libelle), Plier(perso[j].Libelle)
		if a != b {
			return a < b
		}
		return perso[i].Libelle < perso[j].Libelle
	})
	out := []LigneLibelle{}
	for _, l := range systeme {
		if l != nil {
			out = append(out, *l)
		}
	}
	out = append(out, perso...)
	// Sans libelle : compte a part (ce n'est pas un libelle range).
	sans := LigneLibelle{Libelle: LibelleSans}
	m.Libelle = LibelleSans
	ou, params = clause(boite, lecture, nil)
	ou, params = m.filtrer(ou, params)
	if err := c.db.QueryRow("SELECT COUNT(*), COALESCE(SUM(m.taille), 0) FROM messages m"+ou, params...).Scan(&sans.Nombre, &sans.Taille); err != nil {
		return nil, err
	}
	return append(out, sans), nil
}
