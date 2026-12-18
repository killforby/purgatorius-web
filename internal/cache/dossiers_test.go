package cache

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/louis49/purgatorius/internal/imap"
)

// Deux dossiers numerotent chacun leurs messages a partir de 1 : le cache leur
// donne des numeros locaux distincts, et l'axe « dossier » les separe.
func TestDossiersNumerotationEtAxe(t *testing.T) {
	c := ouvrirTest(t)
	inbox, vide, err := c.OuvrirDossier("Inbox", "reception", 14)
	if err != nil || vide || inbox.ID == 0 {
		t.Fatalf("ouverture : %+v %v %v", inbox, vide, err)
	}
	envoyes, _, err := c.OuvrirDossier("Sent", RoleEnvoyes, 15)
	if err != nil || envoyes.ID == inbox.ID {
		t.Fatalf("deuxieme dossier : %+v %v", envoyes, err)
	}
	brouillons, _, _ := c.OuvrirDossier("Drafts", RoleBrouillons, 16)
	if err := c.EnregistrerDossier(inbox, []imap.Message{msg(1, "a@marque.fr", 1000), msg(2, "b@marque.fr", 500), msg(7, "c@autre.example", 10)}); err != nil {
		t.Fatal(err)
	}
	if err := c.EnregistrerDossier(envoyes, []imap.Message{msg(1, "moi@hotmail.example", 300), msg(2, "moi@hotmail.example", 200)}); err != nil {
		t.Fatal(err)
	}
	if err := c.EnregistrerDossier(brouillons, []imap.Message{msg(1, "moi@hotmail.example", 5)}); err != nil {
		t.Fatal(err)
	}
	r, err := c.Resumer()
	if err != nil || r.Messages != 6 || r.Taille != 2015 {
		t.Fatalf("resume : %+v %v", r, err)
	}
	// Numeros locaux tous differents, identifiants stables tous differents.
	var locaux, stables int
	c.db.QueryRow("SELECT COUNT(DISTINCT uid), COUNT(DISTINCT gm_msgid) FROM messages WHERE gm_msgid > 0").Scan(&locaux, &stables)
	if locaux != 6 || stables != 6 {
		t.Fatalf("numeros locaux %d, identifiants stables %d, attendu 6 et 6", locaux, stables)
	}
	if u, err := c.UIDsDossier(inbox.ID); err != nil || len(u) != 3 || !u[1] || !u[2] || !u[7] {
		t.Fatalf("UID du dossier : %v %v", u, err)
	}

	// Axe dossier, par taille.
	n, err := c.Carte(RequeteCarte{Axes: []string{"dossier", "expediteur"}, Metrique: "taille"})
	if err != nil || n.Nombre != 6 || len(n.Noeuds) != 3 {
		t.Fatalf("carte : %+v %v", n, err)
	}
	if n.Noeuds[0].Cle != "Inbox" || n.Noeuds[0].Taille != 1510 || n.Noeuds[0].Nombre != 3 || n.Noeuds[1].Cle != "Sent" || n.Noeuds[2].Cle != "Drafts" {
		t.Fatalf("blocs : %+v", n.Noeuds)
	}
	// Zoom dans un dossier, puis bloc « Autres » (tout sauf Inbox).
	n, err = c.Carte(RequeteCarte{Axes: []string{"dossier", "expediteur"}, Chemin: []Filtre{{Axe: "dossier", Valeur: "Sent"}}, Metrique: "nombre"})
	if err != nil || n.Nombre != 2 || len(n.Noeuds) != 1 || n.Noeuds[0].Cle != "moi@hotmail.example" {
		t.Fatalf("zoom : %+v %v", n, err)
	}
	n, err = c.Carte(RequeteCarte{Axes: []string{"dossier"}, Chemin: []Filtre{{Axe: "dossier", Exclure: []string{"Inbox"}}}, Metrique: "nombre"})
	if err != nil || n.Nombre != 3 || n.Axe != "message" {
		t.Fatalf("autres : %+v %v", n, err)
	}
	// La boite suit le role du dossier.
	for boite, attendu := range map[string]int{"recu": 3, "envoye": 2, "brouillon": 1} {
		n, err := c.Carte(RequeteCarte{Axes: []string{"dossier"}, Metrique: "nombre", Boite: boite})
		if err != nil || n.Nombre != attendu {
			t.Fatalf("boite %s : %d messages (%v), attendu %d", boite, n.Nombre, err, attendu)
		}
	}
	// Le nom du dossier s'affiche comme un libelle ; le libelle systeme non.
	idx, err := c.IndexListe(RequeteListe{Chemin: []Filtre{{Axe: "dossier", Valeur: "Sent"}}, Tri: "taille", Desc: true})
	if err != nil || len(idx.UIDs) != 2 {
		t.Fatalf("liste : %+v %v", idx, err)
	}
	lignes, err := c.Lignes(idx.UIDs)
	if err != nil || len(lignes) != 2 || len(lignes[0].Libelles) != 1 || lignes[0].Libelles[0] != "Sent" || lignes[0].Boite != "envoye" || lignes[0].Taille != 300 {
		t.Fatalf("lignes : %+v %v", lignes, err)
	}
}

