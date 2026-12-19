package app

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/comptes"
	"github.com/louis49/purgatorius/internal/imap"
	"github.com/louis49/purgatorius/internal/imap/imaptest"
	"github.com/louis49/purgatorius/internal/microsoft"
	"github.com/louis49/purgatorius/internal/secrets"
	"github.com/louis49/purgatorius/internal/store"
	"github.com/louis49/purgatorius/internal/synchro"
)

// Les tests du paquet suivent les synchros une a une : celle de la vue « spam
// et corbeille » ne suit celle d'un compte Gmail que la ou un test le demande
// (avecSuiteRebut).
func init() { suiteRebut = false }

func avecSuiteRebut(t *testing.T) {
	t.Helper()
	suiteRebut = true
	t.Cleanup(func() { suiteRebut = false })
}

// appGmailRebut : comme appGmail, la vue « spam et corbeille » synchronisee
// elle aussi. La fausse boite a trois spams (un avec une piece jointe) et deux
// messages a la corbeille, en plus de ses cinq messages.
func appGmailRebut(t *testing.T) (*App, *imaptest.Outlook, CompteVue, string) {
	t.Helper()
	a, o, cv := appGmail(t)
	o.Modifier(func(o *imaptest.Outlook) {
		o.Dossier("[Gmail]/Spam").Contenu = []imaptest.Message{
			{UID: 11, GmMsgID: 9100, Taille: 700, Date: o.Dossier(tousGmail).Contenu[0].Date, De: "Pub <pub@w.example>", A: "moi@gmail.example", Objet: "facture gagnee"},
			{UID: 12, GmMsgID: 9101, Taille: 4200, Date: o.Dossier(tousGmail).Contenu[1].Date, De: "Loterie <loto@v.example>", A: "moi@gmail.example", Objet: "gros lot", PJ: 3000},
			{UID: 13, GmMsgID: 9102, Taille: 300, Date: o.Dossier(tousGmail).Contenu[2].Date, Lu: true, De: "Pub <pub@w.example>", A: "moi@gmail.example", Objet: "derniere chance"},
		}
		o.Dossier("[Gmail]/Spam").Corps = map[uint32]imaptest.CorpsOutlook{13: {Parties: map[string]string{"1": "Votre facture impayee."}}}
		o.Dossier("[Gmail]/Corbeille").Contenu = []imaptest.Message{
			{UID: 4, GmMsgID: 9200, Taille: 1500, Date: o.Dossier(tousGmail).Contenu[3].Date, Lu: true, De: "Ami <ami@x.example>", A: "moi@gmail.example", Objet: "vieux"},
			{UID: 5, GmMsgID: 9201, Taille: 2500, Date: o.Dossier(tousGmail).Contenu[4].Date, Lu: true, De: "Lettre <lettre@y.example>", A: "moi@gmail.example", Objet: "jete"},
		}
	})
	vue := comptes.IDRebut(cv.ID)
	attendre, _ := suiviSynchros(t, a)
	if err := a.LancerSynchro(vue); err != nil {
		t.Fatal(err)
	}
	if fin := attendre(); fin.Code != "" || fin.Compte != vue || fin.Lus != 5 {
		t.Fatalf("synchro de la vue : %+v", fin)
	}
	o.VerifierLectureSeule(t)
	o.OublierCommandes()
	return a, o, cv, vue
}

// rebutSeulement : la vue ne lit que le spam et la corbeille, sans rien ecrire.
func rebutSeulement(t *testing.T, o *imaptest.Outlook) string {
	t.Helper()
	o.VerifierLectureSeule(t)
	if e := o.Ecritures(); len(e) != 0 {
		t.Fatalf("ecritures dans la boite Gmail : %q", e)
	}
	cmds := strings.Join(o.Commandes(), "|")
	for _, interdit := range []string{`"INBOX"`, "Tous les messages", "SELECT", "X-GM-", "AUTHENTICATE"} {
		if strings.Contains(cmds, interdit) {
			t.Fatalf("%s dans les commandes de la vue : %q", interdit, cmds)
		}
	}
	// La session s'ouvre comme celle de la synchro du compte : par LOGIN.
	if !strings.Contains(cmds, "LOGIN") {
		t.Fatalf("session de la vue ouverte sans LOGIN : %q", cmds)
	}
	return cmds
}

