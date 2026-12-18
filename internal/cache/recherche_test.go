package cache

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/louis49/purgatorius/internal/imap"
)

func TestPlierEtMots(t *testing.T) {
	cas := map[string]string{
		"Réunion":            "reunion",
		"FACTURE n° 12":      "facture n° 12",
		"Été À ÇA ïle":       "ete a ca ile",
		"Œuvre et cœur, Æon": "oeuvre et coeur, aeon",
		"Straße":             "strasse",
		"déjà vu":            "deja vu",
		"e\u0301te\u0301":    "ete", // accents deja detaches
		"ascii SEUL":         "ascii seul",
		"Привет 你好":          "привет 你好",
		"":                   "",
	}
	for entree, attendu := range cas {
		if got := Plier(entree); got != attendu {
			t.Errorf("Plier(%q) = %q, attendu %q", entree, got, attendu)
		}
	}
	// Le chemin rapide (table des lettres latines) et le chemin general
	// rendent le meme texte, caractere par caractere et dans une phrase.
	for r := rune(0x20); r <= 0x24F; r++ {
		if got, attendu := Plier("a"+string(r)+"Z"), plierGeneral("a"+string(r)+"Z"); got != attendu {
			t.Errorf("U+%04X : %q par la table, %q par la decomposition", r, got, attendu)
		}
	}
	phrase := "Votre RELEVÉ n° 12 : échéance de février, Ærø & Łódź ; cœur à l'ouvrage"
	if Plier(phrase) != plierGeneral(phrase) || Plier(phrase) != "votre releve n° 12 : echeance de fevrier, aerø & łodz ; coeur a l'ouvrage" {
		t.Errorf("phrase : %q", Plier(phrase))
	}
	if got := strings.Join(MotsPlies("  Facture   RÉUNION facture\tété "), "|"); got != "facture|reunion|ete" {
		t.Errorf("mots : %q", got)
	}
	if CleRecherche("  \t ") != "" || CleRecherche("Été  ÉTÉ") != "ete" || CleRecherche("b a") == CleRecherche("a b") {
		t.Errorf("cles : %q %q", CleRecherche("  \t "), CleRecherche("Été  ÉTÉ"))
	}
	if n := len(MotsPlies("a b c d e f g h i j k l")); n != motsMax {
		t.Errorf("%d mots gardes, attendu %d", n, motsMax)
	}
	if got := MotsPlies(strings.Repeat("é", 500)); len(got) != 1 || len(got[0]) != rechercheMax {
		t.Errorf("recherche longue : %d mots de %d caracteres", len(got), len(got[0]))
	}
	if (Mots{Recherche: " "}).Actif() || !(Mots{Recherche: "x"}).Actif() {
		t.Error("Actif")
	}
	champs := []string{"Votre Réunion de JUIN", "Élodie Martin", "elodie@societe.example", "moi@hotmail.example"}
	for mots, attendu := range map[string]bool{
		"reunion": true, "reunion juin": true, "elodie reunion": true, "societe.example": true, "moi@hotmail": true,
		"union": true, "reunion juillet": false, "martin dupont": false, "": true,
	} {
		if got := contientMots(champs, strings.Fields(mots)); got != attendu {
			t.Errorf("contientMots(%q) = %v", mots, got)
		}
	}
	// Un mot ne chevauche pas deux champs.
	if contientMots([]string{"abc", "def"}, []string{"cd"}) {
		t.Error("mot trouve a cheval sur deux champs")
	}
}

// boiteRecherche : une boite a dossiers dont les messages different par
// l'objet, l'expediteur et le destinataire.
func boiteRecherche(t *testing.T) (*Cache, map[string]uint32) {
	t.Helper()
	c := ouvrirTest(t)
	inbox, _, _ := c.OuvrirDossier("Inbox", "reception", 14)
	envoyes, _, _ := c.OuvrirDossier("Sent", RoleEnvoyes, 15)
	if _, _, err := c.OuvrirDossier("Junk", "indesirables", 16); err != nil {
		t.Fatal(err)
	}
	m := func(uid uint32, de, nom, objet string, taille int64, dest ...string) imap.Message {
		x := msg(uid, de, taille)
		x.NomDe, x.Objet, x.Destinataires = nom, objet, dest
		return x
	}
	lu := m(2, "facturation@edf.example", "EDF", "Votre échéancier", 200, "moi@hotmail.example")
	lu.Lu = true
	if err := c.EnregistrerDossier(inbox, []imap.Message{
		m(1, "newsletter@decathlon.example", "Decathlon", "Soldes d'ÉTÉ : -50 %", 1000, "moi@hotmail.example"),
		lu,
		m(3, "julien@gmail.example", "Julien Petit", "Réunion de juin", 30, "moi@hotmail.example"),
		m(4, "no-reply@free.example", "Free", "Votre facture Freebox", 4000, "moi@hotmail.example"),
	}); err != nil {
		t.Fatal(err)
	}
	if err := c.EnregistrerDossier(envoyes, []imap.Message{m(1, "moi@hotmail.example", "Moi", "Re: Réunion de juin", 5, "julien@gmail.example")}); err != nil {
		t.Fatal(err)
	}
	uids := map[string]uint32{}
	idx, err := c.IndexListe(RequeteListe{Tri: "taille"})
	if err != nil {
		t.Fatal(err)
	}
	lignes, err := c.Lignes(idx.UIDs)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range lignes {
		uids[l.Objet] = l.UID
	}
	if len(uids) != 5 {
		t.Fatalf("messages : %+v", uids)
	}
	return c, uids
}

