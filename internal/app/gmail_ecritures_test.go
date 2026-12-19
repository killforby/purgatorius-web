package app

import (
	"strings"
	"testing"
	"time"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/comptes"
	"github.com/louis49/purgatorius/internal/historique"
	"github.com/louis49/purgatorius/internal/imap/imaptest"
)

// Ecritures du fork dans une boite Gmail : la mise en spam de messages
// choisis, les expediteurs bloques (leurs nouveaux messages partent au spam
// apres chaque synchro), et le vidage du spam et de la corbeille depuis la vue
// « spam et corbeille ».

// evenements : ce que l'application a emis depuis le dernier releve.
type evenementsGmail struct {
	fins     chan FinSynchro
	blocages chan ResultatBlocages
	ecrits   chan FinCorbeille
	actions  chan string // Action des avancements
}

func suivreGmail(t *testing.T, a *App) *evenementsGmail {
	t.Helper()
	e := &evenementsGmail{fins: make(chan FinSynchro, 32), blocages: make(chan ResultatBlocages, 32), ecrits: make(chan FinCorbeille, 32), actions: make(chan string, 256)}
	a.emettre = func(nom string, d any) {
		switch x := d.(type) {
		case FinSynchro:
			if nom == EvTerminee || nom == EvErreur {
				e.fins <- x
			}
		case ResultatBlocages:
			e.blocages <- x
		case FinCorbeille:
			e.ecrits <- x
		case ProgressionCorbeille:
			select {
			case e.actions <- x.Action:
			default:
			}
		}
	}
	return e
}

func (e *evenementsGmail) synchro(t *testing.T, a *App, id string) FinSynchro {
	t.Helper()
	if err := a.LancerSynchro(id); err != nil {
		t.Fatal(err)
	}
	select {
	case x := <-e.fins:
		for limite := time.Now().Add(5 * time.Second); a.SynchroEnCours(x.Compte); time.Sleep(time.Millisecond) {
			if time.Now().After(limite) {
				t.Fatal("la synchro terminee reste en cours")
			}
		}
		if x.Code != "" || x.Compte != id {
			t.Fatalf("synchro de %s : %+v", id, x)
		}
		return x
	case <-time.After(10 * time.Second):
		t.Fatal("la synchro ne se termine pas")
		return FinSynchro{}
	}
}

func (e *evenementsGmail) blocage(t *testing.T) ResultatBlocages {
	t.Helper()
	select {
	case x := <-e.blocages:
		return x
	case <-time.After(10 * time.Second):
		t.Fatal("les blocages ne sont pas appliques")
		return ResultatBlocages{}
	}
}

// calme : aucun blocage annonce dans l'instant.
func (e *evenementsGmail) calme(t *testing.T, quand string) {
	t.Helper()
	time.Sleep(80 * time.Millisecond)
	select {
	case x := <-e.blocages:
		t.Fatalf("%s : blocages appliques (%+v)", quand, x)
	default:
	}
}

func gmsDe(d *imaptest.DossierOutlook) map[uint64]bool {
	out := map[uint64]bool{}
	for _, m := range d.Contenu {
		out[m.GmMsgID] = true
	}
	return out
}

func totalCarte(t *testing.T, a *App, id string) int {
	t.Helper()
	n, err := a.Carte(id, cache.RequeteCarte{Axes: []string{"expediteur"}, Metrique: "nombre"})
	if err != nil {
		t.Fatal(err)
	}
	return n.Nombre
}

