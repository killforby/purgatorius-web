package app

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/comptes"
	"github.com/louis49/purgatorius/internal/generique"
	"github.com/louis49/purgatorius/internal/historique"
	"github.com/louis49/purgatorius/internal/imap"
	"github.com/louis49/purgatorius/internal/imap/imaptest"
	"github.com/louis49/purgatorius/internal/secrets"
	"github.com/louis49/purgatorius/internal/synchro"
)

const mdpOrange = "Mot de passe  1 é "

// boiteOrange : une boite IMAP generique a la maniere d'Orange (dossiers
// speciaux sous INBOX, sans attribut special-use, connexion par mot de passe).
func boiteOrange() *imaptest.Outlook {
	j := func(jour int) time.Time { return time.Date(2024, 5, jour, 8, 0, 0, 0, time.UTC) }
	return &imaptest.Outlook{
		Adresse: "moi@orange.example", MotDePasse: mdpOrange,
		Accueil: "IMAP4 server ready", Capacites: "UIDPLUS MOVE NAMESPACE CHILDREN",
		Dossiers: []imaptest.DossierOutlook{
			{Nom: "INBOX", Attributs: `\HasChildren`, UIDValidity: 31, Contenu: []imaptest.Message{
				{UID: 1, Taille: 1000, Date: j(1), De: "lettre@x.example", Objet: "un"},
				{UID: 2, Taille: 2000, Date: j(2), Lu: true, De: "b@y.example", Objet: "deux"},
				{UID: 3, Taille: 3000, Date: j(3), De: "lettre@x.example", Objet: "trois"},
			}},
			{Nom: "INBOX/OUTBOX", Attributs: `\HasNoChildren`, UIDValidity: 32, Contenu: []imaptest.Message{
				{UID: 1, Taille: 300, Date: j(4), Lu: true, De: "moi@orange.example", A: "b@y.example", Objet: "reponse"},
			}},
			{Nom: "INBOX/TRASH", Attributs: `\HasNoChildren`, UIDValidity: 33, Contenu: []imaptest.Message{
				{UID: 5, Taille: 400, Date: j(5), De: "pub@z.example", Objet: "jete"},
			}},
			{Nom: "INBOX/QUARANTAINE", Attributs: `\HasNoChildren`, UIDValidity: 34, Contenu: []imaptest.Message{
				{UID: 6, Taille: 500, Date: j(6), De: "loterie@w.example", Objet: "gagne"},
			}},
		},
	}
}

// appIMAP : une application dont toute connexion IMAP arrive au faux serveur
// o, et dont toute demande a Microsoft arrive a la fausse plateforme f (qui
// ne doit en recevoir aucune).
func appIMAP(t *testing.T, o *imaptest.Outlook) (*App, *fausseIdentite) {
	t.Helper()
	f := &fausseIdentite{}
	a := NewApp()
	a.reglagesMS = f.reglages(t)
	a.connecterIMAP = func(context.Context) (*imap.Client, error) { return o.Connecter(t), nil }
	return a, f
}

func saisieOrange() SaisieIMAP {
	return SaisieIMAP{Adresse: " Moi@Orange.Example ", MotDePasse: mdpOrange, Hote: " IMAP.Orange.fr ", Port: 0}
}

// ajouterOrange enregistre le compte de la fausse boite Orange.
func ajouterOrange(t *testing.T, a *App) CompteVue {
	t.Helper()
	cv, err := a.AjouterCompte(NouveauCompte{Nom: "Orange", Adresse: "moi@orange.example", Fournisseur: comptes.FournisseurIMAP,
		MotDePasse: mdpOrange, Hote: "imap.orange.fr"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.fermerLecteur(cv.ID) })
	return cv
}

// suiviSynchros branche les fins de synchro de a sur un canal et rend de quoi
// attendre la fin de celle qui tourne.
func suiviSynchros(t *testing.T, a *App) (attendre func() FinSynchro, autres *[]string) {
	t.Helper()
	fins := make(chan FinSynchro, 16)
	autres = &[]string{}
	a.emettre = func(nom string, d any) {
		if x, ok := d.(FinSynchro); ok && (nom == EvTerminee || nom == EvErreur) {
			fins <- x
			return
		}
		if nom == EvCorbeille || nom == EvCorbeilleFin || nom == EvBlocages {
			*autres = append(*autres, nom)
		}
	}
	return func() FinSynchro {
		t.Helper()
		select {
		case x := <-fins:
			for limite := time.Now().Add(5 * time.Second); a.SynchroEnCours(x.Compte); time.Sleep(time.Millisecond) {
				if time.Now().After(limite) {
					t.Fatal("la synchro terminee reste en cours")
				}
			}
			return x
		case <-time.After(10 * time.Second):
			t.Fatal("la synchro ne se termine pas")
			return FinSynchro{}
		}
	}, autres
}

