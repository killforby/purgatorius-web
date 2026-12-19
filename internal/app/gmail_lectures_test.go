package app

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/comptes"
	"github.com/louis49/purgatorius/internal/desinscription"
	"github.com/louis49/purgatorius/internal/imap/imaptest"
	"github.com/louis49/purgatorius/internal/secrets"
	"github.com/louis49/purgatorius/internal/synchro"
)

// Lectures ouvertes a une boite Gmail : apercu d'un message, recherche dans le
// texte, desinscription et suivi des lettres d'information, signalement a
// Signal Spam. Elles passent par « Tous les messages », sans rien y ecrire.
// (Ses ecritures : gmail_ecritures_test.go.)

const (
	tousGmail = "[Gmail]/Tous les messages"
	mdpGmail  = "abcd efgh ijkl mnop" // tel que Google le montre, avec ses espaces
)

func boiteGmail() *imaptest.Outlook {
	j := func(jour int) time.Time { return time.Date(2024, 6, jour, 9, 0, 0, 0, time.UTC) }
	return &imaptest.Outlook{
		Adresse: "moi@gmail.example", MotDePasse: "abcdefghijklmnop", Gmail: true,
		Categories: map[string][]uint32{"category:promotions": {12, 13}},
		Dossiers: []imaptest.DossierOutlook{
			{Nom: "INBOX", Attributs: `\HasNoChildren`, UIDValidity: 3},
			{Nom: tousGmail, Attributs: `\HasNoChildren \All`, UIDValidity: 7, Contenu: []imaptest.Message{
				{UID: 11, GmMsgID: 9001, Taille: 1000, Date: j(1), Lu: true, Libelles: []string{`\Inbox`, "Perso"}, De: "Ami <ami@x.example>", A: "moi@gmail.example", Objet: "un"},
				{UID: 12, GmMsgID: 9002, Taille: 2000, Date: j(2), Libelles: []string{`\Inbox`}, De: "Lettre <lettre@y.example>", A: "moi@gmail.example", Objet: "deux",
					Desabonnement: "<https://y.example/u?id=2>", UnClic: true},
				{UID: 13, GmMsgID: 9003, Taille: 2500, Date: j(3), Libelles: []string{`\Inbox`, "Factures"}, De: "Lettre <lettre@y.example>", A: "moi@gmail.example", Objet: "trois",
					Desabonnement: "<https://y.example/u?id=3>", UnClic: true},
				{UID: 15, GmMsgID: 9005, Taille: 5000, Date: j(5), Libelles: []string{"Factures", "Banque"}, De: "Banque <banque@z.example>", A: "moi@gmail.example", Objet: "releve", PJ: 4000},
				{UID: 19, GmMsgID: 9009, Taille: 900, Date: j(9), Libelles: []string{`\Sent`}, De: "Moi <moi@gmail.example>", A: "ami@x.example", Objet: "reponse"},
			}, Corps: map[uint32]imaptest.CorpsOutlook{
				13: {Parties: map[string]string{"1": "Votre facture de juin est disponible."}},
				19: {Parties: map[string]string{"1": "Merci pour la facture."}},
			}},
			{Nom: "[Gmail]/Spam", Attributs: `\HasNoChildren \Junk`, UIDValidity: 8, Contenu: []imaptest.Message{
				{UID: 11, GmMsgID: 9100, Taille: 700, Date: j(4), De: "Pub <pub@w.example>", Objet: "facture gagnee"},
			}},
			{Nom: "[Gmail]/Corbeille", Attributs: `\HasNoChildren \Trash`, UIDValidity: 9},
		},
	}
}