func TestGmailMiseEnSpam(t *testing.T) {
	a, o, cv := appGmail(t)
	ev := suivreGmail(t, a)
	// L'apercu : tout ce qui est choisi peut partir, messages envoyes compris.
	ap, err := a.ApercuIndesirablesOutlook(cv.ID, []uint32{12, 13, 4000})
	if err != nil || ap.Nombre != 2 || ap.Taille != 4500 || ap.Deja != 0 || ap.Fixes != 0 {
		t.Fatalf("apercu : %+v %v", ap, err)
	}
	sessions := o.Sessions()
	// Jamais sans le nombre confirme, ni avec un autre nombre.
	if r := a.MettreEnIndesirablesOutlook(cv.ID, []uint32{12, 13}, 0); r.Code != "ecart" || r.Deplaces != 0 {
		t.Fatalf("sans nombre confirme : %+v", r)
	}
	if r := a.MettreEnIndesirablesOutlook(cv.ID, []uint32{12, 13}, 3); r.Code != "ecart" || r.Deplaces != 0 {
		t.Fatalf("autre nombre : %+v", r)
	}
	if o.Sessions() != sessions || len(o.Ecritures()) != 0 || totalCarte(t, a, cv.ID) != 5 {
		t.Fatalf("un ecart a ouvert %d sessions, ecritures %q", o.Sessions()-sessions, o.Ecritures())
	}
	<-ev.ecrits
	o.OublierCommandes()
	r := a.MettreEnIndesirablesOutlook(cv.ID, []uint32{12, 13}, 2)
	if r.Code != "" || r.Deplaces != 2 || r.Taille != 4500 || r.Absents+r.Ambigus+r.Refuses != 0 {
		t.Fatalf("mise en spam : %+v", r)
	}
	// Un seul deplacement, de « Tous les messages » vers le dossier \Junk,
	// apres verification de chaque message par son X-GM-MSGID.
	if e := o.Ecritures(); len(e) != 1 || e[0] != `UID MOVE 12:13 "[Gmail]/Spam"` {
		t.Fatalf("ecritures : %q", e)
	}
	cmds := strings.Join(o.Commandes(), "|")
	if !strings.Contains(cmds, `SELECT "`+tousGmail+`"`) || !strings.Contains(cmds, "X-GM-MSGID") || strings.Contains(cmds, "STORE") || strings.Contains(cmds, "EXPUNGE") || strings.Contains(cmds, "Corbeille") {
		t.Fatalf("commandes : %q", cmds)
	}
	for _, recu := range o.MotsDePasseRecus() {
		if recu != "abcdefghijklmnop" {
			t.Fatalf("mot de passe recu par le serveur : %q", recu)
		}
	}
	spam, tous := gmsDe(o.Dossier("[Gmail]/Spam")), gmsDe(o.Dossier(tousGmail))
	if len(spam) != 3 || !spam[9002] || !spam[9003] || len(tous) != 3 || tous[9002] || tous[9003] || len(o.Dossier("[Gmail]/Corbeille").Contenu) != 0 {
		t.Fatalf("fausse boite : spam %v, tous les messages %v", spam, tous)
	}
	// Les messages partis sont sortis de la carte aussitot, sans synchro.
	if totalCarte(t, a, cv.ID) != 3 {
		t.Fatalf("carte apres la mise en spam : %d messages", totalCarte(t, a, cv.ID))
	}
	if r := a.ApercuMessageOutlook(cv.ID, 12); r.OK {
		t.Fatalf("apercu d'un message parti : %+v", r)
	}
	// Annonces : avancement puis fin, sous l'action « indesirables » (l'ecran
	// ne les prend pas pour une mise a la corbeille).
	fin := <-ev.ecrits
	if fin.Compte != cv.ID || fin.Action != actionIndesirables || fin.Vidage || fin.Resultat.Deplaces != 2 {
		t.Fatalf("fin annoncee : %+v", fin)
	}
	select {
	case action := <-ev.actions:
		if action != actionIndesirables {
			t.Fatalf("avancement annonce sous l'action %q", action)
		}
	default:
		t.Fatal("aucun avancement annonce")
	}
	// Historique : note au compte.
	h, err := a.Historique()
	if err != nil || len(h.Lignes) != 1 || h.Lignes[0].Action != historique.Indesirables || h.Lignes[0].Compte != cv.ID || h.Lignes[0].Nombre != 2 || h.Lignes[0].Mode != historique.Manuel || h.Lignes[0].Issue != historique.Fait {
		t.Fatalf("historique : %+v %v", h.Lignes, err)
	}
	// La synchro suivante ne les ramene pas, et la vue les montre au spam.
	ev.synchro(t, a, cv.ID)
	if totalCarte(t, a, cv.ID) != 3 {
		t.Fatalf("carte apres la synchro suivante : %d messages", totalCarte(t, a, cv.ID))
	}
	ev.synchro(t, a, comptes.IDRebut(cv.ID))
	if e, err := a.RebutGmail(cv.ID); err != nil || e.Indesirables.Nombre != 3 || e.Indesirables.Taille != 700+4500 {
		t.Fatalf("spam vu par la vue : %+v %v", e, err)
	}
	// Un message deja parti par ailleurs (Gmail, un autre appareil) : compte
	// absent, il sort de la carte, rien n'est deplace.
	o.Modifier(func(o *imaptest.Outlook) {
		d := o.Dossier(tousGmail)
		for i, m := range d.Contenu {
			if m.UID == 15 {
				d.Contenu = append(d.Contenu[:i], d.Contenu[i+1:]...)
				break
			}
		}
	})
	avant := len(o.Ecritures())
	if r := a.MettreEnIndesirablesOutlook(cv.ID, []uint32{15}, 1); r.Code != "" || r.Deplaces != 0 || r.Absents != 1 {
		t.Fatalf("message deja parti : %+v", r)
	}
	if len(o.Ecritures()) != avant || totalCarte(t, a, cv.ID) != 2 {
		t.Fatalf("message deja parti : ecritures %q, %d messages", o.Ecritures()[avant:], totalCarte(t, a, cv.ID))
	}
}