// Le controle d'une boite avant de l'ajouter : saisies refusees sans aucune
// connexion, mot de passe refuse, puis le bilan complet.
func TestTesterConnexionIMAP(t *testing.T) {
	o := boiteOrange()
	a, f := appIMAP(t, o)
	sans := func(modifier func(*SaisieIMAP), code string) {
		t.Helper()
		s := saisieOrange()
		modifier(&s)
		if r := a.TesterConnexionIMAP(s); r.OK || r.Code != code {
			t.Errorf("code %q attendu : %+v", code, r)
		}
	}
	sans(func(s *SaisieIMAP) { s.Adresse = "pas une adresse" }, "adresse_invalide")
	sans(func(s *SaisieIMAP) { s.Hote = "" }, erreurIMAPServeur)
	sans(func(s *SaisieIMAP) { s.Hote = "imap.orange.fr/x" }, erreurIMAPServeur)
	sans(func(s *SaisieIMAP) { s.Port = 70000 }, erreurIMAPServeur)
	sans(func(s *SaisieIMAP) { s.Hote = "imap.gmail.com" }, erreurIMAPFournisseur)
	sans(func(s *SaisieIMAP) { s.Hote = "outlook.office365.com" }, erreurIMAPFournisseur)
	sans(func(s *SaisieIMAP) { s.MotDePasse = "" }, erreurIMAPAuth)
	if o.Sessions() != 0 {
		t.Fatalf("%d connexions pour des saisies refusees", o.Sessions())
	}

	s := saisieOrange()
	s.MotDePasse = "Mauvais-mot-de-passe"
	r := a.TesterConnexionIMAP(s)
	if r.OK || r.Code != erreurIMAPAuth || strings.Contains(r.Detail, "Mauvais-mot-de-passe") || r.Hote != "imap.orange.fr" {
		t.Fatalf("mot de passe refuse : %+v", r)
	}
	if o.Sessions() != 1 {
		t.Fatalf("mot de passe refuse : %d connexions, une seule attendue", o.Sessions())
	}

	r = a.TesterConnexionIMAP(saisieOrange())
	if !r.OK || r.Code != "" || r.Messages != 6 || len(r.Dossiers) != 4 || r.Hote != "imap.orange.fr" || r.Port != 993 || r.Accueil != "IMAP4 server ready" {
		t.Fatalf("controle : %+v", r)
	}
	if !r.Deplacement || !r.SuppressionCiblee || r.CorbeilleDesignee || r.IndesirablesDesignes || r.Ecritures {
		t.Errorf("ce que le serveur sait faire : %+v", r)
	}
	if d := r.Dossiers[2]; d.Nom != "INBOX/TRASH" || d.Role != "corbeille" || !d.Devine || d.Messages != 1 {
		t.Errorf("corbeille : %+v", d)
	}
	if recus := o.MotsDePasseRecus(); recus[len(recus)-1] != mdpOrange {
		t.Fatalf("le mot de passe n'arrive pas tel qu'il a ete saisi : %q", recus)
	}
	o.VerifierLectureSeule(t)

	// Rien n'est enregistre par un controle.
	if reg, _ := comptes.Lire(); slices.ContainsFunc(reg.Comptes, func(c comptes.Compte) bool { return c.Adresse == "moi@orange.example" }) {
		t.Fatal("le controle a enregistre le compte")
	}
	if _, err := secrets.Lire(secrets.Cle{ID: comptes.ID("moi@orange.example"), Adresse: "moi@orange.example"}); !errors.Is(err, secrets.ErrAbsent) {
		t.Fatalf("le controle a range le mot de passe : %v", err)
	}

	// Un serveur plus pauvre, qui designe en revanche ses dossiers.
	o2 := boiteOrange()
	o2.Capacites = "NAMESPACE SPECIAL-USE"
	o2.Dossiers[2].Attributs = `\HasNoChildren \Trash`
	o2.Dossiers[3].Attributs = `\HasNoChildren \Junk`
	a.connecterIMAP = func(context.Context) (*imap.Client, error) { return o2.Connecter(t), nil }
	r = a.TesterConnexionIMAP(saisieOrange())
	if !r.OK || r.Deplacement || r.SuppressionCiblee || !r.CorbeilleDesignee || !r.IndesirablesDesignes || r.Dossiers[2].Devine || r.Ecritures {
		t.Errorf("serveur a dossiers designes : %+v", r)
	}

	// L'identifiant, quand ce n'est pas l'adresse.
	o2.Identifiant = "prenom.nom"
	if r := a.TesterConnexionIMAP(saisieOrange()); r.Code != erreurIMAPAuth {
		t.Errorf("adresse a la place de l'identifiant : %+v", r)
	}
	s = saisieOrange()
	s.Identifiant = " prenom.nom "
	if r := a.TesterConnexionIMAP(s); !r.OK {
		t.Errorf("identifiant : %+v", r)
	}
	if len(f.recues()) != 0 {
		t.Fatalf("demandes parties chez Microsoft : %v", f.recues())
	}
}