func TestVueRebutDuRegistre(t *testing.T) {
	if comptes.HoteRebut != imap.HoteGmail {
		t.Fatalf("serveur de la vue : %q", comptes.HoteRebut)
	}
	r := comptes.Registre{Comptes: []comptes.Compte{
		{ID: "aaaaaaaaaaaa", Nom: "Perso", Adresse: "moi@gmail.example", Couleur: "#112233", SynchroComplete: true},
		{ID: "bbbbbbbbbbbb", Nom: "Hotmail", Adresse: "moi@hotmail.example", Mode: comptes.ModeOAuthMicrosoft},
		{ID: "cccccccccccc", Nom: "Free", Adresse: "moi@free.example", Mode: comptes.ModeMotDePasseIMAP, Hote: "imap.free.fr", Ecritures: true},
	}}
	v, ok := r.Vue("aaaaaaaaaaaa-rebut")
	if !ok || !v.Rebut || v.Parent != "aaaaaaaaaaaa" || v.ID != "aaaaaaaaaaaa-rebut" || v.Fournisseur() != comptes.FournisseurIMAP ||
		v.Hote != "imap.gmail.com" || v.Port != 993 || v.IdentifiantIMAP() != "moi@gmail.example" || v.Ecritures || v.Nom != "Perso" || !v.SynchroComplete {
		t.Fatalf("vue d'un compte Gmail : %+v %v", v, ok)
	}
	// Un compte enregistre est rendu tel quel ; il n'est pas une vue.
	if c, ok := r.Vue("cccccccccccc"); !ok || c.Rebut || c.Parent != "" || c.Hote != "imap.free.fr" || !c.Ecritures {
		t.Fatalf("compte enregistre : %+v %v", c, ok)
	}
	// Pas de vue pour une boite a dossiers, un compte inconnu, ni une vue de vue.
	for _, id := range []string{"bbbbbbbbbbbb-rebut", "cccccccccccc-rebut", "dddddddddddd-rebut", "aaaaaaaaaaaa-rebut-rebut", "-rebut", ""} {
		if v, ok := r.Vue(id); ok {
			t.Errorf("vue rendue pour %q : %+v", id, v)
		}
	}
	// Le registre ne connait pas la vue : rien ne peut l'y modifier.
	if _, ok := r.Compte("aaaaaaaaaaaa-rebut"); ok {
		t.Fatal("vue trouvee parmi les comptes enregistres")
	}
	if len(r.Comptes) != 3 {
		t.Fatalf("registre modifie : %+v", r.Comptes)
	}
}

func TestClasserRebut(t *testing.T) {
	liste := []imap.Dossier{
		{Nom: "INBOX", Attributs: []string{`\HasNoChildren`}},
		{Nom: "[Gmail]", Attributs: []string{`\Noselect`, `\HasChildren`}},
		{Nom: "[Gmail]/Tous les messages", Attributs: []string{`\All`}},
		{Nom: "[Gmail]/Corbeille", Attributs: []string{`\Trash`}},
		{Nom: "[Gmail]/Spam", Attributs: []string{`\Junk`}},
		// Des libelles nommes comme une corbeille ou un spam : ce ne sont
		// pas ceux que le serveur designe.
		{Nom: "Trash", Attributs: []string{`\HasNoChildren`}},
		{Nom: "Spam", Attributs: []string{`\HasNoChildren`}},
		{Nom: "Junk", Attributs: []string{`\HasNoChildren`}},
		{Nom: "[Gmail]/Messages envoyés", Attributs: []string{`\Sent`}},
	}
	d := classerRebut(liste)
	if len(d) != 2 || d[0].Nom != "[Gmail]/Corbeille" || d[0].Role != microsoft.RoleCorbeille || d[0].Devine || !d[0].Compte ||
		d[1].Nom != "[Gmail]/Spam" || d[1].Role != microsoft.RoleIndesirables || d[1].Devine || !d[1].Compte {
		t.Fatalf("dossiers gardes : %+v", d)
	}
	if d := classerRebut(liste[:3]); len(d) != 0 {
		t.Fatalf("sans dossier designe : %+v", d)
	}
}