// Le filtre par mots s'applique a toutes les requetes de la carte, de la
// meme facon : carte, detail, liste, liste des dossiers, total.
func TestRechercheFiltreLaCarte(t *testing.T) {
	c, uids := boiteRecherche(t)
	compte := func(recherche string) (int, int64) {
		t.Helper()
		m := Mots{Recherche: recherche}
		n, err := c.Carte(RequeteCarte{Axes: []string{"dossier"}, Metrique: "taille", Mots: m})
		if err != nil {
			t.Fatal(err)
		}
		d, err := c.DetailCarte(RequeteDetail{Metrique: "taille", Mots: m})
		if err != nil {
			t.Fatal(err)
		}
		idx, err := c.IndexListe(RequeteListe{Tri: "taille", Mots: m})
		if err != nil {
			t.Fatal(err)
		}
		dossiers, err := c.ListeDossiers("", "", m)
		if err != nil {
			t.Fatal(err)
		}
		nombre, taille, err := c.Total("", "", m)
		if err != nil {
			t.Fatal(err)
		}
		parDossier, parBloc := 0, 0
		for _, l := range dossiers {
			parDossier += l.Nombre
		}
		for _, b := range n.Noeuds {
			parBloc += b.Nombre
		}
		if len(dossiers) != 3 {
			t.Fatalf("%q : la liste doit garder tous les dossiers, meme vides : %+v", recherche, dossiers)
		}
		if n.Nombre != nombre || d.Nombre != nombre || len(idx.UIDs) != nombre || parDossier != nombre || parBloc != nombre || n.Taille != taille || d.Taille != taille {
			t.Fatalf("%q : carte %d (%d par blocs), detail %d, liste %d, dossiers %d, total %d ; tailles %d %d %d",
				recherche, n.Nombre, parBloc, d.Nombre, len(idx.UIDs), parDossier, nombre, n.Taille, d.Taille, taille)
		}
		return nombre, taille
	}
	for recherche, attendu := range map[string][2]int64{
		"":                    {5, 5235},
		"   ":                 {5, 5235},
		"ete":                 {1, 1000}, // accent et casse de l'objet
		"SOLDES été":          {1, 1000},
		"reunion":             {2, 35},
		"réunion juin":        {2, 35},
		"decathlon":           {1, 1000}, // nom ou adresse de l'expediteur
		"edf":                 {1, 200},
		"julien":              {2, 35}, // expediteur de l'un, destinataire de l'autre
		"facture":             {1, 4000},
		"facturation":         {1, 200},
		"factur":              {2, 4200}, // debut de mot
		"moi@hotmail.example": {5, 5235},
		"reunion decathlon":   {0, 0}, // tous les mots sont exiges
		"introuvable":         {0, 0},
		"%":                   {1, 1000}, // pas de joker : le caractere lui-meme
		"_":                   {0, 0},
		"' OR 1=1 --":         {0, 0},
	} {
		if n, taille := compte(recherche); int64(n) != attendu[0] || taille != attendu[1] {
			t.Errorf("%q : %d messages, %d octets ; attendu %v", recherche, n, taille, attendu)
		}
	}

	// Avec les autres filtres : boite, lecture, chemin.
	n, err := c.Carte(RequeteCarte{Axes: []string{"dossier"}, Metrique: "nombre", Boite: "envoye", Mots: Mots{Recherche: "reunion"}})
	if err != nil || n.Nombre != 1 {
		t.Fatalf("recherche + envoyes : %+v %v", n, err)
	}
	idx, err := c.IndexListe(RequeteListe{Tri: "taille", Lecture: "lu", Mots: Mots{Recherche: "votre"}})
	if err != nil || len(idx.UIDs) != 1 || idx.UIDs[0] != uids["Votre échéancier"] {
		t.Fatalf("recherche + lus : %+v %v", idx, err)
	}
	n, err = c.Carte(RequeteCarte{Axes: []string{"dossier", "expediteur"}, Chemin: []Filtre{{Axe: "dossier", Valeur: "Inbox"}}, Metrique: "nombre", Mots: Mots{Recherche: "votre"}})
	if err != nil || n.Nombre != 2 || len(n.Noeuds) != 2 {
		t.Fatalf("recherche dans un dossier : %+v %v", n, err)
	}
	// Detail d'un message : celui d'un message retenu, rien pour un autre.
	d, err := c.DetailCarte(RequeteDetail{UID: uids["Réunion de juin"], Metrique: "taille", Mots: Mots{Recherche: "reunion"}})
	if err != nil || d.Nombre != 1 || d.Message == nil {
		t.Fatalf("detail d'un message retenu : %+v %v", d, err)
	}

	// La revue du Purgatoire ne suit pas la recherche.
	if _, err := c.EnvoyerPurgatoire([]uint32{uids["Votre facture Freebox"]}); err != nil {
		t.Fatal(err)
	}
	idx, err = c.IndexListe(RequeteListe{Tri: "taille", Purgatoire: true, Mots: Mots{Recherche: "reunion"}})
	if err != nil || len(idx.UIDs) != 1 || idx.UIDs[0] != uids["Votre facture Freebox"] {
		t.Fatalf("revue du Purgatoire sous recherche : %+v %v", idx, err)
	}
	// Un message au Purgatoire quitte les resultats comme il quitte la carte.
	if n, _ := compte("facture"); n != 0 {
		t.Fatalf("message au Purgatoire encore dans les resultats : %d", n)
	}
}