// Le cycle d'un compte IMAP generique : enregistrement (mot de passe garde tel
// quel), controle du compte enregistre, synchro dossier par dossier, carte,
// apercu et recherche dans le texte. Rien n'est modifie dans la boite, rien
// ne part chez Microsoft.
func TestCompteIMAP(t *testing.T) {
	registreAPart(t)
	o := boiteOrange()
	a, f := appIMAP(t, o)
	attendre, _ := suiviSynchros(t, a)

	for _, n := range []NouveauCompte{
		{Adresse: "moi@orange.example", Fournisseur: comptes.FournisseurIMAP, Hote: "imap.orange.fr"},                            // sans mot de passe
		{Adresse: "moi@orange.example", Fournisseur: comptes.FournisseurIMAP, MotDePasse: "x"},                                   // sans serveur
		{Adresse: "moi@orange.example", Fournisseur: comptes.FournisseurIMAP, MotDePasse: "x", Hote: "imap.gmail.com"},           // serveur de Gmail
		{Adresse: "moi@orange.example", Fournisseur: comptes.FournisseurIMAP, MotDePasse: "x", Hote: "imap.orange.fr", Port: -3}, // port invalide
		{Adresse: "moi@orange.example", Fournisseur: "pop", MotDePasse: "x", Hote: "imap.orange.fr"},
	} {
		if _, err := a.AjouterCompte(n); err == nil {
			t.Fatalf("compte accepte : %+v", n)
		}
	}
	if e := a.Etat(); len(e.Comptes) != 0 {
		t.Fatalf("compte enregistre malgre le refus : %+v", e.Comptes)
	}

	cv, err := a.AjouterCompte(NouveauCompte{Nom: "Orange", Adresse: " Moi@Orange.Example ", Fournisseur: comptes.FournisseurIMAP,
		MotDePasse: mdpOrange, Hote: " IMAP.Orange.FR. ", Identifiant: "moi@orange.example"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.fermerLecteur(cv.ID) })
	if cv.Fournisseur != comptes.FournisseurIMAP || cv.Hote != "imap.orange.fr" || !cv.LectureSeule || cv.Adresse != "moi@orange.example" {
		t.Fatalf("compte cree : %+v", cv)
	}
	reg, _ := comptes.Lire()
	c, _ := reg.Compte(cv.ID)
	if c.Mode != comptes.ModeMotDePasseIMAP || c.Hote != "imap.orange.fr" || c.Port != 993 || c.Identifiant != "" || !c.ADossiers() || c.IdentifiantIMAP() != "moi@orange.example" {
		t.Fatalf("compte au registre : %+v", c)
	}
	// Le mot de passe d'une boite est garde tel quel, espaces compris (ceux
	// d'un mot de passe d'application Gmail sont retires).
	if s, err := secrets.Lire(secrets.Cle{ID: cv.ID, Adresse: cv.Adresse}); err != nil || s != mdpOrange {
		t.Fatalf("mot de passe au coffre : %q %v", s, err)
	}
	if e := a.Etat(); len(e.Comptes) != 1 || e.Comptes[0].Fournisseur != "imap" || !e.Comptes[0].LectureSeule || e.Actif != cv.ID {
		t.Fatalf("etat : %+v", e)
	}

	// Controle du compte enregistre, avec le mot de passe du coffre.
	if r := a.VerifierCompteIMAP(cv.ID); !r.OK || r.Messages != 6 || r.Hote != "imap.orange.fr" {
		t.Fatalf("controle du compte : %+v", r)
	}
	if r := a.VerifierCompteIMAP("inconnu"); r.OK || r.Code != synchro.ErreurAutre {
		t.Fatalf("controle d'un compte inconnu : %+v", r)
	}
	if r := a.VerifierCompteMicrosoft(cv.ID); r.OK || r.Code != synchro.ErreurAutre {
		t.Fatalf("controle Microsoft d'un compte IMAP : %+v", r)
	}

	// Synchro : dossier par dossier, par mot de passe.
	o.OublierCommandes()
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	if x := attendre(); x.Code != "" || x.Lus != 6 || x.Total != 6 {
		t.Fatalf("synchro : %+v", x)
	}
	if cmds := o.Commandes(); cmds[1] != "AUTHENTICATE PLAIN" {
		t.Fatalf("debut de session : %q", cmds[:3])
	}
	reg, _ = comptes.Lire()
	if c, _ := reg.Compte(cv.ID); !c.SynchroComplete || c.DerniereSynchro == nil {
		t.Fatalf("compte apres synchro : %+v", c)
	}
	a.verifierCaches()
	reg, _ = comptes.Lire()
	if c, _ := reg.Compte(cv.ID); !c.SynchroComplete {
		t.Error("compte IMAP repasse en premiere synchro par verifierCaches")
	}
	n, err := a.Carte(cv.ID, cache.RequeteCarte{Axes: []string{"dossier"}, Metrique: "nombre"})
	if err != nil {
		t.Fatal(err)
	}
	par := map[string]int{}
	for _, x := range n.Noeuds {
		par[x.Cle] = x.Nombre
	}
	if len(par) != 4 || par["INBOX"] != 3 || par["INBOX/OUTBOX"] != 1 || par["INBOX/TRASH"] != 1 || par["INBOX/QUARANTAINE"] != 1 {
		t.Fatalf("carte par dossier : %v", par)
	}
	dossiers, err := a.DossiersOutlook(cv.ID, "", "", cache.Mots{})
	if err != nil || len(dossiers) != 4 {
		t.Fatalf("liste des dossiers : %+v %v", dossiers, err)
	}

	// Apercu d'un message et recherche dans le texte : lecture seule aussi.
	idx, err := a.IndexListe(cv.ID, cache.RequeteListe{Chemin: []cache.Filtre{{Axe: "dossier", Valeur: "INBOX/OUTBOX"}}, Tri: "date"})
	if err != nil || len(idx.UIDs) != 1 {
		t.Fatalf("liste : %+v %v", idx, err)
	}
	if ap := a.ApercuMessageOutlook(cv.ID, idx.UIDs[0]); !ap.OK || !strings.Contains(ap.Texte, "reponse") {
		t.Fatalf("apercu : %+v", ap)
	}
	if r := a.RechercherTexteOutlook(cv.ID, "message trois"); !r.OK || r.Trouves != 1 {
		t.Fatalf("recherche dans le texte : %+v", r)
	}
	a.OublierRechercheTexte(cv.ID)
	o.VerifierLectureSeule(t)
	for _, recu := range o.MotsDePasseRecus() {
		if recu != mdpOrange {
			t.Fatalf("mot de passe recu : %q", recu)
		}
	}
	if len(f.recues()) != 0 {
		t.Fatalf("demandes parties chez Microsoft : %v", f.recues())
	}
}