func TestGmailRebutSynchroEtCarte(t *testing.T) {
	a, o, cv, vue := appGmailRebut(t)
	// Le mot de passe d'application n'est alle qu'au serveur, sans espaces.
	for _, recu := range o.MotsDePasseRecus() {
		if recu != "abcdefghijklmnop" {
			t.Fatalf("mot de passe recu par le serveur : %q", recu)
		}
	}
	e, err := a.RebutGmail(cv.ID)
	if err != nil || e.Vue != vue || !e.Synchronise ||
		e.Indesirables != (LigneRebut{Dossier: "[Gmail]/Spam", Nombre: 3, Taille: 5200}) ||
		e.Corbeille != (LigneRebut{Dossier: "[Gmail]/Corbeille", Nombre: 2, Taille: 4000}) {
		t.Fatalf("etat de la vue : %+v %v", e, err)
	}
	// La vue a sa carte : les deux dossiers, rien d'autre.
	niveau, err := a.Carte(vue, cache.RequeteCarte{Axes: []string{"dossier"}, Metrique: "taille"})
	if err != nil || niveau.Nombre != 5 || niveau.Taille != 9200 || len(niveau.Noeuds) != 2 {
		t.Fatalf("carte de la vue : %+v %v", niveau, err)
	}
	dossiers, err := a.DossiersOutlook(vue, "", "", cache.Mots{})
	if err != nil || len(dossiers) != 2 {
		t.Fatalf("dossiers de la vue : %+v %v", dossiers, err)
	}
	spam, err := a.IndexListe(vue, cache.RequeteListe{Tri: "taille", Chemin: []cache.Filtre{{Axe: "dossier", Valeur: "[Gmail]/Spam"}}})
	if err != nil || len(spam.UIDs) != 3 {
		t.Fatalf("liste du spam : %+v %v", spam, err)
	}
	// La carte du compte, elle, n'a pas change : ses cinq messages.
	principal, err := a.Carte(cv.ID, cache.RequeteCarte{Axes: []string{"expediteur"}, Metrique: "taille"})
	if err != nil || principal.Nombre != 5 {
		t.Fatalf("carte du compte : %+v %v", principal, err)
	}
	if l, err := a.LibellesGmail(cv.ID, "", "", cache.Mots{}); err != nil || len(l) != 6 {
		t.Fatalf("libelles du compte : %+v %v", l, err)
	}
	// Les caches sont a part, sur le disque aussi.
	for _, rel := range []string{"cache/comptes/" + vue + "/cache.db", "cache/comptes/" + cv.ID + "/cache.db"} {
		p, err := store.CheminAbsolu(rel)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("cache %s : %v", rel, err)
		}
	}
	// Le registre n'a qu'un compte, et il n'a pas change de nature.
	r, err := comptes.Lire()
	if err != nil || len(r.Comptes) != 1 || r.Comptes[0].ID != cv.ID || r.Comptes[0].Fournisseur() != comptes.FournisseurGmail || r.Comptes[0].Ecritures {
		t.Fatalf("registre : %+v %v", r.Comptes, err)
	}
	if et := a.Etat(); len(et.Comptes) != 1 || et.Comptes[0].ID != cv.ID {
		t.Fatalf("comptes montres : %+v", et.Comptes)
	}
	// Un spam de plus, un message sorti de la corbeille : la synchro suivante
	// de la vue le voit.
	o.Modifier(func(o *imaptest.Outlook) {
		d := o.Dossier("[Gmail]/Spam")
		d.Contenu = append(d.Contenu, imaptest.Message{UID: 14, GmMsgID: 9103, Taille: 100, Date: d.Contenu[0].Date, De: "Pub <pub@w.example>", Objet: "encore"})
		c := o.Dossier("[Gmail]/Corbeille")
		c.Contenu = c.Contenu[:1]
	})
	attendre, _ := suiviSynchros(t, a)
	if err := a.LancerSynchro(vue); err != nil {
		t.Fatal(err)
	}
	if fin := attendre(); fin.Code != "" || fin.Lus != 1 || fin.Supprimes != 1 {
		t.Fatalf("synchro suivante de la vue : %+v", fin)
	}
	if e, err := a.RebutGmail(cv.ID); err != nil || e.Indesirables.Nombre != 4 || e.Corbeille.Nombre != 1 {
		t.Fatalf("etat apres la synchro suivante : %+v %v", e, err)
	}
	rebutSeulement(t, o)
}

