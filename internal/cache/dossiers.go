package cache

// Boites a dossiers (Outlook.com). Gmail expose toute la boite dans un seul
// dossier (« Tous les messages »), ou l'UID IMAP designe un message : il sert
// de cle au cache. Une boite a dossiers numerote ses messages dossier par
// dossier. Le cache leur donne donc un numero local (colonne uid, sans rapport
// avec l'UID IMAP, jamais reattribue) et garde a part, dans dossiers_messages,
// le dossier et l'UID IMAP de chacun.
//
// L'identifiant stable qui sert au Purgatoire (colonne gm_msgid, le
// X-GM-MSGID chez Gmail) est derive du dossier, de sa UIDVALIDITY et de l'UID
// IMAP (IdentifiantStable) : il designe le meme message tant que celui-ci ne
// change pas de dossier.
//
// Ces tables sont creees a l'ouverture, hors des migrations : l'empreinte du
// schema ne change pas, un cache Gmail existant n'est pas recree.

import (
	"database/sql"
	"errors"
	"hash/fnv"
	"strconv"
	"strings"

	"github.com/louis49/purgatorius/internal/imap"
)

const schemaDossiers = `CREATE TABLE IF NOT EXISTS dossiers (
	id          INTEGER PRIMARY KEY,
	nom         TEXT NOT NULL UNIQUE,
	role        TEXT NOT NULL DEFAULT '',
	uidvalidity INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS dossiers_messages (
	uid      INTEGER PRIMARY KEY REFERENCES messages(uid) ON DELETE CASCADE,
	dossier  INTEGER NOT NULL REFERENCES dossiers(id) ON DELETE CASCADE,
	uid_imap INTEGER NOT NULL,
	UNIQUE (dossier, uid_imap)
);`

// axeDossier : expression SQL de l'axe « dossier » (alias m), vide pour un
// message sans dossier (Gmail).
const axeDossier = "COALESCE((SELECT d.nom FROM dossiers_messages x JOIN dossiers d ON d.id = x.dossier WHERE x.uid = m.uid), '')"

// Roles de dossier qui decident de la boite d'un message (filtre recu /
// envoye / brouillon). Memes valeurs que dans le paquet microsoft.
const (
	RoleEnvoyes    = "envoyes"
	RoleBrouillons = "brouillons"
)

// cleProchainUID : numero local du prochain message d'une boite a dossiers
// (table meta). Les numeros ne sont jamais reattribues : l'interface peut en
// garder d'anciens, qui ne doivent pas designer un autre message.
const cleProchainUID = "dossiers_prochain_uid"

// Dossier : un dossier de la boite, tel que le cache le connait.
type Dossier struct {
	ID          int64
	Nom         string
	Role        string // voir le paquet microsoft ("" : dossier ordinaire)
	UIDValidity uint32
}

// IdentifiantStable derive l'identifiant d'un message de son dossier, de la
// UIDVALIDITY du dossier et de son UID IMAP. Toujours strictement positif (un
// identifiant nul veut dire « inconnu » dans le cache).
func IdentifiantStable(dossier string, uidvalidity, uid uint32) uint64 {
	h := fnv.New64a()
	h.Write([]byte(dossier))
	h.Write([]byte{0})
	h.Write([]byte(strconv.FormatUint(uint64(uidvalidity), 10)))
	h.Write([]byte{0})
	h.Write([]byte(strconv.FormatUint(uint64(uid), 10)))
	id := h.Sum64() &^ (1 << 63)
	if id == 0 {
		id = 1
	}
	return id
}

// libellesDossier : libelles donnes aux messages d'un dossier. Le libelle
// systeme decide de la boite (voir Boite) ; le nom du dossier s'affiche comme
// un libelle de l'utilisateur.
func libellesDossier(d Dossier) []string {
	switch d.Role {
	case RoleEnvoyes:
		return []string{`\Sent`, d.Nom}
	case RoleBrouillons:
		return []string{`\Draft`, d.Nom}
	}
	return []string{d.Nom}
}