// Lecture seule : aucune fonction d'ecriture n'agit sur un compte IMAP
// generique. Aucune connexion n'est ouverte, la synchro n'est pas derangee,
// rien n'est note a l'historique, aucun evenement d'ecriture n'est emis, et
// le mot de passe ne part ni chez Gmail ni chez Microsoft.
func TestCompteIMAPLectureSeule(t *testing.T) {
	registreAPart(t)
	o := boiteOrange()
	a, f := appIMAP(t, o)
	attendre, evenements := suiviSynchros(t, a)
	cv := ajouterOrange(t, a)
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	if x := attendre(); x.Code != "" {
		t.Fatalf("synchro : %+v", x)
	}
	idx, err := a.IndexListe(cv.ID, cache.RequeteListe{Chemin: []cache.Filtre{{Axe: "dossier", Valeur: "INBOX"}}, Tri: "date"})
	if err != nil || len(idx.UIDs) != 3 {
		t.Fatalf("liste : %+v %v", idx, err)
	}
	uids := idx.UIDs
	// Le Purgatoire reste utilisable : il n'ecrit rien dans la boite.
	if lot, err := a.EnvoyerPurgatoire(cv.ID, uids[:2]); err != nil || lot.Nombre != 2 {
		t.Fatalf("Purgatoire : %+v %v", lot, err)
	}
	avant := o.Sessions()
	o.OublierCommandes()

	refus := map[string]ResultatCorbeille{
		"corbeille Gmail":         a.MettreALaCorbeille(cv.ID, 2),
		"corbeille Outlook":       a.MettreALaCorbeilleOutlook(cv.ID, []string{"INBOX"}, 2),
		"vidage de la corbeille":  a.ViderCorbeilleOutlook(cv.ID, 1),
		"indesirables":            a.MettreEnIndesirablesOutlook(cv.ID, uids[2:], 1),
		"vidage des indesirables": a.ViderIndesirablesOutlook(cv.ID, 1),
	}
	for nom, r := range refus {
		if r.Code != erreurIMAPLectureSeule || r.Deplaces != 0 {
			t.Errorf("%s : %+v", nom, r)
		}
	}
	if n, err := a.BloquerExpediteursOutlook(cv.ID, []string{"lettre@x.example"}); err == nil || n != 0 {
		t.Errorf("blocage d'un expediteur : %d %v", n, err)
	}
	if r := a.AppliquerBlocagesOutlook(cv.ID); r.Code == "" || r.Deplaces != 0 {
		t.Errorf("application des blocages : %+v", r)
	}
	if _, err := a.BlocagesOutlook(cv.ID); err == nil {
		t.Error("expediteurs bloques lus pour un compte IMAP")
	}
	if p := a.PreparerDesinscriptionOutlook(cv.ID, uids); p.OK {
		t.Errorf("desinscription preparee : %+v", p)
	}
	if r := a.AnalyserLettresOutlook(cv.ID); r.OK {
		t.Errorf("analyse des lettres : %+v", r)
	}
	if res := a.SeDesinscrireOutlook(cv.ID, []string{"lettre@x.example"}); len(res) != 1 || res[0].Code != "inconnu" {
		t.Errorf("demande de desinscription : %+v", res)
	}
	// Le jeton Microsoft : le mot de passe ne sert jamais de jeton de
	// rafraichissement.
	reg, _ := comptes.Lire()
	c, _ := reg.Compte(cv.ID)
	if j, err := a.jetonMicrosoft(context.Background(), *c); err == nil || j != "" {
		t.Errorf("jeton Microsoft rendu pour un compte IMAP : %q %v", j, err)
	}
	// Les fonctions internes refusent aussi, sans l'enveloppe qui les
	// precede : le mot de passe ne part ni vers Gmail ni par jeton.
	if r := a.mettreALaCorbeille(cv.ID, 2); r.Code != erreurIMAPLectureSeule || r.Deplaces != 0 {
		t.Errorf("corbeille Gmail, fonction interne : %+v", r)
	}
	if r := a.ecritureOutlook(cv.ID, actionCorbeille, func(context.Context, *cache.Cache, synchro.OptionsDossiers, func(string, int, int)) (synchro.BilanCorbeille, error) {
		t.Error("ecriture lancee sur un compte IMAP")
		return synchro.BilanCorbeille{}, nil
	}); r.Code == "" {
		t.Errorf("ecriture Outlook, fonction interne : %+v", r)
	}
	if o.Sessions() != avant || len(o.Commandes()) != 0 {
		t.Fatalf("%d connexions ouvertes par des ecritures refusees, commandes %q", o.Sessions()-avant, o.Commandes())
	}
	if len(f.recues()) != 0 {
		t.Fatalf("demandes parties chez Microsoft : %v", f.recues())
	}
	if len(*evenements) != 1 || (*evenements)[0] != EvBlocages {
		t.Errorf("evenements d'ecriture emis : %v", *evenements)
	}
	if lignes, err := historique.Lire(); err != nil || len(lignes) != 0 {
		t.Errorf("historique : %+v %v", lignes, err)
	}
	if e, err := a.EtatPurgatoire(cv.ID); err != nil || e.Nombre != 2 {
		t.Errorf("Purgatoire apres les refus : %+v %v", e, err)
	}
	// Les options de session d'un compte IMAP portent toujours le verrou et
	// ne visent que le serveur du compte.
	opt := a.optionsIMAP(*c)
	if !opt.LectureSeule || opt.Jeton != nil || opt.MotDePasse == nil || opt.Hote != "imap.orange.fr" || opt.Classer == nil {
		t.Fatalf("options de session : %+v", opt)
	}
	if lec := a.optionsLecture(*c, true); !lec.LectureSeule || lec.Jeton != nil || lec.Hote != "imap.orange.fr" {
		t.Fatalf("options de lecture : %+v", lec)
	}
	if a.lectureIMAP(*c).dossiers {
		t.Error("la synchro d'un compte IMAP appliquerait des expediteurs bloques")
	}

	// Une synchro en cours n'est pas arretee par une ecriture refusee.
	o.Modifier(func(o *imaptest.Outlook) { o.Lenteur = 150 * time.Millisecond })
	o.Modifier(func(o *imaptest.Outlook) {
		d := o.Dossier("INBOX")
		d.Contenu = append(d.Contenu, imaptest.Message{UID: 9, Taille: 9, Date: time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC), De: "z@z.example", Objet: "neuf"})
	})
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	if r := a.MettreALaCorbeilleOutlook(cv.ID, []string{"INBOX"}, 2); r.Code != erreurIMAPLectureSeule {
		t.Errorf("ecriture pendant la synchro : %+v", r)
	}
	if x := attendre(); x.Code != "" || x.Lus != 1 {
		t.Fatalf("synchro derangee par une ecriture refusee : %+v", x)
	}
	o.VerifierLectureSeule(t)
}