func TestGmailRebutLectures(t *testing.T) {
	a, o, cv, vue := appGmailRebut(t)
	spam, err := a.IndexListe(vue, cache.RequeteListe{Tri: "taille", Desc: true, Chemin: []cache.Filtre{{Axe: "dossier", Valeur: "[Gmail]/Spam"}}})
	if err != nil || len(spam.UIDs) != 3 {
		t.Fatalf("liste du spam : %+v %v", spam, err)
	}
	gros := spam.UIDs[0] // « gros lot », avec sa piece jointe
	// Apercu.
	r := a.ApercuMessageOutlook(vue, gros)
	if !r.OK || r.Texte == "" || len(r.Pieces) != 1 {
		t.Fatalf("apercu d'un spam : %+v", r)
	}
	cmds := rebutSeulement(t, o)
	if !strings.Contains(cmds, `EXAMINE "[Gmail]/Spam"`) || !strings.Contains(cmds, "BODY.PEEK[") || strings.Contains(cmds, "Corbeille") {
		t.Fatalf("commandes de l'apercu : %q", cmds)
	}
	// Recherche dans le texte : dans les deux dossiers de la vue.
	o.OublierCommandes()
	// (Deux messages : « facture gagnee » par son objet, « derniere chance »
	// par son texte.)
	if rt := a.RechercherTexteOutlook(vue, "facture"); !rt.OK || rt.Trouves != 2 || rt.Dossiers != 2 {
		t.Fatalf("recherche dans le texte : %+v", rt)
	}
	cmds = rebutSeulement(t, o)
	if !strings.Contains(cmds, `EXAMINE "[Gmail]/Spam"`) || !strings.Contains(cmds, `EXAMINE "[Gmail]/Corbeille"`) || strings.Contains(cmds, "FETCH") {
		t.Fatalf("commandes de la recherche : %q", cmds)
	}
	tot, err := a.TotauxRecherche(vue, "", "", "facture", "")
	if err != nil || !tot.Texte || tot.Nombre != 2 || tot.RapideNombre != 1 {
		t.Fatalf("totaux de la recherche : %+v %v", tot, err)
	}
	// Signalement a Signal Spam : le message vient du spam, et le service
	// ne recoit pas le mot de passe de la boite.
	f := nouveauFauxSignalSpam(t, a)
	t.Cleanup(func() { _ = secrets.Supprimer(cleSignalSpam) })
	if r := a.EnregistrerSignalSpam("moi@free.example", mdpSignalSpam); !r.OK {
		t.Fatalf("enregistrement : %+v", r)
	}
	o.OublierCommandes()
	rs := a.SignalerMessages(vue, []uint32{gros}, 1)
	if rs.Code != "" || len(rs.Acceptes) != 1 {
		t.Fatalf("signalement d'un spam : %+v", rs)
	}
	recus := f.signalements()
	if len(recus) != 1 || recus[0].dossier != "1" || !strings.Contains(recus[0].message, "Subject: gros lot") || strings.Contains(recus[0].motDePasse, "abcd") {
		t.Fatalf("recu par le service : %+v", recus)
	}
	rebutSeulement(t, o)
	// L'historique note le signalement au compte lui-meme, pas a sa vue.
	h, err := a.Historique()
	if err != nil || len(h.Lignes) != 1 || h.Lignes[0].Compte != cv.ID || h.Lignes[0].Nom != cv.Nom || len(h.Comptes) != 1 || h.Comptes[0].ID != cv.ID {
		t.Fatalf("historique : %+v %v", h, err)
	}
	// Un numero de la vue n'est pas un numero du compte, et inversement.
	if r := a.ApercuMessageOutlook(cv.ID, gros); r.OK {
		t.Fatalf("un spam lu par le compte : %+v", r)
	}
	if r := a.ApercuMessageOutlook(vue, 4000); r.OK || r.Code != apercuAbsent {
		t.Fatalf("message inconnu de la vue : %+v", r)
	}
}