// Un message relu garde son numero local ; un message supprime ne rend pas le
// sien : le suivant en recoit un neuf (l'interface peut garder d'anciens
// numeros, qui ne doivent jamais designer un autre message).
func TestDossiersNumerosJamaisReattribues(t *testing.T) {
	c := ouvrirTest(t)
	d, _, _ := c.OuvrirDossier("Inbox", "", 1)
	if err := c.EnregistrerDossier(d, []imap.Message{msg(10, "a@x.example", 1), msg(11, "b@x.example", 2), msg(11, "b@x.example", 2)}); err != nil {
		t.Fatal(err)
	}
	local := func(uidIMAP uint32) (u uint32) {
		c.db.QueryRow("SELECT uid FROM dossiers_messages WHERE dossier = ? AND uid_imap = ?", d.ID, uidIMAP).Scan(&u)
		return u
	}
	a, b := local(10), local(11)
	if a == 0 || b == 0 || a == b {
		t.Fatalf("numeros locaux : %d %d", a, b)
	}
	var n int
	c.db.QueryRow("SELECT COUNT(*) FROM messages").Scan(&n)
	if n != 2 {
		t.Fatalf("%d messages, attendu 2 (doublon du lot)", n)
	}
	// Relecture : meme numero, contenu remplace.
	if err := c.EnregistrerDossier(d, []imap.Message{msg(11, "b@x.example", 99)}); err != nil || local(11) != b {
		t.Fatalf("relecture : %v, numero %d (attendu %d)", err, local(11), b)
	}
	var taille int64
	c.db.QueryRow("SELECT taille FROM messages WHERE uid = ?", b).Scan(&taille)
	if taille != 99 {
		t.Fatalf("taille apres relecture : %d", taille)
	}
	// Suppression du plus recent, puis nouveau message : numero neuf.
	if err := c.SupprimerDuDossier(d.ID, []uint32{11, 999}); err != nil {
		t.Fatal(err)
	}
	if local(11) != 0 {
		t.Fatal("lien du message supprime garde")
	}
	if err := c.EnregistrerDossier(d, []imap.Message{msg(12, "c@x.example", 3)}); err != nil {
		t.Fatal(err)
	}
	if nouveau := local(12); nouveau == 0 || nouveau == a || nouveau == b {
		t.Fatalf("numero reattribue : %d (anciens : %d %d)", nouveau, a, b)
	}
	c.db.QueryRow("SELECT COUNT(*) FROM libelles WHERE uid = ?", b).Scan(&n)
	if n != 0 {
		t.Fatalf("libelles du message supprime gardes : %d", n)
	}
}