// Le front envoie le filtre a plat dans la requete ; la selection ne peut pas
// venir de lui.
func TestRechercheDepuisLeFront(t *testing.T) {
	var r RequeteBloc
	if err := json.Unmarshal([]byte(`{"chemin":[],"boite":"","lecture":"","nombre":2,"taille":35,"recherche":"reunion","texte":true,"selection":7}`), &r); err != nil {
		t.Fatal(err)
	}
	if r.Recherche != "reunion" || !r.Texte || r.Nombre != 2 || r.selection != 0 {
		t.Fatalf("requete lue : %+v", r)
	}
	var l RequeteListe
	if err := json.Unmarshal([]byte(`{"tri":"taille","recherche":"x","purgatoire":false}`), &l); err != nil || l.Recherche != "x" || l.Texte {
		t.Fatalf("liste lue : %+v %v", l, err)
	}
}

// Envoi d'un bloc au Purgatoire sous recherche : seuls les messages affiches
// partent ; un bloc qui ne correspond plus a l'affichage ne part pas.
func TestRechercheEnvoiDeBloc(t *testing.T) {
	c, uids := boiteRecherche(t)
	bloc := RequeteBloc{Chemin: []Filtre{{Axe: "dossier", Valeur: "Inbox"}}, Mots: Mots{Recherche: "votre"}}
	// Chiffres de l'affichage sans la recherche (4 messages) : ecart, rien ne part.
	bloc.Nombre, bloc.Taille = 4, 5230
	lot, err := c.EnvoyerBlocPurgatoire(bloc)
	if err != nil || !lot.Ecart || lot.Nombre != 0 {
		t.Fatalf("ecart attendu : %+v %v", lot, err)
	}
	bloc.Nombre, bloc.Taille = 2, 4200
	lot, err = c.EnvoyerBlocPurgatoire(bloc)
	if err != nil || lot.Ecart || lot.Nombre != 2 || lot.Taille != 4200 {
		t.Fatalf("envoi : %+v %v", lot, err)
	}
	partis := map[uint32]bool{}
	for _, u := range lot.UIDs {
		partis[u] = true
	}
	if !partis[uids["Votre échéancier"]] || !partis[uids["Votre facture Freebox"]] || len(partis) != 2 {
		t.Fatalf("messages partis : %v", lot.UIDs)
	}
	e, err := c.EtatDuPurgatoire()
	if err != nil || e.Nombre != 2 {
		t.Fatalf("purgatoire : %+v %v", e, err)
	}
	// Le reste du dossier est toujours dans la carte.
	if n, _, _ := c.Total("", "", Mots{}); n != 3 {
		t.Fatalf("%d messages restent dans la carte, attendu 3", n)
	}
}

