package cache

// Recherche par mots : un filtre global de plus, a cote de la boite et de
// l'etat de lecture. Il porte sur ce que le cache connait de chaque message
// (objet, nom et adresse de l'expediteur, premier destinataire), sans egard a
// la casse ni aux accents. Le texte des messages n'est pas dans le cache :
// une recherche dans le texte se fait cote serveur, et ses resultats sont
// joints au filtre sous la forme d'une selection de messages (voir
// EnregistrerSelection).
//
// Le filtre s'ajoute a la clause WHERE des requetes de la carte (Carte,
// DetailCarte, IndexListe, ListeDossiers) et de l'envoi d'un bloc au
// Purgatoire : ce qui part est exactement ce qui est affiche.

import (
	"database/sql/driver"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/text/unicode/norm"
	"modernc.org/sqlite"
)

// Mots : le filtre de recherche d'une requete.
type Mots struct {
	// Recherche : mots tapes. Tous doivent se trouver dans l'objet, le nom ou
	// l'adresse de l'expediteur, ou le destinataire. Vide : pas de filtre.
	Recherche string `json:"recherche"`
	// Texte : joindre les messages trouves par la recherche dans le texte
	// des mails, si l'App en detient une pour ces mots (elle seule attache la
	// selection, jamais le front).
	Texte bool `json:"texte"`
	// Libelle : ne garder que les messages qui portent ce libelle de Gmail,
	// tel qu'il est range (libelle de l'utilisateur, ou libelle du systeme
	// comme \Inbox) ; LibelleSans : ceux qui ne sont ranges nulle part. Vide :
	// pas de filtre. Un filtre a part de la recherche : il ne compte pas
	// dans Actif.
	Libelle string `json:"libelle"`

	selection int64
}

// LibelleSans : valeur du filtre par libelle pour les messages sans libelle
// de l'utilisateur et hors de la boite de reception, des messages envoyes et
// des brouillons (les messages archives de Gmail). Ce n'est pas un libelle de
// Gmail : aucun des siens ne porte ce nom.
const LibelleSans = `\Sans`

// libelleRange : condition SQL (alias lf, table libelles) d'un libelle qui
// range un message quelque part : libelle de l'utilisateur (ceux du systeme
// commencent par une barre oblique inverse), boite de reception, messages
// envoyes, brouillons. « Suivi » et « Important » marquent un message sans
// le ranger.
const libelleRange = `(substr(lf.libelle, 1, 1) <> '\' OR lf.libelle IN ('\Inbox', '\Sent', '\Draft'))`

// Joindre attache a la requete une selection de messages (cle rendue par
// EnregistrerSelection) : ils passent le filtre meme sans contenir les mots.
func (m *Mots) Joindre(cle int64) { m.selection = cle }

// Bornes de la recherche.
const (
	motsMax       = 8
	rechercheMax  = 200 // caracteres pris en compte
	fonctionMots  = "purg_mots"
	fonctionChoix = "purg_trouve"
)

// Plier met un texte sous la forme ou il est compare : minuscules, sans
// accents (« Réunion » et « reunion » se valent).
func Plier(s string) string {
	ascii := true
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			ascii = false
			break
		}
	}
	if ascii {
		return strings.ToLower(s)
	}
	// Lettres latines accentuees (le cas courant) : une table, sans passer
	// par la decomposition Unicode, bien plus lente sur toute une boite.
	b := make([]byte, 0, len(s))
	for _, r := range s {
		switch {
		case r < 0x80:
			if r >= 'A' && r <= 'Z' {
				r += 'a' - 'A'
			}
			b = append(b, byte(r))
		case r >= latinDebut && r <= latinFin:
			b = append(b, latinPlie[r-latinDebut]...)
		default:
			return plierGeneral(s) // autre ecriture, accent detache
		}
	}
	return string(b)
}