// Sans dossier que Gmail designe comme son spam, ou si la boite a ete
// renumerotee depuis la synchro, rien ne part.
func TestGmailMiseEnSpamRefus(t *testing.T) {
	a, o, cv := appGmail(t)
	suivreGmail(t, a)
	o.Modifier(func(o *imaptest.Outlook) { o.Dossier("[Gmail]/Spam").Attributs = `\HasNoChildren` })
	if r := a.MettreEnIndesirablesOutlook(cv.ID, []uint32{12}, 1); r.Code != "indesirables_absent" || r.Deplaces != 0 {
		t.Fatalf("sans dossier \\Junk : %+v", r)
	}
	o.Modifier(func(o *imaptest.Outlook) {
		o.Dossier("[Gmail]/Spam").Attributs = `\HasNoChildren \Junk`
		o.Dossier(tousGmail).UIDValidity = 70
	})
	if r := a.MettreEnIndesirablesOutlook(cv.ID, []uint32{12}, 1); r.Code != "numerotation" || r.Deplaces != 0 {
		t.Fatalf("boite renumerotee : %+v", r)
	}
	if e := o.Ecritures(); len(e) != 0 || totalCarte(t, a, cv.ID) != 5 {
		t.Fatalf("ecritures : %q, %d messages", e, totalCarte(t, a, cv.ID))
	}
	// Une ecriture a la fois par compte.
	a.mu.Lock()
	a.corbeilles[cv.ID] = &ProgressionCorbeille{Compte: cv.ID}
	a.mu.Unlock()
	if r := a.MettreEnIndesirablesOutlook(cv.ID, []uint32{12}, 1); r.Code != "en_cours" {
		t.Fatalf("pendant une autre ecriture : %+v", r)
	}
	a.mu.Lock()
	delete(a.corbeilles, cv.ID)
	a.mu.Unlock()
}