// Selection jointe (recherche dans le texte) : ses messages passent le filtre
// en plus de ceux que les mots retiennent ; sans mots, elle ne compte pas ;
// oubliee, elle ne retient plus rien.
func TestRechercheSelection(t *testing.T) {
	c, uids := boiteRecherche(t)
	cle := EnregistrerSelection([]uint32{uids["Votre échéancier"], uids["Réunion de juin"], 4000000})
	autre := EnregistrerSelection(nil)
	if cle == 0 || autre == 0 || cle == autre {
		t.Fatalf("cles : %d %d", cle, autre)
	}
	avec := Mots{Recherche: "reunion", Texte: true}
	avec.Joindre(cle)
	n, taille, err := c.Total("", "", avec)
	if err != nil || n != 3 || taille != 235 {
		t.Fatalf("mots ou selection : %d %d %v", n, taille, err)
	}
	// Meme resultat dans toutes les requetes, et sous les autres filtres.
	niveau, err := c.Carte(RequeteCarte{Axes: []string{"dossier"}, Metrique: "nombre", Mots: avec})
	if err != nil || niveau.Nombre != 3 {
		t.Fatalf("carte : %+v %v", niveau, err)
	}
	idx, err := c.IndexListe(RequeteListe{Tri: "taille", Lecture: "lu", Mots: avec})
	if err != nil || len(idx.UIDs) != 1 || idx.UIDs[0] != uids["Votre échéancier"] {
		t.Fatalf("liste, lus : %+v %v", idx, err)
	}
	dossiers, err := c.ListeDossiers("", "", avec)
	if err != nil || dossiers[0].Dossier != "Inbox" || dossiers[0].Nombre != 2 {
		t.Fatalf("dossiers : %+v %v", dossiers, err)
	}
	lot, err := c.EnvoyerBlocPurgatoire(RequeteBloc{Chemin: []Filtre{{Axe: "dossier", Valeur: "Inbox"}}, Nombre: 2, Taille: 230, Mots: avec})
	if err != nil || lot.Ecart || lot.Nombre != 2 {
		t.Fatalf("envoi du bloc : %+v %v", lot, err)
	}
	if _, err := c.RetirerPurgatoire(lot.UIDs); err != nil {
		t.Fatal(err)
	}
	// Texte demande sans selection jointe (le front seul ne peut rien) : les
	// mots seulement.
	if n, _, _ := c.Total("", "", Mots{Recherche: "reunion", Texte: true}); n != 2 {
		t.Fatalf("texte sans selection : %d", n)
	}
	// Autre selection, vide ; selection sans mots : pas de filtre.
	vide := Mots{Recherche: "reunion"}
	vide.Joindre(autre)
	if n, _, _ := c.Total("", "", vide); n != 2 {
		t.Fatalf("selection vide : %d", n)
	}
	sansMots := Mots{}
	sansMots.Joindre(cle)
	if n, _, _ := c.Total("", "", sansMots); n != 5 {
		t.Fatalf("selection sans mots : %d", n)
	}
	OublierSelection(cle)
	OublierSelection(autre)
	if n, _, _ := c.Total("", "", avec); n != 2 {
		t.Fatalf("selection oubliee : %d", n)
	}
}

// Cache Gmail (sans dossiers) : meme filtre.
func TestRechercheGmail(t *testing.T) {
	c := ouvrirTest(t)
	a := msg(1, "a@news.marque.fr", 1000)
	a.GmMsgID, a.Objet = 11, "Lettre d'information de Noël"
	b := msg(2, "b@webmail.example", 10)
	b.GmMsgID, b.NomDe = 12, "Noëlle Durand"
	d := msg(3, "c@webmail.example", 5)
	d.GmMsgID = 13
	if err := c.Enregistrer([]imap.Message{a, b, d}); err != nil {
		t.Fatal(err)
	}
	n, err := c.Carte(RequeteCarte{Axes: []string{"domaine"}, Metrique: "taille", Mots: Mots{Recherche: "noel"}})
	if err != nil || n.Nombre != 2 || n.Taille != 1010 {
		t.Fatalf("carte : %+v %v", n, err)
	}
	if l, err := c.ListeDossiers("", "", Mots{Recherche: "noel"}); err != nil || len(l) != 0 {
		t.Fatalf("dossiers : %+v %v", l, err)
	}
	if m, err := c.UIDsParUIDIMAP(1); err != nil || len(m) != 0 {
		t.Fatalf("correspondance : %+v %v", m, err)
	}
}

// Correspondance UID IMAP -> numero du cache, dossier par dossier.
func TestUIDsParUIDIMAP(t *testing.T) {
	c, uids := boiteRecherche(t)
	ds, err := c.Dossiers()
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range ds {
		m, err := c.UIDsParUIDIMAP(d.ID)
		if err != nil {
			t.Fatal(err)
		}
		switch d.Nom {
		case "Inbox":
			if len(m) != 4 || m[3] != uids["Réunion de juin"] || m[4] != uids["Votre facture Freebox"] {
				t.Errorf("Inbox : %v", m)
			}
		case "Sent":
			if len(m) != 1 || m[1] != uids["Re: Réunion de juin"] {
				t.Errorf("Sent : %v", m)
			}
		case "Junk":
			if len(m) != 0 {
				t.Errorf("Junk : %v", m)
			}
		}
	}
}