// Changement de mot de passe d'un compte IMAP : teste aupres du serveur du
// compte avant d'etre enregistre, garde tel quel. Et un mot de passe refuse
// par le serveur met la synchro automatique en attente : elle ne retente pas
// toutes les heures, au risque de faire bloquer la boite.
func TestCompteIMAPMotDePasse(t *testing.T) {
	registreAPart(t)
	o := boiteOrange()
	a, _ := appIMAP(t, o)
	attendre, _ := suiviSynchros(t, a)
	cv := ajouterOrange(t, a)
	cle := secrets.Cle{ID: cv.ID, Adresse: cv.Adresse}
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	if x := attendre(); x.Code != "" {
		t.Fatalf("premiere synchro : %+v", x)
	}
	base := time.Now()

	// Le mot de passe de la boite change chez le fournisseur.
	const nouveau = " Nouveau  mot de passe "
	o.Modifier(func(o *imaptest.Outlook) { o.MotDePasse = nouveau })
	quand := base.Add(periodeSynchroAuto + time.Minute)
	if l := a.passeSynchroAuto(quand); !slices.Equal(l, []string{cv.ID}) {
		t.Fatalf("synchro automatique : %v", l)
	}
	if x := attendre(); x.Code != erreurIMAPAuth || strings.Contains(x.Detail, mdpOrange) {
		t.Fatalf("mot de passe refuse : %+v", x)
	}
	sessions := o.Sessions()
	for i := 2; i <= 5; i++ {
		if l := a.passeSynchroAuto(base.Add(time.Duration(i) * (periodeSynchroAuto + time.Minute))); len(l) != 0 {
			t.Fatalf("mot de passe refuse, la synchro automatique retente : %v", l)
		}
	}
	if o.Sessions() != sessions {
		t.Fatalf("%d connexions avec un mot de passe refuse", o.Sessions()-sessions)
	}
	// A la main, la synchro reste possible (un seul essai par demande).
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	if x := attendre(); x.Code != erreurIMAPAuth || o.Sessions() != sessions+1 {
		t.Fatalf("synchro a la main : %+v, %d connexions", x, o.Sessions()-sessions)
	}
	// L'apercu ne retente pas non plus avec le meme mot de passe.
	idx, _ := a.IndexListe(cv.ID, cache.RequeteListe{Chemin: []cache.Filtre{{Axe: "dossier", Valeur: "INBOX"}}, Tri: "date"})
	sessions = o.Sessions()
	if ap := a.ApercuMessageOutlook(cv.ID, idx.UIDs[0]); ap.OK || ap.Code != erreurIMAPAuth || o.Sessions() != sessions+1 {
		t.Fatalf("apercu avec un mot de passe refuse : %+v, %d connexions", ap, o.Sessions()-sessions)
	}
	sessions = o.Sessions()
	if r := a.RechercherTexteOutlook(cv.ID, "message"); r.OK || r.Code != erreurIMAPAuth || o.Sessions() != sessions+1 {
		t.Fatalf("recherche avec un mot de passe refuse : %+v, %d connexions", r, o.Sessions()-sessions)
	}

	// Nouveau mot de passe : un mauvais n'est pas enregistre.
	if r := a.ChangerMotDePasse(cv.ID, "encore faux"); r.OK || r.Code != erreurIMAPAuth {
		t.Fatalf("mauvais mot de passe : %+v", r)
	}
	if r := a.ChangerMotDePasse(cv.ID, ""); r.OK || r.Code != erreurIMAPAuth {
		t.Fatalf("mot de passe vide : %+v", r)
	}
	if s, _ := secrets.Lire(cle); s != mdpOrange {
		t.Fatalf("mot de passe remplace par un mauvais : %q", s)
	}
	if l := a.passeSynchroAuto(base.Add(10 * periodeSynchroAuto)); len(l) != 0 {
		t.Fatalf("la synchro automatique reprend apres un changement rate : %v", l)
	}
	// Le bon : enregistre tel quel, et la synchro automatique reprend.
	if r := a.ChangerMotDePasse(cv.ID, nouveau); !r.OK || r.Messages != 6 {
		t.Fatalf("nouveau mot de passe : %+v", r)
	}
	if s, _ := secrets.Lire(cle); s != nouveau {
		t.Fatalf("mot de passe au coffre : %q", s)
	}
	if l := a.passeSynchroAuto(base.Add(11 * periodeSynchroAuto)); !slices.Equal(l, []string{cv.ID}) {
		t.Fatalf("la synchro automatique ne reprend pas : %v", l)
	}
	if x := attendre(); x.Code != "" {
		t.Fatalf("synchro avec le nouveau mot de passe : %+v", x)
	}

	// Refuse de nouveau, puis une synchro reussie a la main : l'attente est
	// levee aussi.
	o.Modifier(func(o *imaptest.Outlook) { o.MotDePasse = "autre" })
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	if x := attendre(); x.Code != erreurIMAPAuth {
		t.Fatalf("mot de passe refuse : %+v", x)
	}
	if l := a.passeSynchroAuto(base.Add(20 * periodeSynchroAuto)); len(l) != 0 {
		t.Fatalf("la synchro automatique retente : %v", l)
	}
	o.Modifier(func(o *imaptest.Outlook) { o.MotDePasse = nouveau })
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	if x := attendre(); x.Code != "" {
		t.Fatalf("synchro a la main : %+v", x)
	}
	if l := a.passeSynchroAuto(base.Add(30 * periodeSynchroAuto)); !slices.Equal(l, []string{cv.ID}) {
		t.Fatalf("la synchro automatique ne reprend pas apres une synchro reussie : %v", l)
	}
	if x := attendre(); x.Code != "" {
		t.Fatalf("synchro automatique : %+v", x)
	}

	// Refuse encore, puis le compte est ajoute de nouveau avec la meme
	// adresse et le bon mot de passe : l'attente est levee aussi.
	o.Modifier(func(o *imaptest.Outlook) { o.MotDePasse = "troisieme" })
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	if x := attendre(); x.Code != erreurIMAPAuth {
		t.Fatalf("mot de passe refuse : %+v", x)
	}
	if l := a.passeSynchroAuto(base.Add(40 * periodeSynchroAuto)); len(l) != 0 {
		t.Fatalf("la synchro automatique retente : %v", l)
	}
	if _, err := a.AjouterCompte(NouveauCompte{Nom: "Orange", Adresse: "moi@orange.example", Fournisseur: comptes.FournisseurIMAP,
		MotDePasse: "troisieme", Hote: "imap.orange.fr"}); err != nil {
		t.Fatal(err)
	}
	if l := a.passeSynchroAuto(base.Add(41 * periodeSynchroAuto)); !slices.Equal(l, []string{cv.ID}) {
		t.Fatalf("la synchro automatique ne reprend pas apres un nouvel ajout du compte : %v", l)
	}
	if x := attendre(); x.Code != "" {
		t.Fatalf("synchro apres un nouvel ajout : %+v", x)
	}

	// Mot de passe absent du coffre : la synchro le dit, sans connexion.
	if err := secrets.Supprimer(cle); err != nil {
		t.Fatal(err)
	}
	sessions = o.Sessions()
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	if x := attendre(); x.Code != erreurIMAPMDPAbsent || o.Sessions() != sessions {
		t.Fatalf("mot de passe absent : %+v, %d connexions", x, o.Sessions()-sessions)
	}
	if r := a.VerifierCompteIMAP(cv.ID); r.OK || r.Code != erreurIMAPMDPAbsent {
		t.Fatalf("controle sans mot de passe : %+v", r)
	}

	// Les autres fournisseurs : Gmail garde ses regles (espaces retires),
	// Microsoft n'a pas de mot de passe.
	if r := a.ChangerMotDePasse("inconnu", "x"); r.OK || r.Code != synchro.ErreurAutre {
		t.Fatalf("compte inconnu : %+v", r)
	}
}