// Expediteurs bloques d'une boite Gmail : apres chaque synchro, leurs messages
// arrives dans la boite de reception depuis le blocage partent au spam.
func TestGmailBlocages(t *testing.T) {
	a, o, cv := appGmail(t)
	ev := suivreGmail(t, a)
	jour := func(j int) time.Time { return time.Now().Add(time.Duration(j) * time.Hour) }
	// Apercu des expediteurs des messages choisis (jamais le compte lui-meme).
	ap, err := a.ApercuBlocageOutlook(cv.ID, []uint32{12, 13, 19})
	if err != nil || len(ap.Lignes) != 1 || ap.Lignes[0].Adresse != "lettre@y.example" || ap.Lignes[0].Deja {
		t.Fatalf("apercu de blocage : %+v %v", ap, err)
	}
	if n, err := a.BloquerExpediteursOutlook(cv.ID, []string{"Lettre@Y.example", "moi@gmail.example"}); err != nil || n != 1 {
		t.Fatalf("blocage : %d %v", n, err)
	}
	// Les messages deja la au moment du blocage ne bougent pas.
	ev.synchro(t, a, cv.ID)
	ev.calme(t, "messages anterieurs au blocage")
	if e := o.Ecritures(); len(e) != 0 {
		t.Fatalf("ecritures : %q", e)
	}
	// De nouveaux messages arrivent : deux de l'expediteur bloque dans la
	// boite de reception, un range ailleurs par un filtre, un d'un autre
	// expediteur.
	o.Modifier(func(o *imaptest.Outlook) {
		d := o.Dossier(tousGmail)
		d.Contenu = append(d.Contenu,
			imaptest.Message{UID: 21, GmMsgID: 9021, Taille: 300, Date: jour(1), Libelles: []string{`\Inbox`}, De: "Lettre <lettre@y.example>", A: "moi@gmail.example", Objet: "nouvelle un"},
			imaptest.Message{UID: 22, GmMsgID: 9022, Taille: 400, Date: jour(2), Libelles: []string{`\Inbox`, "Perso"}, De: "Lettre <LETTRE@y.example>", A: "moi@gmail.example", Objet: "nouvelle deux"},
			imaptest.Message{UID: 23, GmMsgID: 9023, Taille: 500, Date: jour(2), Libelles: []string{"Factures"}, De: "Lettre <lettre@y.example>", A: "moi@gmail.example", Objet: "rangee ailleurs"},
			imaptest.Message{UID: 24, GmMsgID: 9024, Taille: 600, Date: jour(2), Libelles: []string{`\Inbox`}, De: "Ami <ami@x.example>", A: "moi@gmail.example", Objet: "autre"},
		)
	})
	o.OublierCommandes()
	ev.synchro(t, a, cv.ID)
	res := ev.blocage(t)
	if res.Compte != cv.ID || res.Code != "" || res.Deplaces != 2 || res.Expediteurs != 1 || res.EnAttente != 0 || res.Refuses != 0 {
		t.Fatalf("blocages appliques : %+v", res)
	}
	if e := o.Ecritures(); len(e) != 1 || e[0] != `UID MOVE 21:22 "[Gmail]/Spam"` {
		t.Fatalf("ecritures : %q", e)
	}
	spam, tous := gmsDe(o.Dossier("[Gmail]/Spam")), gmsDe(o.Dossier(tousGmail))
	if !spam[9021] || !spam[9022] || spam[9023] || spam[9024] || spam[9002] || !tous[9023] || !tous[9024] || !tous[9002] || !tous[9003] {
		t.Fatalf("fausse boite : spam %v, tous les messages %v", spam, tous)
	}
	if totalCarte(t, a, cv.ID) != 7 {
		t.Fatalf("carte : %d messages", totalCarte(t, a, cv.ID))
	}
	fin := <-ev.ecrits
	if fin.Action != actionBlocage || fin.Resultat.Deplaces != 2 {
		t.Fatalf("fin annoncee : %+v", fin)
	}
	// Journal des blocages et historique (lance par la synchro).
	e, err := a.BlocagesOutlook(cv.ID)
	if err != nil || len(e.Bloques) != 1 || len(e.Journal) != 1 || e.Journal[0].Adresse != "lettre@y.example" || e.Journal[0].Nombre != 2 || e.EnAttente != 0 {
		t.Fatalf("etat des blocages : %+v %v", e, err)
	}
	h, err := a.Historique()
	if err != nil || len(h.Lignes) != 2 || h.Lignes[0].Action != historique.BlocageDeplace || h.Lignes[0].Mode != historique.Auto || h.Lignes[0].Nombre != 2 || h.Lignes[0].Qui != "lettre@y.example" || h.Lignes[1].Action != historique.Bloque {
		t.Fatalf("historique : %+v %v", h.Lignes, err)
	}
	// Un nouveau message avant la synchro suivante : elle l'envoie au spam
	// elle aussi (une boite Gmail n'a pas de synchro de rattrapage a sauter).
	o.Modifier(func(o *imaptest.Outlook) {
		d := o.Dossier(tousGmail)
		d.Contenu = append(d.Contenu, imaptest.Message{UID: 25, GmMsgID: 9025, Taille: 100, Date: jour(3), Libelles: []string{`\Inbox`}, De: "Lettre <lettre@y.example>", A: "moi@gmail.example", Objet: "nouvelle trois"})
	})
	ev.synchro(t, a, cv.ID)
	if res := ev.blocage(t); res.Deplaces != 1 || res.Code != "" {
		t.Fatalf("blocages a la synchro suivante : %+v", res)
	}
	<-ev.ecrits
	// Puis plus rien a deplacer : rien n'est annonce.
	ev.synchro(t, a, cv.ID)
	ev.calme(t, "rien de nouveau")
	// Au-dela du plafond, rien ne part sans confirmation.
	o.Modifier(func(o *imaptest.Outlook) {
		d := o.Dossier(tousGmail)
		for i := 0; i <= plafondBlocage; i++ {
			d.Contenu = append(d.Contenu, imaptest.Message{UID: uint32(100 + i), GmMsgID: uint64(9100 + i), Taille: 100, Date: jour(4), Libelles: []string{`\Inbox`}, De: "Lettre <lettre@y.example>", A: "moi@gmail.example", Objet: "en nombre"})
		}
	})
	ecrituresAvant := len(o.Ecritures())
	ev.synchro(t, a, cv.ID)
	if res := ev.blocage(t); res.EnAttente != plafondBlocage+1 || res.Deplaces != 0 || len(o.Ecritures()) != ecrituresAvant {
		t.Fatalf("au-dela du plafond : %+v, ecritures %q", res, o.Ecritures()[ecrituresAvant:])
	}
	if e, err := a.BlocagesOutlook(cv.ID); err != nil || e.EnAttente != plafondBlocage+1 || e.Plafond != plafondBlocage {
		t.Fatalf("en attente : %+v %v", e, err)
	}
	if res := a.AppliquerBlocagesOutlook(cv.ID); res.Deplaces != plafondBlocage+1 || res.Code != "" {
		t.Fatalf("apres confirmation : %+v", res)
	}
	<-ev.blocages
	<-ev.ecrits
	if spam := gmsDe(o.Dossier("[Gmail]/Spam")); !spam[9100] || !spam[uint64(9100+plafondBlocage)] {
		t.Fatalf("spam apres confirmation : %d messages", len(spam))
	}
	if h, err := a.Historique(); err != nil || h.Lignes[0].Action != historique.BlocageDeplace || h.Lignes[0].Mode != historique.Manuel || h.Lignes[0].Nombre != plafondBlocage+1 {
		t.Fatalf("historique apres confirmation : %+v %v", h.Lignes[0], err)
	}
	// Debloque : ses messages suivants restent en place.
	if err := a.DebloquerExpediteurOutlook(cv.ID, "lettre@y.example"); err != nil {
		t.Fatal(err)
	}
	o.Modifier(func(o *imaptest.Outlook) {
		d := o.Dossier(tousGmail)
		d.Contenu = append(d.Contenu, imaptest.Message{UID: 28, GmMsgID: 9028, Taille: 100, Date: jour(5), Libelles: []string{`\Inbox`}, De: "Lettre <lettre@y.example>", A: "moi@gmail.example", Objet: "six"})
	})
	ecrituresAvant = len(o.Ecritures())
	ev.synchro(t, a, cv.ID)
	ev.calme(t, "expediteur debloque")
	if len(o.Ecritures()) != ecrituresAvant {
		t.Fatalf("ecritures apres deblocage : %q", o.Ecritures()[ecrituresAvant:])
	}
}

