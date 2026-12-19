package cache

// Regles durables d'une boite Outlook, gardees avec le Purgatoire (base purg,
// jamais effacee avec le cache) : expediteurs bloques, journal des blocages
// appliques, suivi des lettres d'information.

import (
	"database/sql"
	"sort"
	"strings"
	"time"
)

// RoleReception : la boite de reception (meme valeur que dans le paquet
// microsoft).
const RoleReception = "reception"

// schemaBloques : expediteurs dont les nouveaux messages partent au courrier
// indesirable apres chaque synchro.
const schemaBloques = `CREATE TABLE IF NOT EXISTS purg.bloques (
	adresse TEXT PRIMARY KEY,           -- en minuscules
	nom     TEXT NOT NULL DEFAULT '',
	depuis  INTEGER NOT NULL            -- secondes Unix : seuls les messages arrives ensuite sont concernes
)`

// schemaBlocages : journal de ce que les blocages ont deplace. adresse vide :
// deplacement partiel, non attribuable a un expediteur.
const schemaBlocages = `CREATE TABLE IF NOT EXISTS purg.blocages (
	date    INTEGER NOT NULL,           -- secondes Unix
	adresse TEXT NOT NULL,
	nombre  INTEGER NOT NULL
)`

// schemaLettres : ce que chaque expediteur propose pour s'en desabonner
// (derniere lecture), et la derniere demande faite depuis l'application.
// Jamais l'adresse de la demande : elle est relue dans le message au moment
// d'agir.
const schemaLettres = `CREATE TABLE IF NOT EXISTS purg.lettres (
	adresse    TEXT PRIMARY KEY,        -- en minuscules
	methode    TEXT NOT NULL DEFAULT '',-- clic | lien | mail | aucune | illisible ; vide : jamais lu
	cible      TEXT NOT NULL DEFAULT '',-- site ou adresse e-mail annonces
	ouvrable   INTEGER NOT NULL DEFAULT 0,
	lu_le      INTEGER NOT NULL DEFAULT 0,
	demande_le INTEGER NOT NULL DEFAULT 0, -- demande en un clic acceptee, ou lien visite
	moyen      TEXT NOT NULL DEFAULT ''    -- clic | lien
)`

// journalMax borne le journal des blocages.
const journalMax = 500

// Bloque : un expediteur bloque.
type Bloque struct {
	Adresse string `json:"adresse"`
	Nom     string `json:"nom"`
	Depuis  int64  `json:"depuis"` // secondes Unix
	// Deplaces : messages que ce blocage a envoyes au courrier indesirable.
	Deplaces int `json:"deplaces"`
}