// Dossiers renvoie les dossiers connus du cache, par nom.
func (c *Cache) Dossiers() ([]Dossier, error) {
	rows, err := c.db.Query("SELECT id, nom, role, uidvalidity FROM dossiers ORDER BY nom")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Dossier
	for rows.Next() {
		var d Dossier
		if err := rows.Scan(&d.ID, &d.Nom, &d.Role, &d.UIDValidity); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// OuvrirDossier renvoie le dossier nom, cree au besoin, et met a jour son
// role. Si sa UIDVALIDITY a change, ses UID ne designent plus les memes
// messages : ceux du cache sont effaces (vide vaut alors vrai) et tout le
// dossier sera relu.
func (c *Cache) OuvrirDossier(nom, role string, uidvalidity uint32) (d Dossier, vide bool, err error) {
	if nom == "" {
		return d, false, errors.New("dossier sans nom")
	}
	tx, err := c.db.Begin()
	if err != nil {
		return d, false, err
	}
	defer tx.Rollback()
	d = Dossier{Nom: nom, Role: role, UIDValidity: uidvalidity}
	var ancienne uint32
	switch err := tx.QueryRow("SELECT id, uidvalidity FROM dossiers WHERE nom = ?", nom).Scan(&d.ID, &ancienne); {
	case errors.Is(err, sql.ErrNoRows):
		r, err := tx.Exec("INSERT INTO dossiers(nom, role, uidvalidity) VALUES (?, ?, ?)", nom, role, uidvalidity)
		if err != nil {
			return d, false, err
		}
		if d.ID, err = r.LastInsertId(); err != nil {
			return d, false, err
		}
	case err != nil:
		return d, false, err
	default:
		if ancienne != uidvalidity {
			r, err := tx.Exec("DELETE FROM messages WHERE uid IN (SELECT uid FROM dossiers_messages WHERE dossier = ?)", d.ID)
			if err != nil {
				return d, false, err
			}
			if n, _ := r.RowsAffected(); n > 0 {
				vide = true
			}
		}
		if _, err := tx.Exec("UPDATE dossiers SET role = ?, uidvalidity = ? WHERE id = ?", role, uidvalidity, d.ID); err != nil {
			return d, false, err
		}
	}
	return d, vide, tx.Commit()
}

// UIDsDossier renvoie les UID IMAP des messages du dossier presents dans le
// cache.
func (c *Cache) UIDsDossier(id int64) (map[uint32]bool, error) {
	rows, err := c.db.Query("SELECT uid_imap FROM dossiers_messages WHERE dossier = ?", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uint32]bool{}
	for rows.Next() {
		var u uint32
		if err := rows.Scan(&u); err != nil {
			return nil, err
		}
		out[u] = true
	}
	return out, rows.Err()
}

// EnregistrerDossier insere ou remplace des messages du dossier d, dans une
// seule transaction. Le champ UID de chaque message est son UID IMAP dans ce
// dossier ; GmMsgID, GmThrID et Libelles sont ignores et remplaces par
// l'identifiant stable et les libelles du dossier.
func (c *Cache) EnregistrerDossier(d Dossier, msgs []imap.Message) error {
	if len(msgs) == 0 {
		return nil
	}
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	prochain := uint32(1)
	var brut string
	switch err := tx.QueryRow("SELECT valeur FROM meta WHERE cle = ?", cleProchainUID).Scan(&brut); {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return err
	default:
		v, err := strconv.ParseUint(brut, 10, 32)
		if err != nil || v == 0 {
			return errors.New("numerotation locale des messages illisible")
		}
		prochain = uint32(v)
	}
	connu, err := tx.Prepare("SELECT uid FROM dossiers_messages WHERE dossier = ? AND uid_imap = ?")
	if err != nil {
		return err
	}
	defer connu.Close()
	libelles := libellesDossier(d)
	locaux := make([]imap.Message, len(msgs))
	attribues := map[uint32]uint32{} // UID IMAP -> numero local, pour un message present deux fois dans le lot
	for i, m := range msgs {
		local, vu := attribues[m.UID]
		if !vu {
			switch err := connu.QueryRow(d.ID, m.UID).Scan(&local); {
			case errors.Is(err, sql.ErrNoRows):
				if prochain == 0 { // 4 milliards de messages : la numerotation est epuisee
					return errors.New("numerotation locale des messages epuisee")
				}
				local = prochain
				prochain++
			case err != nil:
				return err
			}
			attribues[m.UID] = local
		}
		stable := IdentifiantStable(d.Nom, d.UIDValidity, m.UID)
		locaux[i] = m
		locaux[i].UID, locaux[i].GmMsgID, locaux[i].GmThrID, locaux[i].Libelles = local, stable, stable, libelles
	}
	if err := enregistrer(tx, locaux); err != nil {
		return err
	}
	lier, err := tx.Prepare("INSERT INTO dossiers_messages(uid, dossier, uid_imap) VALUES (?, ?, ?) ON CONFLICT(uid) DO UPDATE SET dossier = excluded.dossier, uid_imap = excluded.uid_imap")
	if err != nil {
		return err
	}
	defer lier.Close()
	for i, m := range msgs {
		if _, err := lier.Exec(locaux[i].UID, d.ID, m.UID); err != nil {
			return err
		}
	}
	if _, err := tx.Exec("INSERT INTO meta(cle, valeur) VALUES(?, ?) ON CONFLICT(cle) DO UPDATE SET valeur = excluded.valeur",
		cleProchainUID, strconv.FormatUint(uint64(prochain), 10)); err != nil {
		return err
	}
	return tx.Commit()
}

// SupprimerDuDossier retire du cache des messages du dossier, designes par
// leur UID IMAP (supprimes ou deplaces cote serveur).
func (c *Cache) SupprimerDuDossier(id int64, uidsIMAP []uint32) error {
	if len(uidsIMAP) == 0 {
		return nil
	}
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	st, err := tx.Prepare("DELETE FROM messages WHERE uid = (SELECT uid FROM dossiers_messages WHERE dossier = ? AND uid_imap = ?)")
	if err != nil {
		return err
	}
	defer st.Close()
	for _, u := range uidsIMAP {
		if _, err := st.Exec(id, u); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// GarderDossiers retire du cache les dossiers absents de noms (supprimes ou
// renommes cote serveur), avec leurs messages. Renvoie le nombre de messages
// retires.
func (c *Cache) GarderDossiers(noms []string) (int, error) {
	garder := make(map[string]bool, len(noms))
	for _, n := range noms {
		garder[n] = true
	}
	connus, err := c.Dossiers()
	if err != nil {
		return 0, err
	}
	tx, err := c.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	retires := 0
	for _, d := range connus {
		if garder[d.Nom] {
			continue
		}
		r, err := tx.Exec("DELETE FROM messages WHERE uid IN (SELECT uid FROM dossiers_messages WHERE dossier = ?)", d.ID)
		if err != nil {
			return 0, err
		}
		n, _ := r.RowsAffected()
		retires += int(n)
		if _, err := tx.Exec("DELETE FROM dossiers WHERE id = ?", d.ID); err != nil {
			return 0, err
		}
	}
	return retires, tx.Commit()
}

// ActualiserLus met a jour l'etat lu / non lu des messages du dossier (lus :
// UID IMAP -> lu). Les UID absents du cache sont ignores. Renvoie le nombre de
// messages dont l'etat a change.
func (c *Cache) ActualiserLus(id int64, lus map[uint32]bool) (int, error) {
	if len(lus) == 0 {
		return 0, nil
	}
	tx, err := c.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	rows, err := tx.Query("SELECT x.uid, x.uid_imap, m.lu FROM dossiers_messages x JOIN messages m ON m.uid = x.uid WHERE x.dossier = ?", id)
	if err != nil {
		return 0, err
	}
	type changement struct {
		uid uint32
		lu  bool
	}
	var changes []changement
	for rows.Next() {
		var local, imapUID uint32
		var lu bool
		if err := rows.Scan(&local, &imapUID, &lu); err != nil {
			rows.Close()
			return 0, err
		}
		if nouveau, ok := lus[imapUID]; ok && nouveau != lu {
			changes = append(changes, changement{local, nouveau})
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(changes) == 0 {
		return 0, nil
	}
	maj, err := tx.Prepare("UPDATE messages SET lu = ? WHERE uid = ?")
	if err != nil {
		return 0, err
	}
	defer maj.Close()
	for _, ch := range changes {
		if _, err := maj.Exec(ch.lu, ch.uid); err != nil {
			return 0, err
		}
	}
	return len(changes), tx.Commit()
}

// Roles de dossier qui ne partent jamais a la corbeille : la corbeille
// elle-meme (ses messages y sont deja) et la boite d'envoi (messages en cours
// d'envoi). Memes valeurs que dans le paquet microsoft.
const (
	RoleCorbeille = "corbeille"
	RoleSortie    = "sortie"
)

// RoleIndesirables : le courrier indesirable et ses sous-dossiers. Meme
// valeur que dans le paquet microsoft.
const RoleIndesirables = "indesirables"

// LigneDossier : des messages comptes dans un dossier.
type LigneDossier struct {
	Dossier string `json:"dossier"`
	Role    string `json:"role"`
	Nombre  int    `json:"nombre"`
	Taille  int64  `json:"taille"`
}

// Deplacable : les messages de ce dossier peuvent partir a la corbeille.
func (l LigneDossier) Deplacable() bool {
	return l.Role != RoleCorbeille && l.Role != RoleSortie
}

func (c *Cache) lignesDossier(condition string, params ...any) ([]LigneDossier, error) {
	rows, err := c.db.Query(`SELECT d.nom, d.role, COUNT(*), COALESCE(SUM(m.taille), 0)
		FROM messages m JOIN dossiers_messages x ON x.uid = m.uid JOIN dossiers d ON d.id = x.dossier
		WHERE m.gm_msgid <> 0 AND `+condition+` GROUP BY d.id ORDER BY d.nom`, params...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LigneDossier{}
	for rows.Next() {
		var l LigneDossier
		if err := rows.Scan(&l.Dossier, &l.Role, &l.Nombre, &l.Taille); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// PurgatoireParDossier : le contenu du Purgatoire, dossier par dossier (les
// dossiers sans message au Purgatoire n'y sont pas). La somme des lignes est
// ce que la revue affiche (EtatDuPurgatoire) pour une boite a dossiers.
func (c *Cache) PurgatoireParDossier() ([]LigneDossier, error) {
	return c.lignesDossier(dansPurgatoire)
}

// ContenuDuRole : tous les messages des dossiers d'un role, dossier par
// dossier (la corbeille et ses sous-dossiers pour RoleCorbeille).
func (c *Cache) ContenuDuRole(role string) ([]LigneDossier, error) {
	return c.lignesDossier("d.role = ?", role)
}

// ExpediteurDuRole : un expediteur des messages des dossiers d'un role.
type ExpediteurDuRole struct {
	// Adresse : "" pour les messages sans expediteur lisible.
	Adresse  string
	Nom      string
	Messages int
	Taille   int64
	// Bloque : l'adresse est parmi les expediteurs bloques du compte.
	Bloque bool
}

// ExpediteursDuRole rend les expediteurs des messages que ContenuDuRole
// compte pour ce role, ceux qui en ont le plus d'abord, max au plus ; autres
// compte ceux qui depassent.
func (c *Cache) ExpediteursDuRole(role string, max int) (liste []ExpediteurDuRole, autres int, err error) {
	rows, err := c.db.Query(`SELECT m.expediteur, COALESCE(MAX(m.nom_expediteur), ''), COUNT(*), COALESCE(SUM(m.taille), 0),
			EXISTS(SELECT 1 FROM purg.bloques b WHERE b.adresse = m.expediteur AND m.expediteur <> '')
		FROM messages m JOIN dossiers_messages x ON x.uid = m.uid JOIN dossiers d ON d.id = x.dossier
		WHERE m.gm_msgid <> 0 AND d.role = ?
		GROUP BY m.expediteur ORDER BY COUNT(*) DESC, SUM(m.taille) DESC, m.expediteur`, role)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	liste = []ExpediteurDuRole{}
	for rows.Next() {
		if max > 0 && len(liste) >= max {
			autres++
			continue
		}
		var e ExpediteurDuRole
		if err := rows.Scan(&e.Adresse, &e.Nom, &e.Messages, &e.Taille, &e.Bloque); err != nil {
			return nil, 0, err
		}
		liste = append(liste, e)
	}
	return liste, autres, rows.Err()
}

// CibleDossier : un message a traiter dans la boite, avec de quoi verifier
// aupres du serveur que son UID designe toujours le meme message.
type CibleDossier struct {
	Cible          // numero local, identifiant stable, taille
	UIDIMAP uint32 // UID dans le dossier
	Date    int64  // INTERNALDATE, secondes Unix
}

// CiblesDossier : le dossier nom tel que le cache le connait, et ses messages
// a traiter : ceux du Purgatoire seulement (purgatoire vrai), ou tous. Un
// dossier inconnu du cache rend un Dossier sans ID et aucune cible.
func (c *Cache) CiblesDossier(nom string, purgatoire bool) (Dossier, []CibleDossier, error) {
	d := Dossier{Nom: nom}
	switch err := c.db.QueryRow("SELECT id, role, uidvalidity FROM dossiers WHERE nom = ?", nom).Scan(&d.ID, &d.Role, &d.UIDValidity); {
	case errors.Is(err, sql.ErrNoRows):
		return d, nil, nil
	case err != nil:
		return d, nil, err
	}
	requete := `SELECT m.uid, m.gm_msgid, m.taille, x.uid_imap, m.date
		FROM messages m JOIN dossiers_messages x ON x.uid = m.uid
		WHERE x.dossier = ? AND m.gm_msgid <> 0`
	if purgatoire {
		requete += " AND " + dansPurgatoire
	}
	rows, err := c.db.Query(requete+" ORDER BY x.uid_imap", d.ID)
	if err != nil {
		return d, nil, err
	}
	defer rows.Close()
	var out []CibleDossier
	for rows.Next() {
		var x CibleDossier
		if err := rows.Scan(&x.UID, &x.GmMsgID, &x.Taille, &x.UIDIMAP, &x.Date); err != nil {
			return d, nil, err
		}
		out = append(out, x)
	}
	return d, out, rows.Err()
}

// ListeDossiers : tous les dossiers de la boite, avec ce que la carte montre
// de chacun (messages hors Purgatoire, memes filtres boite et lecture que
// Carte). Les dossiers vides y sont, a zero : la carte ne dessine rien pour
// eux, et un dossier de quelques messages n'y est qu'un trait.
func (c *Cache) ListeDossiers(boite, lecture string, m Mots) ([]LigneDossier, error) {
	if err := portee(boite, lecture, nil); err != nil {
		return nil, err
	}
	ou, params := clause(boite, lecture, nil)
	ou, params = m.filtrer(ou, params)
	rows, err := c.db.Query(`SELECT d.nom, d.role, COUNT(m.uid), COALESCE(SUM(m.taille), 0)
		FROM dossiers d
		LEFT JOIN dossiers_messages x ON x.dossier = d.id
		LEFT JOIN messages m ON m.uid = x.uid AND `+strings.TrimPrefix(ou, " WHERE ")+`
		GROUP BY d.id ORDER BY d.nom`, params...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LigneDossier{}
	for rows.Next() {
		var l LigneDossier
		if err := rows.Scan(&l.Dossier, &l.Role, &l.Nombre, &l.Taille); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// RoleTous : role du dossier unique d'une boite Gmail (« Tous les messages »,
// que le serveur designe par l'attribut \All). Son nom depend de la langue du
// compte : il n'est pas garde ici, la session le retrouve par son attribut.
const RoleTous = "tous"

// DossierTous rend le dossier unique d'une boite Gmail, avec sa numerotation
// a la derniere synchro (le numero du cache d'un message y est son UID IMAP).
// ok vaut faux pour une boite rangee par dossiers, ou jamais synchronisee.
func (c *Cache) DossierTous() (d Dossier, ok bool, err error) {
	v, err := c.Meta("uidvalidity")
	if err != nil {
		return d, false, err
	}
	n, errNombre := strconv.ParseUint(v, 10, 32)
	if errNombre != nil || n == 0 {
		return d, false, nil
	}
	return Dossier{Role: RoleTous, UIDValidity: uint32(n)}, true, nil
}

// Emplacement : ou lire un message dans la boite (dossier, numerotation du
// dossier a la derniere synchro, UID du message dans ce dossier). Tous : le
// dossier est celui d'une boite Gmail (RoleTous), sans nom ici.
type Emplacement struct {
	Dossier     string
	Tous        bool
	UIDValidity uint32
	UIDIMAP     uint32
}

// EmplacementMessage rend l'emplacement du message uid ; connu vaut faux si
// le cache ne le connait pas (ou plus).
func (c *Cache) EmplacementMessage(uid uint32) (e Emplacement, connu bool, err error) {
	err = c.db.QueryRow(`SELECT d.nom, d.uidvalidity, x.uid_imap
		FROM dossiers_messages x JOIN dossiers d ON d.id = x.dossier
		WHERE x.uid = ?`, uid).Scan(&e.Dossier, &e.UIDValidity, &e.UIDIMAP)
	if !errors.Is(err, sql.ErrNoRows) {
		return e, err == nil, err
	}
	// Boite Gmail : le message est dans « Tous les messages », sous son
	// numero du cache.
	tous, ok, err := c.DossierTous()
	if err != nil || !ok {
		return Emplacement{}, false, err
	}
	var present int
	err = c.db.QueryRow("SELECT 1 FROM messages WHERE uid = ?", uid).Scan(&present)
	if errors.Is(err, sql.ErrNoRows) {
		return Emplacement{}, false, nil
	}
	if err != nil {
		return Emplacement{}, false, err
	}
	return Emplacement{Tous: true, UIDValidity: tous.UIDValidity, UIDIMAP: uid}, true, nil
}