// Vider le spam et la corbeille d'un compte Gmail : depuis sa vue, suppression
// definitive de ce que la derniere synchro y a vu, au nombre confirme.
func TestGmailRebutVidages(t *testing.T) {
	a, o, cv, vue := appGmailRebut(t)
	ev := suivreGmail(t, a)
	// L'apercu avant de confirmer : nombre, taille, principaux expediteurs.
	ac, err := a.ApercuVidageCorbeilleOutlook(vue)
	if err != nil || ac.Nombre != 2 || ac.Taille != 4000 || len(ac.Expediteurs) != 2 {
		t.Fatalf("apercu de la corbeille : %+v %v", ac, err)
	}
	as, err := a.ApercuVidageIndesirablesOutlook(vue)
	if err != nil || as.Nombre != 3 || as.Taille != 5200 || len(as.Expediteurs) != 2 || as.Expediteurs[0].Adresse != "pub@w.example" || as.Expediteurs[0].Messages != 2 {
		t.Fatalf("apercu du spam : %+v %v", as, err)
	}
	// Un spam arrive depuis la synchro : il n'a pas ete montre, il reste.
	o.Modifier(func(o *imaptest.Outlook) {
		d := o.Dossier("[Gmail]/Spam")
		d.Contenu = append(d.Contenu, imaptest.Message{UID: 14, GmMsgID: 9103, Taille: 100, Date: d.Contenu[0].Date, De: "Nouveau <nouveau@v.example>", Objet: "arrive depuis"})
	})
	o.OublierCommandes()
	r := a.ViderIndesirablesOutlook(vue, 3)
	if r.Code != "" || r.Deplaces != 3 || r.Taille != 5200 || r.Refuses+r.Ambigus != 0 {
		t.Fatalf("vidage du spam : %+v", r)
	}
	// Drapeau \Deleted puis UID EXPUNGE, sur les seuls messages confirmes, dans
	// le seul dossier que le serveur designe par \Junk.
	e := o.Ecritures()
	if len(e) != 2 || !strings.HasPrefix(e[0], "UID STORE 11:13 +FLAGS") || !strings.Contains(e[0], `\Deleted`) || e[1] != "UID EXPUNGE 11:13" {
		t.Fatalf("ecritures : %q", e)
	}
	cmds := strings.Join(o.Commandes(), "|")
	if !strings.Contains(cmds, `SELECT "[Gmail]/Spam"`) || strings.Contains(cmds, `SELECT "[Gmail]/Corbeille"`) || strings.Contains(cmds, "Tous les messages") || strings.Contains(cmds, "INBOX") || strings.Contains(cmds, "MOVE") || strings.Contains(cmds, "AUTHENTICATE") || !strings.Contains(cmds, "LOGIN") {
		t.Fatalf("commandes : %q", cmds)
	}
	if spam := gmsDe(o.Dossier("[Gmail]/Spam")); len(spam) != 1 || !spam[9103] {
		t.Fatalf("spam de la fausse boite : %v", spam)
	}
	if len(o.Dossier("[Gmail]/Corbeille").Contenu) != 2 || len(o.Dossier(tousGmail).Contenu) != 5 {
		t.Fatal("le vidage du spam a touche la corbeille ou « Tous les messages »")
	}
	fin := <-ev.ecrits
	if fin.Compte != vue || fin.Action != actionVidageIndesirables || fin.Resultat.Deplaces != 3 {
		t.Fatalf("fin annoncee : %+v", fin)
	}
	// La synchro de rattrapage de la vue : le spam arrive depuis s'y montre.
	select {
	case x := <-ev.fins:
		if x.Compte != vue || x.Code != "" {
			t.Fatalf("synchro de rattrapage : %+v", x)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("pas de synchro de rattrapage de la vue")
	}
	for limite := time.Now().Add(5 * time.Second); a.SynchroEnCours(vue); time.Sleep(time.Millisecond) {
		if time.Now().After(limite) {
			t.Fatal("la synchro de rattrapage reste en cours")
		}
	}
	if e, err := a.RebutGmail(cv.ID); err != nil || e.Indesirables.Nombre != 1 || e.Corbeille.Nombre != 2 {
		t.Fatalf("vue apres le vidage du spam : %+v %v", e, err)
	}
	// La corbeille.
	o.OublierCommandes()
	avant := len(o.Ecritures())
	r = a.ViderCorbeilleOutlook(vue, 2)
	if r.Code != "" || r.Deplaces != 2 || r.Taille != 4000 {
		t.Fatalf("vidage de la corbeille : %+v", r)
	}
	if e := o.Ecritures()[avant:]; len(e) != 2 || !strings.HasPrefix(e[0], "UID STORE 4:5 +FLAGS") || e[1] != "UID EXPUNGE 4:5" {
		t.Fatalf("ecritures : %q", e)
	}
	if cmds := strings.Join(o.Commandes(), "|"); !strings.Contains(cmds, `SELECT "[Gmail]/Corbeille"`) || strings.Contains(cmds, `SELECT "[Gmail]/Spam"`) || strings.Contains(cmds, "Tous les messages") {
		t.Fatalf("commandes : %q", cmds)
	}
	if len(o.Dossier("[Gmail]/Corbeille").Contenu) != 0 || len(o.Dossier("[Gmail]/Spam").Contenu) != 1 || len(o.Dossier(tousGmail).Contenu) != 5 {
		t.Fatal("fausse boite apres le vidage de la corbeille")
	}
	if fin := <-ev.ecrits; fin.Compte != vue || fin.Action != actionVidage || !fin.Vidage {
		t.Fatalf("fin annoncee : %+v", fin)
	}
	<-ev.fins
	// La carte du compte n'a pas bouge.
	if totalCarte(t, a, cv.ID) != 5 {
		t.Fatalf("carte du compte : %d messages", totalCarte(t, a, cv.ID))
	}
	// Historique : les deux vidages, notes au compte.
	h, err := a.Historique()
	if err != nil || len(h.Lignes) != 2 || h.Lignes[0].Action != historique.VidageCorbeille || h.Lignes[1].Action != historique.VidageIndesirables ||
		h.Lignes[0].Compte != cv.ID || h.Lignes[1].Compte != cv.ID || h.Lignes[1].Nombre != 3 || h.Lignes[0].Nombre != 2 || len(h.Comptes) != 1 {
		t.Fatalf("historique : %+v %v", h.Lignes, err)
	}
}

// Un dossier qui n'est plus celui que le serveur designe n'est pas vide, et
// rien ne se supprime si la boite a ete renumerotee.
func TestGmailRebutVidagesRefus(t *testing.T) {
	a, o, _, vue := appGmailRebut(t)
	suivreGmail(t, a)
	// Le serveur ne designe plus ce dossier comme son spam.
	o.Modifier(func(o *imaptest.Outlook) { o.Dossier("[Gmail]/Spam").Attributs = `\HasNoChildren` })
	if r := a.ViderIndesirablesOutlook(vue, 3); r.Deplaces != 0 || r.Code == "" {
		t.Fatalf("spam non designe : %+v", r)
	}
	o.Modifier(func(o *imaptest.Outlook) {
		o.Dossier("[Gmail]/Spam").Attributs = `\HasNoChildren \Junk`
		o.Dossier("[Gmail]/Corbeille").UIDValidity = 90
	})
	if r := a.ViderCorbeilleOutlook(vue, 2); r.Code != "numerotation" || r.Deplaces != 0 {
		t.Fatalf("corbeille renumerotee : %+v", r)
	}
	// Sans UIDPLUS, pas de suppression ciblee : rien ne part.
	o.Modifier(func(o *imaptest.Outlook) {
		o.Dossier("[Gmail]/Corbeille").UIDValidity = 9
		o.Capacites = "MOVE ID"
	})
	if r := a.ViderCorbeilleOutlook(vue, 2); r.Code == "" || r.Deplaces != 0 {
		t.Fatalf("sans UIDPLUS : %+v", r)
	}
	if e := o.Ecritures(); len(e) != 0 {
		t.Fatalf("ecritures : %q", e)
	}
	if len(o.Dossier("[Gmail]/Spam").Contenu) != 3 || len(o.Dossier("[Gmail]/Corbeille").Contenu) != 2 {
		t.Fatal("des messages ont ete supprimes")
	}
}

// Apres une ecriture dans le compte Gmail (corbeille du Purgatoire, mise en
// spam), sa vue « spam et corbeille » est relue : les messages partis s'y
// montrent sans attendre la synchro suivante du compte.
func TestGmailRebutReluApresUneEcriture(t *testing.T) {
	// La premiere synchro du compte (appGmail) n'est pas suivie de celle de
	// la vue : seules les ecritures qui suivent la font relire.
	a, o, cv := appGmail(t)
	avecSuiteRebut(t)
	ev := suivreGmail(t, a)
	vue := comptes.IDRebut(cv.ID)
	finDeLaVue := func(quand string) {
		t.Helper()
		select {
		case x := <-ev.fins:
			if x.Compte != vue || x.Code != "" {
				t.Fatalf("%s : %+v", quand, x)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("%s : la vue n'est pas relue", quand)
		}
		for limite := time.Now().Add(5 * time.Second); a.SynchroEnCours(vue); time.Sleep(time.Millisecond) {
			if time.Now().After(limite) {
				t.Fatal("la synchro de la vue reste en cours")
			}
		}
	}
	if lot, err := a.EnvoyerPurgatoire(cv.ID, []uint32{11}); err != nil || lot.Nombre != 1 {
		t.Fatalf("purgatoire : %+v %v", lot, err)
	}
	if r := a.MettreALaCorbeille(cv.ID, 1); r.Code != "" || r.Deplaces != 1 {
		t.Fatalf("corbeille : %+v", r)
	}
	finDeLaVue("apres la corbeille")
	if e, err := a.RebutGmail(cv.ID); err != nil || e.Corbeille.Nombre != 1 || e.Indesirables.Nombre != 1 {
		t.Fatalf("vue apres la corbeille : %+v %v", e, err)
	}
	if r := a.MettreEnIndesirablesOutlook(cv.ID, []uint32{12}, 1); r.Code != "" || r.Deplaces != 1 {
		t.Fatalf("mise en spam : %+v", r)
	}
	finDeLaVue("apres la mise en spam")
	if e, err := a.RebutGmail(cv.ID); err != nil || e.Corbeille.Nombre != 1 || e.Indesirables.Nombre != 2 {
		t.Fatalf("vue apres la mise en spam : %+v %v", e, err)
	}
	// Une ecriture qui ne deplace rien ne relit rien.
	if r := a.MettreEnIndesirablesOutlook(cv.ID, []uint32{13}, 2); r.Code != "ecart" {
		t.Fatalf("ecart : %+v", r)
	}
	time.Sleep(80 * time.Millisecond)
	select {
	case x := <-ev.fins:
		t.Fatalf("synchro lancee apres un ecart : %+v", x)
	default:
	}
	_ = o
}

// Une ecriture dans le compte Gmail arrete d'abord sa synchro : les deux ne
// touchent pas au cache en meme temps.
func TestGmailMiseEnSpamArreteLaSynchro(t *testing.T) {
	a, o, cv := appGmail(t)
	ev := suivreGmail(t, a)
	o.Modifier(func(o *imaptest.Outlook) {
		d := o.Dossier(tousGmail)
		for i := 0; i < 6; i++ {
			d.Contenu = append(d.Contenu, imaptest.Message{UID: uint32(40 + i), GmMsgID: uint64(9040 + i), Taille: 100, Date: d.Contenu[0].Date, Libelles: []string{`\Inbox`}, De: "Ami <ami@x.example>", A: "moi@gmail.example", Objet: "en plus"})
		}
		o.Lenteur = 700 * time.Millisecond
	})
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	if !a.SynchroEnCours(cv.ID) {
		t.Fatal("la synchro n'est pas en cours")
	}
	r := a.MettreEnIndesirablesOutlook(cv.ID, []uint32{12}, 1)
	if a.SynchroEnCours(cv.ID) {
		t.Fatal("la synchro du compte tournait encore pendant l'ecriture")
	}
	if r.Code != "" || r.Deplaces != 1 {
		t.Fatalf("mise en spam : %+v", r)
	}
	// La synchro arretee l'a annonce avant que l'ecriture ne commence.
	select {
	case x := <-ev.fins:
		if x.Compte != cv.ID {
			t.Fatalf("fin de synchro : %+v", x)
		}
	default:
		t.Fatal("la synchro arretee n'a rien annonce")
	}
}
