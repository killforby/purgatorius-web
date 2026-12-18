package synchro

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/louis49/purgatorius/internal/imap/imaptest"
)

// Lecture de messages entiers choisis dans plusieurs dossiers : lecture
// seule, une session, chaque message verifie avant d'etre lu, et remis un a
// un.
func TestLireBruts(t *testing.T) {
	c, o := cacheTest(t), outlookTest()
	// Un message au courrier indesirable, et un message au contenu binaire
	// servi tel quel.
	binaire := "From: Banque <alerte@faux.example>\r\nSubject: Votre compte\r\n\r\nCliquez \xff\xfe\x00 ici\r\n"
	o.Dossier("Junk").Contenu = []imaptest.Message{{UID: 6, Taille: 600, Date: time.Date(2024, 3, 6, 10, 0, 0, 0, time.UTC), De: "loterie@v.example", Objet: "gagne"}}
	o.Dossier("Archive").Corps = map[uint32]imaptest.CorpsOutlook{1: {Structure: `("text" "plain" NIL NIL NIL "8bit" 10 1 NIL NIL NIL)`, Parties: map[string]string{"": binaire, "1": "x"}}}
	if _, _, err := lancerDossiers(t, c, o, OptionsDossiers{}); err != nil {
		t.Fatal(err)
	}
	o.OublierCommandes()
	sessions := o.Sessions()
	deux, cinq, neuf, un := uidsDossier(t, c, "Inbox", "deux")[0], uidsDossier(t, c, "Inbox", "cinq")[0], uidsDossier(t, c, "Inbox", "neuf")[0], uidsDossier(t, c, "Inbox", "un")[0]
	acte, jete, spam := uidsDossier(t, c, "Archive", "acte")[0], uidsDossier(t, c, "Deleted", "jete")[0], uidsDossier(t, c, "Junk", "gagne")[0]
	const max = 1 << 20
	ctx := context.Background()
	lire := func(opt OptionsDossiers, uids ...uint32) (map[uint32]MessageBrut, []uint32) {
		t.Helper()
		recus, ordre := map[uint32]MessageBrut{}, []uint32{}
		err := LireBruts(ctx, c, opt, uids, max, func(m MessageBrut) error {
			if _, deja := recus[m.UID]; deja {
				t.Errorf("message %d remis deux fois", m.UID)
			}
			recus[m.UID] = m
			ordre = append(ordre, m.UID)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return recus, ordre
	}

	lecture := optEcriture(t, o)
	lecture.LectureSeule = true // une lecture : permise meme a une boite en lecture seule
	recus, ordre := lire(lecture, deux, acte, spam, 4000000, deux, 4000000)
	if len(recus) != 4 || len(ordre) != 4 || ordre[0] != 4000000 {
		t.Fatalf("messages remis : %v", ordre)
	}
	if m := recus[4000000]; m.Raison != BrutAbsent || m.Brut != nil {
		t.Errorf("numero inconnu du cache : %+v", m)
	}
	if m := recus[deux]; m.Raison != "" || m.Indesirable || !strings.HasPrefix(string(m.Brut), "From: promo@y.example\r\n") || !strings.Contains(string(m.Brut), "\r\nSubject: deux\r\n") || !strings.Contains(string(m.Brut), "\r\n\r\nBonjour,") {
		t.Errorf("message de la boite de reception : %q (%s)", m.Brut, m.Raison)
	}
	if m := recus[acte]; string(m.Brut) != binaire {
		t.Errorf("le message n'arrive pas tel quel : %q", m.Brut)
	}
	if m := recus[spam]; !m.Indesirable || !strings.Contains(string(m.Brut), "Subject: gagne") {
		t.Errorf("message du courrier indesirable : %+v", m)
	}
	if o.Sessions() != sessions+1 {
		t.Fatalf("%d sessions, attendu une", o.Sessions()-sessions)
	}
	o.VerifierLectureSeule(t)
	cmds := strings.Join(o.Commandes(), "|")
	for _, attendu := range []string{`EXAMINE "Archive"`, `EXAMINE "Inbox"`, `EXAMINE "Junk"`, "(UID RFC822.SIZE INTERNALDATE)", "(UID BODY.PEEK[]<0.1048577>)"} {
		if !strings.Contains(cmds, attendu) {
			t.Fatalf("%s absent : %q", attendu, cmds)
		}
	}
	if strings.Contains(cmds, "BODY[") || strings.Contains(cmds, "SELECT") || strings.Count(cmds, "BODY.PEEK[]") != 3 {
		t.Fatalf("lecture qui marquerait le message, dossier ouvert en ecriture, ou lecture en trop : %q", cmds)
	}
	// Chaque message est verifie avant d'etre lu.
	if i, j := strings.Index(cmds, "INTERNALDATE)"), strings.Index(cmds, "BODY.PEEK[]"); i < 0 || j < i {
		t.Fatalf("message lu avant d'etre verifie : %q", cmds)
	}

	// Aucun message connu : pas de session.
	if recus, _ = lire(lecture, 4000000, 4000001); len(recus) != 2 || o.Sessions() != sessions+1 {
		t.Fatalf("aucun message connu : %v, %d sessions", recus, o.Sessions()-sessions)
	}

	// Dossier renumerote, dossier disparu, message parti, message remplace
	// par un autre du meme numero, message que le serveur refuse de donner,
	// message devenu trop gros (annonce, puis non annonce).
	gros := strings.Repeat("x", max+10)
	juste := "Subject: juste\r\n\r\n" + strings.Repeat("y", max-18)
	if len(juste) != max {
		t.Fatalf("message de test : %d octets", len(juste))
	}
	o.Modifier(func(o *imaptest.Outlook) {
		// Un message de la taille acceptee exactement : il passe.
		o.Dossier("Junk").Corps = map[uint32]imaptest.CorpsOutlook{6: {Structure: `("text" "plain" NIL NIL NIL "8bit" 10 1 NIL NIL NIL)`, Parties: map[string]string{"": juste}}}
		o.Dossier("Archive").UIDValidity = 99
		d := o.Dossier("Inbox")
		d.Illisibles = map[uint32]bool{9: true}
		d.Corps = map[uint32]imaptest.CorpsOutlook{3: {Structure: `("text" "plain" NIL NIL NIL "8bit" 10 1 NIL NIL NIL)`, Parties: map[string]string{"": gros}}}
		for i := range d.Contenu {
			switch d.Contenu[i].UID {
			case 5:
				d.Contenu[i].Date = d.Contenu[i].Date.Add(time.Hour)
			case 2:
				d.Contenu[i].Taille = max + 1
			}
		}
		for i, m := range d.Contenu {
			if m.UID == 1 {
				d.Contenu = append(d.Contenu[:i:i], d.Contenu[i+1:]...)
				break
			}
		}
		for i, x := range o.Dossiers {
			if x.Nom == "Deleted" {
				o.Dossiers = append(o.Dossiers[:i:i], o.Dossiers[i+1:]...)
				break
			}
		}
	})
	o.OublierCommandes()
	trois := uidsDossier(t, c, "Inbox", "trois")[0]
	recus, _ = lire(optEcriture(t, o), acte, jete, un, cinq, neuf, deux, trois, spam)
	attendu := map[uint32]string{acte: BrutAbsent, jete: BrutAbsent, un: BrutAbsent, cinq: BrutDifferent, neuf: BrutIllisible, deux: BrutTropGros, trois: BrutTropGros, spam: ""}
	for uid, raison := range attendu {
		if m := recus[uid]; m.Raison != raison || (raison == "") != (m.Brut != nil) {
			t.Errorf("message %d : raison %q (attendu %q), %d octets", uid, m.Raison, raison, len(m.Brut))
		}
	}
	if len(recus) != len(attendu) {
		t.Errorf("%d messages remis, attendu %d", len(recus), len(attendu))
	}
	if string(recus[spam].Brut) != juste {
		t.Errorf("message de la taille acceptee : %d octets rendus", len(recus[spam].Brut))
	}
	o.VerifierLectureSeule(t)
	// Ne sont demandes au serveur que les messages qui ont passe la
	// verification : 9 (refuse), 3 (trop gros a la lecture) et le message du
	// courrier indesirable.
	cmds = strings.Join(o.Commandes(), "|")
	if n := strings.Count(cmds, "BODY.PEEK[]"); n != 3 || strings.Contains(cmds, "UID FETCH 5 (UID BODY.PEEK") || strings.Contains(cmds, "UID FETCH 2 (UID BODY.PEEK") {
		t.Fatalf("%d lectures de message : %q", n, cmds)
	}
	// Le serveur n'a jamais a envoyer plus que la taille acceptee et un octet.
	for _, m := range recus {
		if len(m.Brut) > max {
			t.Errorf("message %d : %d octets rendus", m.UID, len(m.Brut))
		}
	}
}

// La lecture s'arrete quand celui qui recoit les messages le demande, et sur
// une annulation ; rien n'est lu apres.
func TestLireBrutsArret(t *testing.T) {
	c, o := cacheTest(t), outlookTest()
	if _, _, err := lancerDossiers(t, c, o, OptionsDossiers{}); err != nil {
		t.Fatal(err)
	}
	uids := uidsDossier(t, c, "Inbox", "un", "deux", "trois", "cinq")
	o.OublierCommandes()
	stop := errors.New("stop")
	n := 0
	err := LireBruts(context.Background(), c, optEcriture(t, o), uids, 1<<20, func(m MessageBrut) error {
		n++
		if n == 2 {
			return stop
		}
		return nil
	})
	if !errors.Is(err, stop) || n != 2 {
		t.Fatalf("arret demande : %v apres %d messages", err, n)
	}
	if lus := strings.Count(strings.Join(o.Commandes(), "|"), "BODY.PEEK[]"); lus != 2 {
		t.Fatalf("%d messages lus apres l'arret", lus)
	}
	// Annulation en cours de route.
	ctx, annuler := context.WithCancel(context.Background())
	n = 0
	err = LireBruts(ctx, c, optEcriture(t, o), uids, 1<<20, func(m MessageBrut) error {
		n++
		annuler()
		return nil
	})
	if !errors.Is(err, context.Canceled) || n != 1 {
		t.Fatalf("annulation : %v apres %d messages", err, n)
	}
	// Taille hors bornes : rien n'est lu.
	if err := LireBruts(context.Background(), c, optEcriture(t, o), uids[:1], 0, func(m MessageBrut) error {
		t.Errorf("message remis avec une taille maximale nulle : %+v", m)
		return nil
	}); err == nil {
		t.Fatal("taille maximale nulle acceptee")
	}
	// Sans moyen d'ouvrir la session : erreur, rien n'est remis comme lu.
	if err := LireBruts(context.Background(), c, OptionsDossiers{}, uids[:1], 1<<20, func(m MessageBrut) error { return nil }); err == nil {
		t.Fatal("lecture sans jeton ni mot de passe")
	}
}