// appGmail : une application avec le compte de la fausse boite Gmail,
// synchronise.
func appGmail(t *testing.T) (*App, *imaptest.Outlook, CompteVue) {
	t.Helper()
	registreAPart(t)
	o := boiteGmail()
	a, f := appIMAP(t, o)
	attendre, _ := suiviSynchros(t, a)
	cv, err := a.AjouterCompte(NouveauCompte{Nom: "Gmail", Adresse: "moi@gmail.example", MotDePasse: mdpGmail})
	if err != nil {
		t.Fatal(err)
	}
	// Le coffre des tests est commun : le mot de passe n'y reste pas.
	t.Cleanup(func() { _ = a.SupprimerCompte(cv.ID) })
	t.Cleanup(func() { a.fermerLecteur(cv.ID) })
	if cv.Fournisseur != comptes.FournisseurGmail || cv.LectureSeule {
		t.Fatalf("compte : %+v", cv)
	}
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	if fin := attendre(); fin.Code != "" {
		t.Fatalf("synchro : %+v", fin)
	}
	// Aucune demande a Microsoft pour un compte Gmail.
	t.Cleanup(func() {
		if n := len(f.recues()); n != 0 {
			t.Errorf("%d demandes a Microsoft pour un compte Gmail", n)
		}
	})
	o.OublierCommandes()
	return a, o, cv
}

// gmailSeulement : rien que « Tous les messages », en lecture.
func gmailSeulement(t *testing.T, o *imaptest.Outlook) {
	t.Helper()
	o.VerifierLectureSeule(t)
	if e := o.Ecritures(); len(e) != 0 {
		t.Fatalf("ecritures dans la boite Gmail : %q", e)
	}
	cmds := strings.Join(o.Commandes(), "|")
	for _, interdit := range []string{`EXAMINE "INBOX"`, "Spam", "Corbeille", "SELECT"} {
		if strings.Contains(cmds, interdit) {
			t.Fatalf("%s dans les commandes : %q", interdit, cmds)
		}
	}
}

func TestGmailApercuMessage(t *testing.T) {
	a, o, cv := appGmail(t)
	sessions := o.Sessions()
	r := a.ApercuMessageOutlook(cv.ID, 15)
	if !r.OK || r.Texte == "" || len(r.Pieces) != 1 {
		t.Fatalf("apercu : %+v", r)
	}
	if o.Sessions() != sessions+1 {
		t.Fatalf("%d sessions pour un apercu", o.Sessions()-sessions)
	}
	gmailSeulement(t, o)
	// Le mot de passe d'application n'est parti qu'au serveur, sans espaces.
	for _, recu := range o.MotsDePasseRecus() {
		if recu != "abcdefghijklmnop" {
			t.Fatalf("mot de passe recu par le serveur : %q", recu)
		}
	}
	// Message inconnu : rien n'est demande au serveur.
	sessions = o.Sessions()
	if r := a.ApercuMessageOutlook(cv.ID, 4000); r.OK || r.Code != apercuAbsent || o.Sessions() != sessions {
		t.Fatalf("message inconnu : %+v", r)
	}
	// Boite renumerotee depuis la synchro.
	o.Modifier(func(o *imaptest.Outlook) { o.Dossier(tousGmail).UIDValidity = 70 })
	if r := a.ApercuMessageOutlook(cv.ID, 15); r.OK || r.Code != apercuNumerotation {
		t.Fatalf("boite renumerotee : %+v", r)
	}
	// « Tous les messages » masque en IMAP : le code de Gmail, pas un code
	// de Microsoft.
	o.Modifier(func(o *imaptest.Outlook) { o.Dossier(tousGmail).Attributs = `\HasNoChildren` })
	if r := a.ApercuMessageOutlook(cv.ID, 15); r.OK || r.Code != synchro.ErreurTousAbsent {
		t.Fatalf("« Tous les messages » masque : %+v", r)
	}
	// Mot de passe d'application revoque : un seul essai (pas de second
	// refus aupres de Google).
	o.Modifier(func(o *imaptest.Outlook) { o.MotDePasse = "revoque" })
	sessions = o.Sessions()
	if r := a.ApercuMessageOutlook(cv.ID, 15); r.OK || r.Code != synchro.ErreurAuthentification || o.Sessions() != sessions+1 {
		t.Fatalf("mot de passe revoque : %+v (%d sessions)", r, o.Sessions()-sessions)
	}
}