// Bloquer ajoute l'expediteur aux bloques a compter de depuis. Deja bloque :
// rien ne change (la date du premier blocage reste), nouveau vaut faux.
func (c *Cache) Bloquer(adresse, nom string, depuis time.Time) (nouveau bool, err error) {
	adresse = strings.ToLower(strings.TrimSpace(adresse))
	if adresse == "" {
		return false, nil
	}
	res, err := c.db.Exec("INSERT INTO purg.bloques(adresse, nom, depuis) VALUES(?, ?, ?) ON CONFLICT(adresse) DO NOTHING", adresse, nom, depuis.Unix())
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// Debloquer retire l'expediteur des bloques et dit s'il l'etait. Le journal
// reste.
func (c *Cache) Debloquer(adresse string) (bool, error) {
	res, err := c.db.Exec("DELETE FROM purg.bloques WHERE adresse = ?", strings.ToLower(strings.TrimSpace(adresse)))
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// Bloques rend les expediteurs bloques, le plus recent d'abord.
func (c *Cache) Bloques() ([]Bloque, error) {
	rows, err := c.db.Query(`SELECT b.adresse, b.nom, b.depuis, COALESCE((SELECT SUM(j.nombre) FROM purg.blocages j WHERE j.adresse = b.adresse), 0)
		FROM purg.bloques b ORDER BY b.depuis DESC, b.adresse`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Bloque{}
	for rows.Next() {
		var b Bloque
		if err := rows.Scan(&b.Adresse, &b.Nom, &b.Depuis, &b.Deplaces); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// MessagesBloques : les messages d'un expediteur bloque a deplacer.
type MessagesBloques struct {
	Adresse string
	UIDs    []uint32
}

// ABloquer rend, par expediteur bloque, ses messages recus qui sont dans la
// boite de reception, arrives depuis son blocage, hors Purgatoire. Ni les
// messages deja la au moment du blocage, ni ceux ranges ailleurs. Pour une
// boite Gmail, la boite de reception est le libelle \Inbox.
func (c *Cache) ABloquer() ([]MessagesBloques, error) {
	requete, params := `SELECT m.expediteur, m.uid FROM messages m
		JOIN purg.bloques b ON b.adresse = m.expediteur
		JOIN dossiers_messages x ON x.uid = m.uid
		JOIN dossiers d ON d.id = x.dossier
		WHERE d.role = ? AND m.boite = 'recu' AND m.date >= b.depuis AND `+horsPurgatoire+`
		ORDER BY m.expediteur, m.uid`, []any{RoleReception}
	if _, gmail, err := c.DossierTous(); err != nil {
		return nil, err
	} else if gmail {
		requete, params = `SELECT m.expediteur, m.uid FROM messages m
		JOIN purg.bloques b ON b.adresse = m.expediteur
		WHERE EXISTS (SELECT 1 FROM libelles l WHERE l.uid = m.uid AND l.libelle = ?)
		AND m.gm_msgid <> 0 AND m.boite = 'recu' AND m.date >= b.depuis AND `+horsPurgatoire+`
		ORDER BY m.expediteur, m.uid`, []any{LibelleReception}
	}
	rows, err := c.db.Query(requete, params...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MessagesBloques
	for rows.Next() {
		var adresse string
		var uid uint32
		if err := rows.Scan(&adresse, &uid); err != nil {
			return nil, err
		}
		if n := len(out); n == 0 || out[n-1].Adresse != adresse {
			out = append(out, MessagesBloques{Adresse: adresse})
		}
		out[len(out)-1].UIDs = append(out[len(out)-1].UIDs, uid)
	}
	return out, rows.Err()
}

// EntreeBlocage : une ligne du journal des blocages.
type EntreeBlocage struct {
	Date    int64  `json:"date"`
	Adresse string `json:"adresse"` // vide : deplacement partiel, plusieurs expediteurs
	Nombre  int    `json:"nombre"`
}

// NoterBlocages inscrit au journal ce qu'une application des blocages a
// deplace, par expediteur, et ne garde que les journalMax lignes les plus
// recentes.
func (c *Cache) NoterBlocages(date time.Time, parAdresse map[string]int) error {
	adresses := make([]string, 0, len(parAdresse))
	for a, n := range parAdresse {
		if n > 0 {
			adresses = append(adresses, a)
		}
	}
	if len(adresses) == 0 {
		return nil
	}
	sort.Strings(adresses)
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, a := range adresses {
		if _, err := tx.Exec("INSERT INTO purg.blocages(date, adresse, nombre) VALUES(?, ?, ?)", date.Unix(), a, parAdresse[a]); err != nil {
			return err
		}
	}
	if _, err := tx.Exec("DELETE FROM purg.blocages WHERE rowid NOT IN (SELECT rowid FROM purg.blocages ORDER BY date DESC, rowid DESC LIMIT ?)", journalMax); err != nil {
		return err
	}
	return tx.Commit()
}

// JournalBlocages rend les max dernieres lignes du journal, la plus recente
// d'abord.
func (c *Cache) JournalBlocages(max int) ([]EntreeBlocage, error) {
	rows, err := c.db.Query("SELECT date, adresse, nombre FROM purg.blocages ORDER BY date DESC, rowid DESC LIMIT ?", max)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []EntreeBlocage{}
	for rows.Next() {
		var e EntreeBlocage
		if err := rows.Scan(&e.Date, &e.Adresse, &e.Nombre); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Lettre : un expediteur vu comme une lettre d'information. Ses messages
// recus (hors Purgatoire, hors corbeille et courrier indesirable), ce qu'il
// propose pour s'en desabonner d'apres la derniere lecture, et le suivi de la
// derniere demande.
type Lettre struct {
	Adresse  string `json:"adresse"`
	Nom      string `json:"nom"`
	Messages int    `json:"messages"`
	Taille   int64  `json:"taille"`
	Dernier  int64  `json:"dernier"` // date du message le plus recent, secondes Unix
	// Methode : clic | lien | mail | aucune | illisible ; vide : jamais lu.
	Methode  string `json:"methode"`
	Cible    string `json:"cible"`
	Ouvrable bool   `json:"ouvrable"`
	LuLe     int64  `json:"luLe"`
	// DemandeLe : derniere demande acceptee ou dernier lien visite (0 :
	// jamais) ; Moyen : clic | lien ; Depuis : messages arrives ensuite.
	DemandeLe int64  `json:"demandeLe"`
	Moyen     string `json:"moyen"`
	Depuis    int    `json:"depuis"`
	Bloque    bool   `json:"bloque"`
}

// horsRebut : condition (alias m) qui ecarte les messages de la corbeille et
// du courrier indesirable. Un message sans dossier (Gmail) est garde.
const horsRebut = `NOT EXISTS (SELECT 1 FROM dossiers_messages x JOIN dossiers d ON d.id = x.dossier
	WHERE x.uid = m.uid AND d.role IN ('corbeille', 'indesirables'))`

// Lettres rend les max expediteurs qui ont le plus de messages recus, sauf
// l'adresse sauf (celle du compte), le plus gros d'abord.
func (c *Cache) Lettres(max int, sauf string) ([]Lettre, error) {
	rows, err := c.db.Query(`SELECT m.expediteur, COUNT(*), COALESCE(SUM(m.taille), 0), MAX(m.date), COALESCE(MAX(m.nom_expediteur), '')
		FROM messages m
		WHERE m.boite = 'recu' AND m.expediteur <> '' AND m.expediteur <> ? AND `+horsPurgatoire+` AND `+horsRebut+`
		GROUP BY m.expediteur ORDER BY COUNT(*) DESC, m.expediteur LIMIT ?`, strings.ToLower(strings.TrimSpace(sauf)), max)
	if err != nil {
		return nil, err
	}
	out := []Lettre{}
	for rows.Next() {
		var l Lettre
		if err := rows.Scan(&l.Adresse, &l.Messages, &l.Taille, &l.Dernier, &l.Nom); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, l)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		l := &out[i]
		var ouvrable, bloque int
		err := c.db.QueryRow(`SELECT COALESCE(s.methode, ''), COALESCE(s.cible, ''), COALESCE(s.ouvrable, 0), COALESCE(s.lu_le, 0), COALESCE(s.demande_le, 0), COALESCE(s.moyen, ''),
			EXISTS (SELECT 1 FROM purg.bloques b WHERE b.adresse = ?1)
			FROM (SELECT 1) LEFT JOIN purg.lettres s ON s.adresse = ?1`, l.Adresse).
			Scan(&l.Methode, &l.Cible, &ouvrable, &l.LuLe, &l.DemandeLe, &l.Moyen, &bloque)
		if err != nil {
			return nil, err
		}
		l.Ouvrable, l.Bloque = ouvrable != 0, bloque != 0
		if l.DemandeLe > 0 {
			if err := c.db.QueryRow(`SELECT COUNT(*) FROM messages m WHERE m.expediteur = ? AND m.boite = 'recu' AND m.date > ? AND `+horsPurgatoire+` AND `+horsRebut,
				l.Adresse, l.DemandeLe).Scan(&l.Depuis); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// NoterLettre garde ce qu'un expediteur propose pour s'en desabonner, lu a
// l'instant luLe. Le suivi de la derniere demande n'est pas touche.
func (c *Cache) NoterLettre(adresse, methode, cible string, ouvrable bool, luLe time.Time) error {
	_, err := c.db.Exec(`INSERT INTO purg.lettres(adresse, methode, cible, ouvrable, lu_le) VALUES(?, ?, ?, ?, ?)
		ON CONFLICT(adresse) DO UPDATE SET methode = excluded.methode, cible = excluded.cible, ouvrable = excluded.ouvrable, lu_le = excluded.lu_le`,
		strings.ToLower(strings.TrimSpace(adresse)), methode, cible, ouvrable, luLe.Unix())
	return err
}

// NoterDemande garde la date de la derniere demande de desinscription faite
// aupres de l'expediteur, et par quel moyen (clic, lien).
func (c *Cache) NoterDemande(adresse, moyen string, le time.Time) error {
	_, err := c.db.Exec(`INSERT INTO purg.lettres(adresse, demande_le, moyen) VALUES(?, ?, ?)
		ON CONFLICT(adresse) DO UPDATE SET demande_le = excluded.demande_le, moyen = excluded.moyen`,
		strings.ToLower(strings.TrimSpace(adresse)), le.Unix(), moyen)
	return err
}

// ExpediteursNommes rend, pour les adresses donnees et dans leur ordre, ce
// qu'il faut pour lire leur offre de desinscription : nom, messages hors
// Purgatoire, message recu le plus recent. Une adresse sans message recu est
// omise, comme l'adresse sauf (celle du compte).
func (c *Cache) ExpediteursNommes(adresses []string, sauf string) ([]ExpediteurChoisi, error) {
	out := make([]ExpediteurChoisi, 0, len(adresses))
	vus := map[string]bool{}
	for _, a := range adresses {
		a = strings.ToLower(strings.TrimSpace(a))
		if a == "" || vus[a] || strings.EqualFold(a, sauf) {
			continue
		}
		vus[a] = true
		e := ExpediteurChoisi{Adresse: a}
		err := c.db.QueryRow("SELECT uid FROM messages WHERE expediteur = ? AND boite = 'recu' ORDER BY date DESC, uid DESC LIMIT 1", a).Scan(&e.Dernier)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return nil, err
		}
		if err := c.db.QueryRow("SELECT COUNT(*), COALESCE(SUM(m.taille), 0), COALESCE(MAX(m.nom_expediteur), '') FROM messages m WHERE m.expediteur = ? AND "+horsPurgatoire, a).
			Scan(&e.Messages, &e.Taille, &e.Nom); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, nil
}