// UIDVALIDITY changee : le dossier est vide et relu ; les autres dossiers ne
// bougent pas. Un dossier disparu du serveur emporte ses messages.
func TestDossiersValiditeEtDisparition(t *testing.T) {
	c := ouvrirTest(t)
	a, _, _ := c.OuvrirDossier("Inbox", "", 1)
	b, _, _ := c.OuvrirDossier("Archive", "archive", 5)
	c.EnregistrerDossier(a, []imap.Message{msg(1, "a@x.example", 1), msg(2, "a@x.example", 2)})
	c.EnregistrerDossier(b, []imap.Message{msg(1, "b@x.example", 4)})
	stableAvant := IdentifiantStable("Inbox", 1, 1)

	// Meme validite : rien ne bouge, le role est mis a jour.
	a2, vide, err := c.OuvrirDossier("Inbox", "reception", 1)
	if err != nil || vide || a2.ID != a.ID || a2.Role != "reception" {
		t.Fatalf("reouverture : %+v %v %v", a2, vide, err)
	}
	// Validite changee : dossier vide, identifiants stables differents.
	a3, vide, err := c.OuvrirDossier("Inbox", "reception", 2)
	if err != nil || !vide || a3.ID != a.ID || a3.UIDValidity != 2 {
		t.Fatalf("validite changee : %+v %v %v", a3, vide, err)
	}
	if u, _ := c.UIDsDossier(a.ID); len(u) != 0 {
		t.Fatalf("messages gardes apres changement de validite : %v", u)
	}
	if u, _ := c.UIDsDossier(b.ID); len(u) != 1 {
		t.Fatalf("autre dossier touche : %v", u)
	}
	if IdentifiantStable("Inbox", 2, 1) == stableAvant || IdentifiantStable("Archive", 1, 1) == stableAvant || IdentifiantStable("Inbox", 1, 2) == stableAvant {
		t.Fatal("identifiant stable insensible au dossier, a la validite ou a l'UID")
	}
	if IdentifiantStable("Inbox", 1, 1) != stableAvant || stableAvant == 0 || stableAvant>>63 != 0 {
		t.Fatalf("identifiant stable : %d", stableAvant)
	}
	ds, err := c.Dossiers()
	if err != nil || len(ds) != 2 || ds[0].Nom != "Archive" || ds[1].UIDValidity != 2 {
		t.Fatalf("dossiers : %+v %v", ds, err)
	}
	// Archive disparait du serveur.
	c.EnregistrerDossier(a3, []imap.Message{msg(1, "a@x.example", 1)})
	n, err := c.GarderDossiers([]string{"Inbox", "Nouveau"})
	if err != nil || n != 1 {
		t.Fatalf("dossiers disparus : %d messages retires (%v), attendu 1", n, err)
	}
	if ds, _ := c.Dossiers(); len(ds) != 1 || ds[0].Nom != "Inbox" {
		t.Fatalf("dossiers restants : %+v", ds)
	}
	if r, _ := c.Resumer(); r.Messages != 1 {
		t.Fatalf("messages restants : %+v", r)
	}
	if _, _, err := c.OuvrirDossier("", "", 1); err == nil {
		t.Fatal("dossier sans nom accepte")
	}
}