func TestGmailRechercheDansLeTexte(t *testing.T) {
	a, o, cv := appGmail(t)
	var vus []ProgressionRecherche
	emettre := a.emettre
	a.emettre = func(nom string, d any) {
		if p, ok := d.(ProgressionRecherche); ok && nom == EvRecherche {
			vus = append(vus, p)
			return
		}
		emettre(nom, d)
	}
	r := a.RechercherTexteOutlook(cv.ID, "facture")
	if !r.OK || r.Trouves != 2 || r.Dossiers != 1 || r.Ignores != 0 {
		t.Fatalf("recherche : %+v", r)
	}
	if len(vus) != 2 || vus[0].Dossier != tousGmail || vus[1].Faits != 1 {
		t.Fatalf("avancement : %+v", vus)
	}
	gmailSeulement(t, o)
	if cmds := strings.Join(o.Commandes(), "|"); strings.Contains(cmds, "FETCH") {
		t.Fatalf("message telecharge pour une recherche : %q", cmds)
	}
	// La carte reunit ces messages a la recherche rapide.
	tot, err := a.TotauxRecherche(cv.ID, "", "", "facture", "")
	if err != nil || !tot.Texte || tot.Nombre != 2 {
		t.Fatalf("totaux : %+v %v", tot, err)
	}
	idx, err := a.IndexListe(cv.ID, cache.RequeteListe{Tri: "taille", Mots: cache.Mots{Recherche: "facture", Texte: true}})
	if err != nil || len(idx.UIDs) != 2 || idx.UIDs[0]+idx.UIDs[1] != 13+19 {
		t.Fatalf("liste sous recherche : %+v %v", idx.UIDs, err)
	}
}

func TestGmailDesinscription(t *testing.T) {
	a, o, cv := appGmail(t)
	var demandes []string
	a.demanderDesinscription = func(_ context.Context, lien string) error {
		demandes = append(demandes, lien)
		return nil
	}
	a.ouvrirLien = func(context.Context, string) (desinscription.Page, error) {
		t.Error("lien visite sans demande")
		return desinscription.Page{}, nil
	}
	p := a.PreparerDesinscriptionOutlook(cv.ID, []uint32{11, 12, 13, 19})
	// Le message envoye (19) n'a pas d'expediteur a quitter.
	if !p.OK || len(p.Lignes) != 2 {
		t.Fatalf("preparation : %+v", p)
	}
	parAdresse := map[string]LigneDesinscription{}
	for _, l := range p.Lignes {
		parAdresse[l.Expediteur] = l
	}
	if l := parAdresse["lettre@y.example"]; l.Methode != desinscription.Clic || l.Cible != "y.example" || l.Messages != 2 {
		t.Fatalf("lettre : %+v", l)
	}
	if l := parAdresse["ami@x.example"]; l.Methode != desinscription.Aucune {
		t.Fatalf("ami : %+v", l)
	}
	gmailSeulement(t, o)
	if cmds := strings.Join(o.Commandes(), "|"); strings.Contains(cmds, "BODY[") {
		t.Fatalf("lecture qui marquerait le message : %q", cmds)
	}
	// Le message le plus recent de l'expediteur donne l'adresse de la demande.
	res := a.SeDesinscrireOutlook(cv.ID, []string{"lettre@y.example", "ami@x.example"})
	if len(res) != 2 || !res[0].OK || res[1].OK || res[1].Code != "inconnu" || len(demandes) != 1 || demandes[0] != "https://y.example/u?id=3" {
		t.Fatalf("demandes : %+v %q", res, demandes)
	}
	// Ecran Newsletters : les expediteurs, puis leur offre.
	o.OublierCommandes()
	e, err := a.LettresOutlook(cv.ID)
	if err != nil || len(e.Lignes) != 3 || e.Lignes[0].Adresse != "lettre@y.example" || e.Lignes[0].Messages != 2 || e.Lignes[0].Moyen != "clic" {
		t.Fatalf("lettres : %+v %v", e, err)
	}
	if an := a.AnalyserLettresOutlook(cv.ID); !an.OK || an.Lus != 3 {
		t.Fatalf("analyse : %+v", an)
	}
	gmailSeulement(t, o)
	if res := a.SeDesinscrireLettresOutlook(cv.ID, []string{"Lettre@Y.example"}); len(res) != 1 || !res[0].OK || len(demandes) != 2 {
		t.Fatalf("desinscription depuis Newsletters : %+v", res)
	}
}