// La vue n'a que deux ecritures, ses vidages (gmail_ecritures_test.go), et ce
// n'est pas un compte : rien d'autre de ce qui ecrit dans une boite ou gere
// un compte ne l'accepte, avant toute connexion.
func TestGmailRebutRienNEcrit(t *testing.T) {
	a, o, cv, vue := appGmailRebut(t)
	spam, err := a.IndexListe(vue, cache.RequeteListe{Tri: "taille", Chemin: []cache.Filtre{{Axe: "dossier", Valeur: "[Gmail]/Spam"}}})
	if err != nil || len(spam.UIDs) != 3 {
		t.Fatal(err)
	}
	sessions := o.Sessions()
	if r := a.MettreEnIndesirablesOutlook(vue, spam.UIDs[:1], 1); r.Code == "" || r.Deplaces != 0 {
		t.Fatalf("mise en indesirables : %+v", r)
	}
	// Un message de la corbeille ne part pas davantage au spam.
	jetes, err := a.IndexListe(vue, cache.RequeteListe{Tri: "taille", Chemin: []cache.Filtre{{Axe: "dossier", Valeur: "[Gmail]/Corbeille"}}})
	if err != nil || len(jetes.UIDs) != 2 {
		t.Fatalf("liste de la corbeille : %+v %v", jetes, err)
	}
	if r := a.MettreEnIndesirablesOutlook(vue, jetes.UIDs[:1], 1); r.Code != synchro.ErreurAutre || r.Deplaces != 0 {
		t.Fatalf("mise en indesirables d'un message de la corbeille : %+v", r)
	}
	if lot, err := a.EnvoyerPurgatoire(vue, spam.UIDs[:1]); err != nil || lot.Nombre != 1 {
		t.Fatalf("purgatoire de la vue : %+v %v", lot, err)
	}
	if r := a.MettreALaCorbeilleOutlook(vue, nil, 1); r.Code == "" || r.Deplaces != 0 {
		t.Fatalf("corbeille par dossier : %+v", r)
	}
	if r := a.MettreALaCorbeille(vue, 1); r.Code == "" || r.Deplaces != 0 {
		t.Fatalf("corbeille de Gmail : %+v", r)
	}
	// Ses vidages ne partent pas sans le nombre confirme, ni avec un autre
	// nombre que celui que l'ecran a montre.
	if r := a.ViderCorbeilleOutlook(vue, 0); r.Code != "ecart" || r.Deplaces != 0 {
		t.Fatalf("vidage de la corbeille sans nombre : %+v", r)
	}
	if r := a.ViderIndesirablesOutlook(vue, 0); r.Code != "ecart" || r.Deplaces != 0 {
		t.Fatalf("vidage du spam sans nombre : %+v", r)
	}
	if r := a.ViderCorbeilleOutlook(vue, 3); r.Code != "ecart" || r.Deplaces != 0 {
		t.Fatalf("vidage de la corbeille, autre nombre : %+v", r)
	}
	if r := a.ViderIndesirablesOutlook(vue, 2); r.Code != "ecart" || r.Deplaces != 0 {
		t.Fatalf("vidage du spam, autre nombre : %+v", r)
	}
	if _, err := a.ApercuBlocageOutlook(vue, spam.UIDs); err == nil {
		t.Fatal("apercu de blocage rendu pour la vue")
	}
	if _, err := a.BlocagesOutlook(vue); err == nil {
		t.Fatal("blocages rendus pour la vue")
	}
	if r := a.AppliquerBlocagesOutlook(vue); r.Code == "" || r.Deplaces != 0 {
		t.Fatalf("blocages appliques a la vue : %+v", r)
	}
	if n, err := a.BloquerExpediteursOutlook(vue, []string{"pub@w.example"}); err == nil || n != 0 {
		t.Fatalf("blocage : %d %v", n, err)
	}
	if p := a.PreparerDesinscriptionOutlook(vue, spam.UIDs); p.OK {
		t.Fatalf("desinscription depuis le spam : %+v", p)
	}
	if _, err := a.LettresOutlook(vue); err == nil {
		t.Fatal("newsletters de la vue")
	}
	if _, err := a.LibellesGmail(vue, "", "", cache.Mots{}); err == nil {
		t.Fatal("libelles de la vue")
	}
	if _, err := a.RebutGmail(vue); err == nil {
		t.Fatal("vue d'une vue")
	}
	if o.Sessions() != sessions || len(o.Ecritures()) != 0 {
		t.Fatalf("%d sessions, ecritures %q", o.Sessions()-sessions, o.Ecritures())
	}
	// Pendant la suppression du compte, sa vue ne s'ouvre plus (son cache
	// vient d'etre ferme par la suppression) et sa synchro ne part plus.
	a.mu.Lock()
	a.suppressions[cv.ID] = true
	a.mu.Unlock()
	a.fermerLecteur(vue)
	if _, err := a.Carte(vue, cache.RequeteCarte{Axes: []string{"dossier"}, Metrique: "taille"}); !errors.Is(err, errSuppression) {
		t.Fatalf("vue ouverte pendant la suppression du compte : %v", err)
	}
	if err := a.LancerSynchro(vue); err == nil {
		t.Fatal("vue synchronisee pendant la suppression du compte")
	}
	a.mu.Lock()
	delete(a.suppressions, cv.ID)
	a.mu.Unlock()
	if _, err := a.Carte(vue, cache.RequeteCarte{Axes: []string{"dossier"}, Metrique: "taille"}); err != nil {
		t.Fatal(err)
	}
	// Gestion des comptes : la vue n'en est pas un.
	if err := a.ChoisirCompte(vue); err == nil {
		t.Fatal("vue choisie comme compte actif")
	}
	if err := a.SupprimerCompte(vue); err == nil {
		t.Fatal("vue supprimee comme un compte")
	}
	if r := a.ChangerMotDePasse(vue, "autre"); r.OK {
		t.Fatalf("mot de passe de la vue change : %+v", r)
	}
	if et := a.Etat(); et.Actif != cv.ID || len(et.Comptes) != 1 {
		t.Fatalf("etat : %+v", et)
	}
	// Les options de session de la vue : lecture seule, ses deux dossiers,
	// le serveur de Gmail.
	r, err := comptes.Lire()
	if err != nil {
		t.Fatal(err)
	}
	v, ok := r.Vue(vue)
	if !ok {
		t.Fatal("vue absente")
	}
	// (Seule l'option de ses vidages permet d'ecrire.)
	if vidage := a.optionsVidageRebut(v); vidage.LectureSeule || !vidage.MotDePasseGmail || vidage.Gmail || vidage.Hote != imap.HoteGmail {
		t.Fatalf("options des vidages de la vue : %+v", vidage)
	}
	if c, ok := r.Compte(cv.ID); !ok || !a.optionsVidageRebut(*c).LectureSeule {
		t.Fatal("options des vidages ouvertes a un compte qui n'est pas une vue")
	}
	for _, opt := range []synchro.OptionsDossiers{a.optionsIMAP(v), a.optionsLecture(v, false), a.optionsEcriture(v)} {
		if !opt.LectureSeule || opt.Hote != imap.HoteGmail || opt.Jeton != nil || opt.Gmail || !opt.MotDePasseGmail || opt.Adresse != "moi@gmail.example" {
			t.Fatalf("options de la vue : %+v", opt)
		}
		if d := opt.Classer([]imap.Dossier{{Nom: "INBOX"}, {Nom: "X", Attributs: []string{`\Junk`}}}); len(d) != 1 || d[0].Nom != "X" {
			t.Fatalf("dossiers de la vue : %+v", d)
		}
		mdp, err := opt.MotDePasse(context.Background())
		if err != nil || mdp != "abcdefghijklmnop" {
			t.Fatalf("mot de passe de la vue : %q %v", mdp, err)
		}
	}
	if ecrituresOuvertes(v) || desinscriptionOuverte(v) || blocagesOuverts(v) {
		t.Fatal("ecritures, desinscription ou blocages ouverts a la vue")
	}
	if !vidageOuvert(v, actionVidage) || !vidageOuvert(v, actionVidageIndesirables) || vidageOuvert(v, actionCorbeille) || vidageOuvert(v, actionIndesirables) || vidageOuvert(v, actionBlocage) {
		t.Fatal("ecritures ouvertes a la vue : seulement ses deux vidages")
	}
	if c, ok := r.Compte(cv.ID); !ok || vidageOuvert(*c, actionVidage) || !blocagesOuverts(*c) {
		t.Fatal("compte Gmail : blocages ouverts, pas de vidage dans son propre cache")
	}
	// Le mot de passe de la vue est celui du compte, range sous l'identifiant
	// du compte (le coffre de repli, sur un serveur, range par identifiant).
	if cle := cleBoite(v); cle != (secrets.Cle{ID: cv.ID, Adresse: "moi@gmail.example"}) {
		t.Fatalf("cle du coffre pour la vue : %+v", cle)
	}
	if c, ok := r.Compte(cv.ID); !ok || cleBoite(*c) != (secrets.Cle{ID: cv.ID, Adresse: "moi@gmail.example"}) {
		t.Fatal("cle du coffre pour le compte")
	}
}