// Le classement des erreurs d'une boite IMAP generique pour l'interface.
func TestCodeErreurIMAP(t *testing.T) {
	for _, x := range []struct {
		err  error
		code string
	}{
		{context.Canceled, synchro.ErreurAnnulee},
		{generique.ErrServeur, erreurIMAPServeur},
		{synchro.ErrSansServeur, erreurIMAPServeur},
		{generique.ErrAutreFournisseur, erreurIMAPFournisseur},
		{fmt.Errorf("%w (NO)", imap.ErrAuthentification), erreurIMAPAuth},
		{imap.ErrSansMotDePasse, erreurIMAPSansMDP},
		{secrets.ErrAbsent, erreurIMAPMDPAbsent},
		{synchro.ErrLectureSeule, erreurIMAPLectureSeule},
		{synchro.ErrAucunDossier, erreurIMAPAucunDossier},
		{fmt.Errorf("connexion a x : %w", &tls.CertificateVerificationError{Err: x509.UnknownAuthorityError{}}), erreurIMAPCertificat},
		{fmt.Errorf("connexion a x : %w", x509.HostnameError{Host: "x"}), erreurIMAPCertificat},
		{fmt.Errorf("connexion a x : %w", x509.CertificateInvalidError{Reason: x509.Expired}), erreurIMAPCertificat},
		{fmt.Errorf("connexion a x : %w", x509.UnknownAuthorityError{}), erreurIMAPCertificat},
		{fmt.Errorf("connexion a x : %w", &net.OpError{Op: "dial", Err: &net.DNSError{Err: "no such host", Name: "x", IsNotFound: true}}), erreurIMAPIntrouvable},
		{fmt.Errorf("connexion a x : %w", &net.OpError{Op: "dial", Err: &net.DNSError{Err: "server misbehaving", Name: "x"}}), erreurIMAPReseau},
		{fmt.Errorf("connexion a x : %w", &net.OpError{Op: "dial", Err: errors.New("connection refused")}), erreurIMAPReseau},
		{context.DeadlineExceeded, erreurIMAPReseau},
		{errors.New("autre chose"), synchro.ErreurAutre},
	} {
		if c := codeErreurIMAP(x.err); c != x.code {
			t.Errorf("%v : %q, attendu %q", x.err, c, x.code)
		}
	}
	if s := serveurJournal("imap.orange.fr"); s != "imap.orange.fr" {
		t.Errorf("serveur connu au journal : %q", s)
	}
	if s := serveurJournal("mail.famille-dupont.example"); strings.Contains(s, "dupont") {
		t.Errorf("serveur personnel au journal : %q", s)
	}
}