func TestGmailSignalement(t *testing.T) {
	a, o, cv := appGmail(t)
	f := nouveauFauxSignalSpam(t, a)
	t.Cleanup(func() { _ = secrets.Supprimer(cleSignalSpam) })
	if r := a.EnregistrerSignalSpam("moi@free.example", mdpSignalSpam); !r.OK {
		t.Fatalf("enregistrement : %+v", r)
	}
	ap, err := a.ApercuSignalement(cv.ID, []uint32{12, 15})
	if err != nil || ap.Nombre != 2 || len(ap.Lignes) != 2 || !ap.Configure {
		t.Fatalf("apercu de signalement : %+v %v", ap, err)
	}
	r := a.SignalerMessages(cv.ID, []uint32{12}, 1)
	if r.Code != "" || len(r.Acceptes) != 1 || r.Acceptes[0] != 12 {
		t.Fatalf("signalement : %+v", r)
	}
	recus := f.signalements()
	if len(recus) != 1 || !strings.Contains(recus[0].message, "Subject: deux") || recus[0].dossier == "" {
		t.Fatalf("recu par le service : %+v", recus)
	}
	// Le service ne recoit pas le mot de passe de la boite.
	if strings.Contains(recus[0].motDePasse, "abcd") || recus[0].identifiant != "moi@free.example" {
		t.Fatalf("identifiants recus par le service : %+v", recus[0])
	}
	gmailSeulement(t, o)
	// Nombre confirme different : rien ne part.
	if r := a.SignalerMessages(cv.ID, []uint32{12, 15}, 1); r.Code != "ecart" || len(f.signalements()) != 1 {
		t.Fatalf("ecart : %+v", r)
	}
}

// Les ecritures par dossier restent fermees au compte Gmail lui-meme : sa
// corbeille passe par le Purgatoire, et les vidages par sa vue « spam et
// corbeille » (gmail_ecritures_test.go). Refusees avant toute connexion.
func TestGmailEcrituresParDossierFermees(t *testing.T) {
	a, o, cv := appGmail(t)
	sessions := o.Sessions()
	if r := a.MettreALaCorbeilleOutlook(cv.ID, nil, 1); r.Code != synchro.ErreurAutre || r.Deplaces != 0 {
		t.Fatalf("corbeille par dossier : %+v", r)
	}
	if r := a.ViderCorbeilleOutlook(cv.ID, 1); r.Code != synchro.ErreurAutre {
		t.Fatalf("vidage de la corbeille : %+v", r)
	}
	if r := a.ViderIndesirablesOutlook(cv.ID, 1); r.Code != synchro.ErreurAutre {
		t.Fatalf("vidage des indesirables : %+v", r)
	}
	if _, err := a.ApercuVidageCorbeilleOutlook(cv.ID); err == nil {
		t.Fatal("apercu du vidage de la corbeille rendu pour le compte lui-meme")
	}
	if _, err := a.ApercuVidageIndesirablesOutlook(cv.ID); err == nil {
		t.Fatal("apercu du vidage du spam rendu pour le compte lui-meme")
	}
	if o.Sessions() != sessions || len(o.Ecritures()) != 0 {
		t.Fatalf("%d sessions, ecritures %q", o.Sessions()-sessions, o.Ecritures())
	}
	// Le compte n'est pas pour autant « en lecture seule » : sa corbeille
	// passe par le Purgatoire, comme avant.
	if e := a.Etat(); len(e.Comptes) != 1 || e.Comptes[0].LectureSeule {
		t.Fatalf("etat : %+v", e.Comptes)
	}
}