// plierGeneral : le meme pliage par la decomposition Unicode (NFD), pour
// tout texte.
func plierGeneral(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range norm.NFD.String(s) {
		switch {
		case unicode.Is(unicode.Mn, r): // accent detache par la decomposition
		case r == 'œ' || r == 'Œ':
			b.WriteString("oe")
		case r == 'æ' || r == 'Æ':
			b.WriteString("ae")
		case r == 'ß':
			b.WriteString("ss")
		default:
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

// latinPlie : pliage de chaque caractere de U+00A0 a U+017F (Latin-1 et
// latin etendu A), calcule une fois par plierGeneral : les deux chemins
// rendent donc le meme texte.
const (
	latinDebut = 0x00A0
	latinFin   = 0x017F
)

var latinPlie = func() [latinFin - latinDebut + 1]string {
	var t [latinFin - latinDebut + 1]string
	for r := rune(latinDebut); r <= latinFin; r++ {
		t[r-latinDebut] = plierGeneral(string(r))
	}
	return t
}()

// MotsPlies decoupe une recherche en mots plies, sans doublon.
func MotsPlies(recherche string) []string {
	if r := []rune(recherche); len(r) > rechercheMax {
		recherche = string(r[:rechercheMax])
	}
	var out []string
	vus := map[string]bool{}
	for _, mot := range strings.Fields(Plier(recherche)) {
		if vus[mot] {
			continue
		}
		vus[mot] = true
		if out = append(out, mot); len(out) == motsMax {
			break
		}
	}
	return out
}

// CleRecherche : forme sous laquelle deux recherches sont les memes (memes
// mots plies, dans le meme ordre). Vide : pas de recherche.
func CleRecherche(recherche string) string {
	return strings.Join(MotsPlies(recherche), " ")
}

// Actif : le filtre retient quelque chose.
func (m Mots) Actif() bool { return CleRecherche(m.Recherche) != "" }

// filtrer ajoute le filtre a une clause WHERE deja commencee (alias m) : les
// mots de la recherche, puis le libelle.
func (m Mots) filtrer(ou string, params []any) (string, []any) {
	// Jamais dans le tableau de l'appelant : il peut resservir.
	params = params[:len(params):len(params)]
	ajouter := func(cond string) {
		if ou == "" {
			ou = " WHERE " + cond
			return
		}
		ou += " AND " + cond
	}
	if cle := CleRecherche(m.Recherche); cle != "" {
		cond := fonctionMots + "(m.objet, m.nom_expediteur, m.expediteur, m.destinataire, ?)"
		params = append(params, cle)
		if m.selection != 0 {
			cond = "(" + cond + " OR " + fonctionChoix + "(m.uid, ?))"
			params = append(params, m.selection)
		}
		ajouter(cond)
	}
	switch m.Libelle {
	case "":
	case LibelleSans:
		ajouter("NOT EXISTS (SELECT 1 FROM libelles lf WHERE lf.uid = m.uid AND " + libelleRange + ")")
	default:
		ajouter("EXISTS (SELECT 1 FROM libelles lf WHERE lf.uid = m.uid AND lf.libelle = ?)")
		params = append(params, m.Libelle)
	}
	return ou, params
}

// Selections : ensembles de messages (numeros du cache) joints a une
// recherche. Gardes en memoire seulement, le temps que l'App les tient.
var (
	muSelections       sync.RWMutex
	selections         = map[int64]map[uint32]struct{}{}
	derniereSelections int64
)

// EnregistrerSelection garde un ensemble de messages et rend sa cle (jamais
// nulle), a passer a Mots.Joindre.
func EnregistrerSelection(uids []uint32) int64 {
	ens := make(map[uint32]struct{}, len(uids))
	for _, u := range uids {
		ens[u] = struct{}{}
	}
	muSelections.Lock()
	defer muSelections.Unlock()
	derniereSelections++
	selections[derniereSelections] = ens
	return derniereSelections
}

// OublierSelection libere une selection ; une requete qui la porte encore ne
// trouve plus rien par elle.
func OublierSelection(cle int64) {
	muSelections.Lock()
	defer muSelections.Unlock()
	delete(selections, cle)
}

func dansSelection(cle int64, uid uint32) bool {
	muSelections.RLock()
	defer muSelections.RUnlock()
	_, ok := selections[cle][uid]
	return ok
}

func texteSQL(v driver.Value) string {
	switch x := v.(type) {
	case string:
		return x
	case []byte:
		return string(x)
	}
	return ""
}

// contientMots : chaque mot (plie) se trouve dans au moins un des champs.
func contientMots(champs []string, mots []string) bool {
	plies := make([]string, len(champs))
	for i, c := range champs {
		plies[i] = Plier(c)
	}
suivant:
	for _, mot := range mots {
		for _, c := range plies {
			if strings.Contains(c, mot) {
				continue suivant
			}
		}
		return false
	}
	return true
}

// Les deux fonctions SQL du filtre. Elles sont connues de toute connexion
// ouverte ensuite (les caches s'ouvrent apres l'initialisation du paquet).
func init() {
	sqlite.MustRegisterDeterministicScalarFunction(fonctionMots, 5, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		mots := strings.Fields(texteSQL(args[4]))
		champs := []string{texteSQL(args[0]), texteSQL(args[1]), texteSQL(args[2]), texteSQL(args[3])}
		if contientMots(champs, mots) {
			return int64(1), nil
		}
		return int64(0), nil
	})
	sqlite.MustRegisterScalarFunction(fonctionChoix, 2, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		uid, _ := args[0].(int64)
		cle, _ := args[1].(int64)
		if uid > 0 && dansSelection(cle, uint32(uid)) {
			return int64(1), nil
		}
		return int64(0), nil
	})
}

// Total : nombre et taille des messages de la carte sous les filtres
// globaux (hors Purgatoire), pour le resume d'une recherche.
func (c *Cache) Total(boite, lecture string, m Mots) (nombre int, taille int64, err error) {
	if err = portee(boite, lecture, nil); err != nil {
		return 0, 0, err
	}
	ou, params := clause(boite, lecture, nil)
	ou, params = m.filtrer(ou, params)
	err = c.db.QueryRow("SELECT COUNT(*), COALESCE(SUM(m.taille), 0) FROM messages m"+ou, params...).Scan(&nombre, &taille)
	return nombre, taille, err
}

// UIDsParUIDIMAP rend, pour un dossier, le numero du cache de chaque message
// d'apres son UID IMAP dans ce dossier.
func (c *Cache) UIDsParUIDIMAP(dossier int64) (map[uint32]uint32, error) {
	rows, err := c.db.Query("SELECT uid_imap, uid FROM dossiers_messages WHERE dossier = ?", dossier)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uint32]uint32{}
	for rows.Next() {
		var imap, uid uint32
		if err := rows.Scan(&imap, &uid); err != nil {
			return nil, err
		}
		out[imap] = uid
	}
	return out, rows.Err()
}