// La synchro d'un compte Gmail est suivie de celle de sa vue ; un echec de la
// seconde ne touche pas le compte.
func TestGmailRebutSuiteDeLaSynchro(t *testing.T) {
	avecSuiteRebut(t)
	registreAPart(t)
	o := boiteGmail()
	a, _ := appIMAP(t, o)
	attendre, _ := suiviSynchros(t, a)
	cv, err := a.AjouterCompte(NouveauCompte{Nom: "Gmail", Adresse: "moi@gmail.example", MotDePasse: mdpGmail})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.SupprimerCompte(cv.ID) })
	vue := comptes.IDRebut(cv.ID)
	if e, err := a.RebutGmail(cv.ID); err != nil || e.Synchronise || e.Vue != vue || e.Indesirables.Dossier != "" {
		t.Fatalf("vue avant toute synchro : %+v %v", e, err)
	}
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	if fin := attendre(); fin.Code != "" || fin.Compte != cv.ID {
		t.Fatalf("synchro du compte : %+v", fin)
	}
	if fin := attendre(); fin.Code != "" || fin.Compte != vue || fin.Lus != 1 {
		t.Fatalf("synchro de la vue, a la suite : %+v", fin)
	}
	if e, err := a.RebutGmail(cv.ID); err != nil || !e.Synchronise || e.Indesirables.Nombre != 1 || e.Corbeille.Nombre != 0 || e.Corbeille.Dossier != "[Gmail]/Corbeille" {
		t.Fatalf("vue apres la synchro : %+v %v", e, err)
	}
	// Gmail ne montre plus ni son spam ni sa corbeille en IMAP : la vue
	// echoue, le compte reste synchronise.
	o.Modifier(func(o *imaptest.Outlook) {
		o.Dossier("[Gmail]/Spam").Attributs = `\HasNoChildren`
		o.Dossier("[Gmail]/Corbeille").Attributs = `\HasNoChildren`
	})
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	if fin := attendre(); fin.Code != "" || fin.Compte != cv.ID {
		t.Fatalf("synchro du compte : %+v", fin)
	}
	if fin := attendre(); fin.Code == "" || fin.Compte != vue {
		t.Fatalf("synchro de la vue sans ses dossiers : %+v", fin)
	}
	if et := a.Etat(); len(et.Comptes) != 1 || !et.Comptes[0].SynchroComplete {
		t.Fatalf("compte apres l'echec de la vue : %+v", et.Comptes)
	}
	// Ce que la vue avait lu reste (une liste vide ne veut pas dire un dossier vide).
	if e, err := a.RebutGmail(cv.ID); err != nil || e.Indesirables.Nombre != 1 {
		t.Fatalf("vue apres l'echec : %+v %v", e, err)
	}
	// Le compte supprime, sa vue part avec lui : plus de cache, plus de lecture.
	if err := a.SupprimerCompte(cv.ID); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"cache/comptes/" + vue, "travail/comptes/" + vue, "cache/comptes/" + cv.ID} {
		p, err := store.CheminAbsolu(rel)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s reste apres la suppression du compte : %v", rel, err)
		}
	}
	if _, err := a.Carte(vue, cache.RequeteCarte{Axes: []string{"dossier"}, Metrique: "taille"}); err == nil {
		t.Fatal("vue encore lisible apres la suppression du compte")
	}
	if err := a.LancerSynchro(vue); err == nil {
		t.Fatal("vue encore synchronisable apres la suppression du compte")
	}
}