// Etat lu / non lu rattrape par dossier ; le Purgatoire suit l'identifiant
// stable et survit a la recreation du cache.
func TestDossiersLusEtPurgatoire(t *testing.T) {
	chemin := filepath.Join(t.TempDir(), "cache.db")
	c, err := OuvrirChemin(chemin)
	if err != nil {
		t.Fatal(err)
	}
	d, _, _ := c.OuvrirDossier("Inbox", "", 3)
	autre, _, _ := c.OuvrirDossier("Sent", RoleEnvoyes, 4)
	lu := msg(2, "a@x.example", 20)
	lu.Lu = true
	c.EnregistrerDossier(d, []imap.Message{msg(1, "a@x.example", 10), lu, msg(3, "a@x.example", 30)})
	c.EnregistrerDossier(autre, []imap.Message{msg(1, "moi@x.example", 40)})
	n, err := c.ActualiserLus(d.ID, map[uint32]bool{1: true, 2: true, 3: false, 99: true})
	if err != nil || n != 1 {
		t.Fatalf("lus actualises : %d (%v), attendu 1", n, err)
	}
	var lus int
	c.db.QueryRow("SELECT COUNT(*) FROM messages WHERE lu = 1").Scan(&lus)
	if lus != 2 {
		t.Fatalf("messages lus : %d, attendu 2 (l'autre dossier, UID 1 aussi, ne doit pas bouger)", lus)
	}

	// Purgatoire : par numero local, garde par identifiant stable.
	idx, _ := c.IndexListe(RequeteListe{Chemin: []Filtre{{Axe: "dossier", Valeur: "Inbox"}}, Tri: "taille", Desc: true})
	lot, err := c.EnvoyerPurgatoire(idx.UIDs[:2])
	if err != nil || lot.Nombre != 2 || lot.Taille != 50 {
		t.Fatalf("envoi au Purgatoire : %+v %v", lot, err)
	}
	if e, _ := c.EtatDuPurgatoire(); e.Nombre != 2 || e.TotalNombre != 4 {
		t.Fatalf("etat du Purgatoire : %+v", e)
	}
	// Cache efface puis relu (les numeros locaux repartent) : le Purgatoire
	// retrouve les memes messages.
	c.Fermer()
	for _, s := range []string{"", "-wal", "-shm"} {
		removeIfExists(t, chemin+s)
	}
	c, err = OuvrirChemin(chemin)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Fermer()
	d, _, _ = c.OuvrirDossier("Inbox", "", 3)
	c.EnregistrerDossier(d, []imap.Message{msg(3, "a@x.example", 30), msg(2, "a@x.example", 20), msg(1, "a@x.example", 10)})
	e, err := c.EtatDuPurgatoire()
	if err != nil || e.Nombre != 2 || e.Taille != 50 || e.TotalNombre != 3 {
		t.Fatalf("Purgatoire apres recreation du cache : %+v %v", e, err)
	}
	// Message parti du serveur : il quitte le Purgatoire au nettoyage.
	c.SupprimerDuDossier(d.ID, []uint32{3})
	if n, err := c.NettoyerPurgatoire(); err != nil || n != 1 {
		t.Fatalf("nettoyage du Purgatoire : %d (%v), attendu 1", n, err)
	}
}

// Un cache Gmail (sans dossier) accepte l'axe dossier et le rend vide ; les
// tables de dossiers ne changent pas l'empreinte du schema.
func TestDossiersSansEffetSurGmail(t *testing.T) {
	chemin := filepath.Join(t.TempDir(), "cache.db")
	c, err := OuvrirChemin(chemin)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Enregistrer([]imap.Message{msg(1, "a@x.example", 10), msg(2, "b@x.example", 20)}); err != nil {
		t.Fatal(err)
	}
	n, err := c.Carte(RequeteCarte{Axes: []string{"dossier"}, Metrique: "taille"})
	if err != nil || len(n.Noeuds) != 1 || n.Noeuds[0].Cle != "" || n.Noeuds[0].Nombre != 2 {
		t.Fatalf("axe dossier sur un cache Gmail : %+v %v", n, err)
	}
	c.Fermer()
	c, err = OuvrirChemin(chemin)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Fermer()
	if c.Reinitialise {
		t.Fatal("cache recree a la reouverture : les tables de dossiers ont change l'empreinte du schema")
	}
	if r, _ := c.Resumer(); r.Messages != 2 {
		t.Fatalf("messages apres reouverture : %+v", r)
	}
}