// Le chemin d'origine de Gmail (Purgatoire, puis corbeille de Gmail) reste le
// sien : il marche a cote des lectures, et celles-ci suivent ce qu'il fait.
func TestGmailCorbeillePuisLectures(t *testing.T) {
	a, o, cv := appGmail(t)
	attendre, _ := suiviSynchros(t, a)
	if lot, err := a.EnvoyerPurgatoire(cv.ID, []uint32{12}); err != nil || lot.Nombre != 1 {
		t.Fatalf("purgatoire : %+v %v", lot, err)
	}
	if r := a.MettreALaCorbeille(cv.ID, 1); r.Code != "" || r.Deplaces != 1 {
		t.Fatalf("corbeille : %+v", r)
	}
	if e := o.Ecritures(); len(e) != 1 || e[0] != `UID MOVE 12 "[Gmail]/Corbeille"` {
		t.Fatalf("ecritures : %q", e)
	}
	if d := o.Dossier("[Gmail]/Corbeille"); len(d.Contenu) != 1 || d.Contenu[0].GmMsgID != 9002 {
		t.Fatalf("corbeille de la fausse boite : %+v", d.Contenu)
	}
	// Le message parti n'a plus d'apercu, ni avant ni apres la synchro
	// suivante ; un message reste en a toujours un.
	if r := a.ApercuMessageOutlook(cv.ID, 12); r.OK || r.Code != apercuAbsent {
		t.Fatalf("apercu du message parti : %+v", r)
	}
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	if fin := attendre(); fin.Code != "" {
		t.Fatalf("synchro suivante : %+v", fin)
	}
	if r := a.ApercuMessageOutlook(cv.ID, 12); r.OK || r.Code != apercuAbsent {
		t.Fatalf("apercu du message parti, apres synchro : %+v", r)
	}
	if r := a.ApercuMessageOutlook(cv.ID, 15); !r.OK || len(r.Pieces) != 1 {
		t.Fatalf("apercu d'un message reste : %+v", r)
	}
	// La recherche dans le texte ne rend que ce qui reste dans la carte.
	if r := a.RechercherTexteOutlook(cv.ID, "facture"); !r.OK || r.Trouves != 2 {
		t.Fatalf("recherche apres la corbeille : %+v", r)
	}
}

// Les options de lecture d'un compte Gmail : mot de passe d'application lu au
// coffre, serveur de Gmail par defaut (aucun autre hote), jamais de jeton, et
// rien ne s'ecrit avec elles.
func TestOptionsLectureGmail(t *testing.T) {
	a, _, cv := appGmail(t)
	r, err := comptes.Lire()
	if err != nil {
		t.Fatal(err)
	}
	c, ok := r.Compte(cv.ID)
	if !ok {
		t.Fatal("compte Gmail absent du registre")
	}
	for _, frais := range []bool{false, true} {
		opt := a.optionsLecture(*c, frais)
		if !opt.Gmail || !opt.LectureSeule || opt.Jeton != nil || opt.MotDePasse == nil || opt.Hote != "" || opt.Identifiant != "" || opt.Adresse != "moi@gmail.example" {
			t.Fatalf("options de lecture Gmail (frais=%v) : %+v", frais, opt)
		}
		// Tel qu'il a ete range a l'ajout du compte : sans ses espaces.
		mdp, err := opt.MotDePasse(context.Background())
		if err != nil || mdp != "abcdefghijklmnop" {
			t.Fatalf("mot de passe lu au coffre : %q %v", mdp, err)
		}
	}
	if jetonRenouvelable(*c) || ecrituresOuvertes(*c) || !desinscriptionOuverte(*c) {
		t.Fatal("un compte Gmail : pas de jeton a renouveler, pas d'ecriture par dossier, desinscription ouverte")
	}
}