// Les comptes Gmail et Outlook ne passent jamais par le chemin IMAP
// generique, et gardent leurs propres regles de mot de passe.
func TestCompteIMAPCloisonnement(t *testing.T) {
	registreAPart(t)
	o := boiteOrange()
	a, _ := appIMAP(t, o)
	gmail, err := a.AjouterCompte(NouveauCompte{Adresse: "moi@gmail.example", MotDePasse: "abcd efgh ijkl mnop"})
	if err != nil {
		t.Fatal(err)
	}
	if gmail.Fournisseur != comptes.FournisseurGmail || gmail.LectureSeule || gmail.Hote != "" {
		t.Fatalf("compte Gmail : %+v", gmail)
	}
	if s, _ := secrets.Lire(secrets.Cle{ID: gmail.ID, Adresse: gmail.Adresse}); s != "abcdefghijklmnop" {
		t.Fatalf("mot de passe d'application : %q", s)
	}
	if r := a.VerifierCompteIMAP(gmail.ID); r.OK || r.Code != synchro.ErreurAutre || o.Sessions() != 0 {
		t.Fatalf("controle IMAP d'un compte Gmail : %+v", r)
	}
	if _, refuse := refusLectureSeule(gmail.ID); refuse {
		t.Fatal("compte Gmail pris pour une boite en lecture seule")
	}
	if _, refuse := refusLectureSeule("inconnu"); refuse {
		t.Fatal("compte inconnu pris pour une boite en lecture seule")
	}
	reg, _ := comptes.Lire()
	c, _ := reg.Compte(gmail.ID)
	if c.ADossiers() || jetonRenouvelable(*c) {
		t.Fatalf("compte Gmail : %+v", c)
	}
	// Un compte IMAP re-ajoute avec la meme adresse : mis a jour, pas double.
	cv := ajouterOrange(t, a)
	cv2, err := a.AjouterCompte(NouveauCompte{Nom: "Orange bis", Adresse: "moi@orange.example", Fournisseur: comptes.FournisseurIMAP,
		MotDePasse: "autre", Hote: "imap.orange.fr", Port: 1993, Identifiant: "prenom.nom"})
	if err != nil || cv2.ID != cv.ID {
		t.Fatalf("compte re-ajoute : %+v %v", cv2, err)
	}
	reg, _ = comptes.Lire()
	if c, _ := reg.Compte(cv.ID); len(reg.Comptes) != 2 || c.Port != 1993 || c.Identifiant != "prenom.nom" || c.IdentifiantIMAP() != "prenom.nom" || c.Nom != "Orange bis" {
		t.Fatalf("registre apres le second ajout : %+v", reg.Comptes)
	}
	if s, _ := secrets.Lire(secrets.Cle{ID: cv.ID, Adresse: cv.Adresse}); s != "autre" {
		t.Fatalf("mot de passe apres le second ajout : %q", s)
	}
}