func removeIfExists(t *testing.T, chemin string) {
	t.Helper()
	if err := os.Remove(chemin); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

// Le Purgatoire par dossier, les cibles d'un dossier et le contenu de la
// corbeille : ce que la mise a la corbeille et le vidage d'une boite Outlook
// lisent dans le cache.
func TestDossiersCiblesEtApercu(t *testing.T) {
	c := ouvrirTest(t)
	inbox, _, _ := c.OuvrirDossier("Inbox", "reception", 14)
	corbeille, _, _ := c.OuvrirDossier("Deleted", RoleCorbeille, 15)
	sous, _, _ := c.OuvrirDossier("Deleted/Vieux", RoleCorbeille, 16)
	sortie, _, _ := c.OuvrirDossier("Outbox", RoleSortie, 17)
	for d, msgs := range map[Dossier][]imap.Message{
		inbox:     {msg(1, "a@x.example", 1000), msg(2, "b@x.example", 500), msg(7, "c@y.example", 10)},
		corbeille: {msg(1, "p@z.example", 40), msg(3, "q@z.example", 60)},
		sous:      {msg(9, "r@z.example", 5)},
		sortie:    {msg(1, "moi@hotmail.example", 7)},
	} {
		if err := c.EnregistrerDossier(d, msgs); err != nil {
			t.Fatal(err)
		}
	}
	local := func(d Dossier, uidIMAP uint32) uint32 {
		t.Helper()
		var u uint32
		if err := c.db.QueryRow("SELECT uid FROM dossiers_messages WHERE dossier = ? AND uid_imap = ?", d.ID, uidIMAP).Scan(&u); err != nil {
			t.Fatal(err)
		}
		return u
	}
	if _, err := c.EnvoyerPurgatoire([]uint32{local(inbox, 1), local(inbox, 7), local(corbeille, 3), local(sortie, 1)}); err != nil {
		t.Fatal(err)
	}

	lignes, err := c.PurgatoireParDossier()
	if err != nil {
		t.Fatal(err)
	}
	want := []LigneDossier{{"Deleted", RoleCorbeille, 1, 60}, {"Inbox", "reception", 2, 1010}, {"Outbox", RoleSortie, 1, 7}}
	if len(lignes) != len(want) {
		t.Fatalf("purgatoire par dossier : %+v", lignes)
	}
	nombre := 0
	for i, l := range lignes {
		if l != want[i] {
			t.Errorf("ligne %d : %+v, attendu %+v", i, l, want[i])
		}
		nombre += l.Nombre
	}
	if e, _ := c.EtatDuPurgatoire(); e.Nombre != nombre {
		t.Errorf("somme des lignes %d, revue %d", nombre, e.Nombre)
	}
	if lignes[0].Deplacable() || !lignes[1].Deplacable() || lignes[2].Deplacable() {
		t.Errorf("deplacables : %+v", lignes)
	}

	// Cibles : celles du Purgatoire, ou tout le dossier ; UID IMAP et date.
	d, cibles, err := c.CiblesDossier("Inbox", true)
	if err != nil || d.ID != inbox.ID || d.UIDValidity != 14 || len(cibles) != 2 {
		t.Fatalf("cibles du Purgatoire : %+v %+v %v", d, cibles, err)
	}
	if x := cibles[1]; x.UIDIMAP != 7 || x.Taille != 10 || x.Date == 0 || x.GmMsgID != IdentifiantStable("Inbox", 14, 7) || x.UID != local(inbox, 7) {
		t.Errorf("cible : %+v", x)
	}
	if _, toutes, _ := c.CiblesDossier("Deleted", false); len(toutes) != 2 {
		t.Errorf("cibles de la corbeille : %+v", toutes)
	}
	if d, aucune, err := c.CiblesDossier("Inconnu", true); err != nil || d.ID != 0 || len(aucune) != 0 {
		t.Errorf("dossier inconnu : %+v %+v %v", d, aucune, err)
	}

	// Contenu de la corbeille, sous-dossier compris, Purgatoire ou non.
	contenu, err := c.ContenuDuRole(RoleCorbeille)
	if err != nil || len(contenu) != 2 || contenu[0] != (LigneDossier{"Deleted", RoleCorbeille, 2, 100}) || contenu[1] != (LigneDossier{"Deleted/Vieux", RoleCorbeille, 1, 5}) {
		t.Errorf("contenu de la corbeille : %+v %v", contenu, err)
	}

	// Un message sorti de la boite quitte le cache et le Purgatoire.
	if err := c.SortirDeLaBoite([]uint64{cibles[0].GmMsgID}); err != nil {
		t.Fatal(err)
	}
	if _, reste, _ := c.CiblesDossier("Inbox", true); len(reste) != 1 || reste[0].UIDIMAP != 7 {
		t.Errorf("apres sortie : %+v", reste)
	}
	var orphelins int
	c.db.QueryRow("SELECT COUNT(*) FROM dossiers_messages WHERE uid NOT IN (SELECT uid FROM messages)").Scan(&orphelins)
	if orphelins != 0 {
		t.Errorf("%d lignes de dossier sans message", orphelins)
	}
}

// La liste des dossiers : tous, vides compris, avec ce que la carte montre de
// chacun (hors Purgatoire, filtres boite et lecture).
func TestListeDossiers(t *testing.T) {
	c := ouvrirTest(t)
	inbox, _, _ := c.OuvrirDossier("Inbox", "reception", 14)
	envoyes, _, _ := c.OuvrirDossier("Sent", RoleEnvoyes, 15)
	spam, _, _ := c.OuvrirDossier("Junk", "indesirables", 16)
	if _, _, err := c.OuvrirDossier("Deleted", RoleCorbeille, 17); err != nil {
		t.Fatal(err)
	}
	lu := msg(2, "b@x.example", 500)
	lu.Lu = true
	for d, msgs := range map[Dossier][]imap.Message{
		inbox:   {msg(1, "a@x.example", 1000), lu, msg(7, "c@y.example", 10)},
		envoyes: {msg(1, "moi@hotmail.example", 40)},
		spam:    {msg(4, "pub@z.example", 6)},
	} {
		if err := c.EnregistrerDossier(d, msgs); err != nil {
			t.Fatal(err)
		}
	}
	egal := func(quoi string, got, want []LigneDossier) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("%s : %+v", quoi, got)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("%s, ligne %d : %+v, attendu %+v", quoi, i, got[i], want[i])
			}
		}
	}
	tous, err := c.ListeDossiers("", "", Mots{})
	if err != nil {
		t.Fatal(err)
	}
	egal("tous", tous, []LigneDossier{{"Deleted", RoleCorbeille, 0, 0}, {"Inbox", "reception", 3, 1510}, {"Junk", "indesirables", 1, 6}, {"Sent", RoleEnvoyes, 1, 40}})
	// Meme total que la carte.
	n, err := c.Carte(RequeteCarte{Axes: []string{"dossier"}, Metrique: "nombre"})
	if err != nil {
		t.Fatal(err)
	}
	somme := 0
	for _, l := range tous {
		somme += l.Nombre
	}
	if somme != n.Nombre {
		t.Errorf("liste %d messages, carte %d", somme, n.Nombre)
	}
	// Filtres de la carte.
	envoi, _ := c.ListeDossiers("envoye", "", Mots{})
	egal("envoyes", envoi, []LigneDossier{{"Deleted", RoleCorbeille, 0, 0}, {"Inbox", "reception", 0, 0}, {"Junk", "indesirables", 0, 0}, {"Sent", RoleEnvoyes, 1, 40}})
	lus, _ := c.ListeDossiers("", "lu", Mots{})
	egal("lus", lus, []LigneDossier{{"Deleted", RoleCorbeille, 0, 0}, {"Inbox", "reception", 1, 500}, {"Junk", "indesirables", 0, 0}, {"Sent", RoleEnvoyes, 0, 0}})
	if _, err := c.ListeDossiers("n'importe quoi", "", Mots{}); err == nil {
		t.Error("filtre invalide accepte")
	}
	// Un message au Purgatoire quitte la liste comme il quitte la carte ; le
	// dossier reste, a zero.
	var u uint32
	if err := c.db.QueryRow("SELECT uid FROM dossiers_messages WHERE dossier = ?", spam.ID).Scan(&u); err != nil {
		t.Fatal(err)
	}
	if _, err := c.EnvoyerPurgatoire([]uint32{u}); err != nil {
		t.Fatal(err)
	}
	apres, _ := c.ListeDossiers("", "", Mots{})
	egal("apres envoi au Purgatoire", apres, []LigneDossier{{"Deleted", RoleCorbeille, 0, 0}, {"Inbox", "reception", 3, 1510}, {"Junk", "indesirables", 0, 0}, {"Sent", RoleEnvoyes, 1, 40}})
}

// Un cache Gmail n'a pas de dossiers : liste vide, sans erreur.
func TestListeDossiersGmail(t *testing.T) {
	c := ouvrirTest(t)
	m := msg(1, "a@x.example", 10)
	m.GmMsgID = 11
	if err := c.Enregistrer([]imap.Message{m}); err != nil {
		t.Fatal(err)
	}
	if l, err := c.ListeDossiers("", "", Mots{}); err != nil || len(l) != 0 {
		t.Errorf("liste : %+v %v", l, err)
	}
}