// Liste des libelles d'un compte Gmail et filtre par libelle : tout se lit
// dans le cache, sans session, et chaque ecran compte sous le meme filtre.
func TestGmailLibelles(t *testing.T) {
	a, o, cv := appGmail(t)
	sessions := o.Sessions()
	l, err := a.LibellesGmail(cv.ID, "", "", cache.Mots{})
	voulu := []cache.LigneLibelle{
		{Libelle: `\Inbox`, Nombre: 3, Taille: 5500}, {Libelle: `\Sent`, Nombre: 1, Taille: 900},
		{Libelle: "Banque", Nombre: 1, Taille: 5000}, {Libelle: "Factures", Nombre: 2, Taille: 7500}, {Libelle: "Perso", Nombre: 1, Taille: 1000},
		{Libelle: cache.LibelleSans},
	}
	if err != nil || !reflect.DeepEqual(l, voulu) {
		t.Fatalf("libelles : %+v %v", l, err)
	}
	idx, err := a.IndexListe(cv.ID, cache.RequeteListe{Tri: "taille", Mots: cache.Mots{Libelle: "Factures"}})
	if err != nil || len(idx.UIDs) != 2 || idx.UIDs[0]+idx.UIDs[1] != 13+15 {
		t.Fatalf("liste sous Factures : %+v %v", idx.UIDs, err)
	}
	niveau, err := a.Carte(cv.ID, cache.RequeteCarte{Axes: []string{"expediteur"}, Metrique: "taille", Mots: cache.Mots{Libelle: "Factures"}})
	if err != nil || niveau.Nombre != 2 || niveau.Taille != 7500 || len(niveau.Noeuds) != 2 {
		t.Fatalf("carte sous Factures : %+v %v", niveau, err)
	}
	if o.Sessions() != sessions {
		t.Fatalf("%d sessions pour lire des libelles", o.Sessions()-sessions)
	}
	// Recherche dans le texte, puis filtre : seul le message trouve qui porte
	// le libelle reste (13 ; le 19, trouve aussi, est un message envoye).
	if r := a.RechercherTexteOutlook(cv.ID, "facture"); !r.OK || r.Trouves != 2 {
		t.Fatalf("recherche dans le texte : %+v", r)
	}
	tot, err := a.TotauxRecherche(cv.ID, "", "", "facture", "Factures")
	if err != nil || !tot.Texte || tot.Nombre != 1 || tot.Taille != 2500 || tot.RapideNombre != 0 {
		t.Fatalf("totaux sous Factures : %+v %v", tot, err)
	}
	if tot, err = a.TotauxRecherche(cv.ID, "", "", "facture", ""); err != nil || tot.Nombre != 2 {
		t.Fatalf("totaux sans libelle choisi : %+v %v", tot, err)
	}
	sous, err := a.LibellesGmail(cv.ID, "", "", cache.Mots{Recherche: "facture", Texte: true, Libelle: "Perso"})
	par := map[string]int{}
	for _, x := range sous {
		par[x.Libelle] = x.Nombre
	}
	if err != nil || len(sous) != 6 || par["Factures"] != 1 || par[`\Sent`] != 1 || par[`\Inbox`] != 1 || par["Perso"] != 0 {
		t.Fatalf("libelles sous recherche : %+v %v", sous, err)
	}
	// Un bloc envoye au Purgatoire sous un libelle n'emporte que ses messages.
	lot, err := a.EnvoyerBlocPurgatoire(cv.ID, cache.RequeteBloc{Chemin: []cache.Filtre{{Axe: "expediteur", Valeur: "lettre@y.example"}}, Nombre: 1, Taille: 2500, Mots: cache.Mots{Libelle: "Factures"}})
	if err != nil || lot.Ecart || lot.Nombre != 1 || len(lot.UIDs) != 1 || lot.UIDs[0] != 13 {
		t.Fatalf("bloc sous Factures : %+v %v", lot, err)
	}
	if _, err := a.LibellesGmail("compte-inconnu", "", "", cache.Mots{}); err == nil {
		t.Fatal("libelles d'un compte inconnu")
	}
}

// Une boite a dossiers n'a pas de liste de libelles : les siens ne sont que
// le reflet de ses dossiers, deja listes.
func TestLibellesGmailAutreBoite(t *testing.T) {
	registreAPart(t)
	b := boiteOrange()
	a, _ := appIMAP(t, b)
	attendre, _ := suiviSynchros(t, a)
	cv := ajouterOrange(t, a)
	t.Cleanup(func() { _ = a.SupprimerCompte(cv.ID) })
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	if fin := attendre(); fin.Code != "" {
		t.Fatalf("synchro : %+v", fin)
	}
	if l, err := a.LibellesGmail(cv.ID, "", "", cache.Mots{}); err != nil || l == nil || len(l) != 0 {
		t.Fatalf("libelles d'une boite a dossiers : %+v %v", l, err)
	}
}