// Une boite qui n'est pas une boite Gmail n'a pas de vue.
func TestRebutAutreBoite(t *testing.T) {
	registreAPart(t)
	b := boiteOrange()
	a, _ := appIMAP(t, b)
	cv := ajouterOrange(t, a)
	t.Cleanup(func() { _ = a.SupprimerCompte(cv.ID) })
	vue := comptes.IDRebut(cv.ID)
	sessions := b.Sessions()
	if _, err := a.RebutGmail(cv.ID); err == nil {
		t.Fatal("vue rendue pour une boite IMAP")
	}
	if err := a.LancerSynchro(vue); err == nil {
		t.Fatal("synchro d'une vue pour une boite IMAP")
	}
	if _, err := a.Carte(vue, cache.RequeteCarte{Axes: []string{"dossier"}, Metrique: "taille"}); err == nil {
		t.Fatal("carte d'une vue pour une boite IMAP")
	}
	if r := a.ApercuMessageOutlook(vue, 1); r.OK {
		t.Fatalf("apercu d'une vue pour une boite IMAP : %+v", r)
	}
	if b.Sessions() != sessions {
		t.Fatalf("%d sessions ouvertes", b.Sessions()-sessions)
	}
	p, err := store.CheminAbsolu("cache/comptes/" + vue)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("un cache de vue a ete cree : %v", err)
	}
}

// Le compte supprime pendant la synchro de sa vue : elle est arretee avant que
// ses donnees ne soient effacees, et rien n'en reste.
func TestGmailRebutSupprimePendantSaSynchro(t *testing.T) {
	a, o, cv := appGmail(t)
	vue := comptes.IDRebut(cv.ID)
	o.Modifier(func(o *imaptest.Outlook) { o.Lenteur = 400 * time.Millisecond })
	attendre, _ := suiviSynchros(t, a)
	if err := a.LancerSynchro(vue); err != nil {
		t.Fatal(err)
	}
	if !a.SynchroEnCours(vue) {
		t.Fatal("la synchro de la vue n'est pas en cours")
	}
	// La vue n'est pas un compte a supprimer : le refus ne touche a rien, sa
	// synchro continue.
	if err := a.SupprimerCompte(vue); err == nil {
		t.Fatal("vue supprimee comme un compte")
	}
	if !a.SynchroEnCours(vue) {
		t.Fatal("la synchro de la vue a ete arretee par une suppression refusee")
	}
	if err := a.SupprimerCompte(cv.ID); err != nil {
		t.Fatal(err)
	}
	if a.SynchroEnCours(vue) {
		t.Fatal("la synchro de la vue continue apres la suppression du compte")
	}
	// Arretee en route ou finie de justesse, selon l'instant : dans les deux
	// cas elle est close avant l'effacement.
	if fin := attendre(); fin.Compte != vue || (fin.Code != "" && fin.Code != synchro.ErreurAnnulee) {
		t.Fatalf("fin de la synchro de la vue : %+v", fin)
	}
	for _, rel := range []string{"cache/comptes/" + vue, "travail/comptes/" + vue} {
		p, err := store.CheminAbsolu(rel)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s reste apres la suppression du compte : %v", rel, err)
		}
	}
	if len(o.Ecritures()) != 0 {
		t.Fatalf("ecritures : %q", o.Ecritures())
	}
}
