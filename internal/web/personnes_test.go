package web

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	provisoireTest = "provisoire-1234"
	choisiTest     = "Mon choix  d'été 9"
)

func (b *banc) poster(chemin, corps, cookie string) *httptest.ResponseRecorder {
	b.t.Helper()
	return b.faire(demande{methode: "POST", chemin: chemin, corps: corps, entetes: dePage(), cookie: cookie})
}

func enJSON(v any) string {
	brut, _ := json.Marshal(v)
	return string(brut)
}

// creer : l'administrateur (cookie admin) cree une personne.
func (b *banc) creer(admin, identifiant, motDePasse string) vueUtilisateur {
	b.t.Helper()
	w := b.poster("/api/utilisateurs/creer", enJSON(map[string]string{"identifiant": identifiant, "motDePasse": motDePasse}), admin)
	var rep struct {
		Utilisateur vueUtilisateur `json:"utilisateur"`
	}
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &rep) != nil || !IDValide(rep.Utilisateur.ID) {
		b.t.Fatalf("creation de %s : %d %s", identifiant, w.Code, w.Body)
	}
	return rep.Utilisateur
}

// entrer : une connexion ; rend le cookie de session ("" : pas de session).
func (b *banc) entrer(identifiant, motDePasse, nouveau string) (*httptest.ResponseRecorder, string) {
	b.t.Helper()
	w := b.poster("/api/connexion", enJSON(map[string]string{"utilisateur": identifiant, "motDePasse": motDePasse, "nouveau": nouveau}), "")
	for _, c := range w.Result().Cookies() {
		if c.Name == nomCookie && c.MaxAge > 0 {
			return w, c.Value
		}
	}
	return w, ""
}

// installer : cree une personne et lui fait choisir son mot de passe ; rend
// sa fiche et son cookie.
func (b *banc) installer(admin, identifiant string) (vueUtilisateur, string) {
	b.t.Helper()
	u := b.creer(admin, identifiant, provisoireTest)
	w, cookie := b.entrer(identifiant, provisoireTest, choisiTest)
	if w.Code != http.StatusOK || cookie == "" {
		b.t.Fatalf("premiere connexion de %s : %d %s", identifiant, w.Code, w.Body)
	}
	return u, cookie
}

func (b *banc) liste(admin string) []vueUtilisateur {
	b.t.Helper()
	w := b.faire(demande{chemin: "/api/utilisateurs", cookie: admin})
	var rep struct {
		Admin        string           `json:"admin"`
		Max          int              `json:"max"`
		Utilisateurs []vueUtilisateur `json:"utilisateurs"`
	}
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &rep) != nil || rep.Admin != utilisateurTest || rep.Max != UtilisateursMax {
		b.t.Fatalf("liste : %d %s", w.Code, w.Body)
	}
	return rep.Utilisateurs
}

func TestCreationDUnePersonne(t *testing.T) {
	b := nouveauBanc(t)
	admin := b.connecter()
	if l := b.liste(admin); len(l) != 0 {
		t.Fatalf("registre non vide : %v", l)
	}
	u := b.creer(admin, "marie", provisoireTest)
	if u.Identifiant != "marie" || !u.Actif || !u.Provisoire || u.Suppression || u.Cree != b.maintenant().Unix() || u.Connexion != 0 {
		t.Errorf("fiche : %+v", u)
	}
	// Refus, sans rien creer.
	for nom, c := range map[string]struct{ identifiant, motDePasse, code string }{
		"deja pris":              {"marie", provisoireTest, "pris"},
		"deja pris, majuscules":  {"MARIE", provisoireTest, "pris"},
		"celui de l'admin":       {utilisateurTest, provisoireTest, "pris"},
		"celui de l'admin, maj.": {strings.ToUpper(utilisateurTest), provisoireTest, "pris"},
		"vide":                   {"", provisoireTest, "identifiant"},
		"espace":                 {"jean paul", provisoireTest, "identifiant"},
		"accent":                 {"rené", provisoireTest, "identifiant"},
		"chemin":                 {"../admin", provisoireTest, "identifiant"},
		"barre":                  {"a/b", provisoireTest, "identifiant"},
		"point en tete":          {".cache", provisoireTest, "identifiant"},
		"trop long":              {strings.Repeat("a", 65), provisoireTest, "identifiant"},
		"saut de ligne":          {"marie\n", provisoireTest, "identifiant"},
		"mot de passe court":     {"paul", "1234567", "court"},
		"mot de passe vide":      {"paul", "", "court"},
		"mot de passe 7 accents": {"paul", "ééééééé", "court"},
	} {
		w := b.poster("/api/utilisateurs/creer", enJSON(map[string]string{"identifiant": c.identifiant, "motDePasse": c.motDePasse}), admin)
		if w.Code != http.StatusBadRequest || codeDe(t, w).Code != c.code {
			t.Errorf("%s : %d %s, attendu %s", nom, w.Code, w.Body, c.code)
		}
	}
	if l := b.liste(admin); len(l) != 1 || l[0].ID != u.ID {
		t.Errorf("liste apres les refus : %+v", l)
	}
	// Formes acceptees.
	for _, identifiant := range []string{"p", "Paul.Durand", "paul_d-2", "paul@exemple.fr", strings.Repeat("b", 64)} {
		b.creer(admin, identifiant, provisoireTest)
	}
	// Le fichier : lisible par son seul proprietaire, sans aucun mot de passe.
	chemin := filepath.Join(b.dossier, fichierUtilisateurs)
	brut, err := os.ReadFile(chemin)
	if err != nil || strings.Contains(string(brut), provisoireTest) {
		t.Errorf("registre : mot de passe en clair (%v)", err)
	}
	if info, _ := os.Stat(chemin); info.Mode().Perm() != 0o600 {
		t.Errorf("droits du registre : %v", info.Mode().Perm())
	}
	// Deux personnes au meme mot de passe n'ont pas la meme empreinte.
	var lu struct {
		Utilisateurs []utilisateur `json:"utilisateurs"`
	}
	_ = json.Unmarshal(brut, &lu)
	if len(lu.Utilisateurs) != 6 || lu.Utilisateurs[0].Hache == lu.Utilisateurs[1].Hache || lu.Utilisateurs[0].Sel == lu.Utilisateurs[1].Sel || lu.Utilisateurs[0].Iterations != iterationsMotDePasse {
		t.Errorf("empreintes : %+v", lu.Utilisateurs)
	}
	// La fiche rendue a l'administrateur ne porte ni sel ni empreinte.
	if liste := b.faire(demande{chemin: "/api/utilisateurs", cookie: admin}).Body.String(); strings.Contains(liste, lu.Utilisateurs[0].Hache) || strings.Contains(liste, "hache") || strings.Contains(liste, "sel") {
		t.Errorf("la liste montre les empreintes : %s", liste)
	}
	// Nombre maximal.
	for i := 6; i < UtilisateursMax; i++ {
		b.creer(admin, "plus"+string(rune('a'+i)), provisoireTest)
	}
	if w := b.poster("/api/utilisateurs/creer", enJSON(map[string]string{"identifiant": "detrop", "motDePasse": provisoireTest}), admin); w.Code != http.StatusBadRequest || codeDe(t, w).Code != "plein" {
		t.Errorf("personne de trop : %d %s", w.Code, w.Body)
	}
	if l := b.liste(admin); len(l) != UtilisateursMax || l[0].Identifiant != "marie" {
		t.Errorf("liste : %d personnes", len(l))
	}
}

func TestPremiereConnexion(t *testing.T) {
	b := nouveauBanc(t)
	admin := b.connecter()
	u := b.creer(admin, "marie", provisoireTest)
	// Bon mot de passe provisoire : pas de session, la page doit en demander
	// un autre.
	w, cookie := b.entrer("marie", provisoireTest, "")
	if w.Code != http.StatusConflict || codeDe(t, w).Code != "changer" || cookie != "" || len(w.Result().Cookies()) != 0 {
		t.Fatalf("mot de passe provisoire : %d %s", w.Code, w.Body)
	}
	for nom, c := range map[string]struct{ nouveau, code string }{
		"trop court":           {"1234567", "court"},
		"le provisoire encore": {provisoireTest, "identique"},
	} {
		w, cookie := b.entrer("marie", provisoireTest, c.nouveau)
		if w.Code != http.StatusBadRequest || codeDe(t, w).Code != c.code || cookie != "" {
			t.Errorf("%s : %d %s", nom, w.Code, w.Body)
		}
	}
	// Mauvais mot de passe provisoire : refus ordinaire, meme avec un nouveau.
	if w, cookie := b.entrer("marie", "pas-le-bon-du-tout", choisiTest); w.Code != http.StatusUnauthorized || cookie != "" {
		t.Errorf("mauvais provisoire : %d %s", w.Code, w.Body)
	}
	if x, _ := b.s.registre.parID(u.ID); !x.Provisoire || !x.correspond(provisoireTest) {
		t.Fatal("mot de passe change par une demande refusee")
	}
	b.avancer(time.Minute)
	w, cookie = b.entrer("marie", provisoireTest, choisiTest)
	if w.Code != http.StatusOK || cookie == "" {
		t.Fatalf("choix du mot de passe : %d %s", w.Code, w.Body)
	}
	if w := b.faire(demande{chemin: "/api/session", cookie: cookie}); strings.TrimSpace(w.Body.String()) != `{"ouverte":true,"identifiant":"marie"}` {
		t.Errorf("/api/session : %s", w.Body)
	}
	if l := b.liste(admin); l[0].Provisoire || l[0].Connexion != b.maintenant().Unix() {
		t.Errorf("fiche apres la premiere connexion : %+v", l[0])
	}
	// Le provisoire ne vaut plus rien ; le choisi ouvre une session, sans
	// qu'on redemande d'en changer, et un « nouveau » est alors ignore.
	if w, cookie := b.entrer("marie", provisoireTest, ""); w.Code != http.StatusUnauthorized || cookie != "" {
		t.Errorf("provisoire apres le choix : %d", w.Code)
	}
	if w, cookie := b.entrer("marie", choisiTest, "encore-un-autre"); w.Code != http.StatusOK || cookie == "" {
		t.Errorf("connexion ordinaire : %d %s", w.Code, w.Body)
	}
	if x, _ := b.s.registre.parID(u.ID); !x.correspond(choisiTest) {
		t.Error("« nouveau » applique hors d'un mot de passe provisoire")
	}
	// L'administrateur n'a jamais de mot de passe provisoire.
	if w, cookie := b.entrer(utilisateurTest, motDePasseTest, "autre-chose-12"); w.Code != http.StatusOK || cookie == "" {
		t.Errorf("administrateur : %d", w.Code)
	}
	if _, cookie := b.entrer(utilisateurTest, "autre-chose-12", ""); cookie != "" {
		t.Error("mot de passe de l'administrateur change par la page de connexion")
	}
	// Identifiant a la lettre pres ; personne inconnue : meme reponse qu'un
	// mauvais mot de passe.
	inconnu, _ := b.entrer("personne", choisiTest, "")
	mauvais, _ := b.entrer("marie", "mauvais-mot-de-passe", "")
	casse, _ := b.entrer("Marie", choisiTest, "")
	if inconnu.Code != http.StatusUnauthorized || inconnu.Body.String() != mauvais.Body.String() || casse.Code != http.StatusUnauthorized {
		t.Errorf("reponses distinctes : %d %s / %d %s / %d", inconnu.Code, inconnu.Body, mauvais.Code, mauvais.Body, casse.Code)
	}
}

func TestChacunSonMoteur(t *testing.T) {
	b := nouveauBanc(t)
	admin := b.connecter()
	marie, cMarie := b.installer(admin, "marie")
	paul, cPaul := b.installer(admin, "paul")
	// Chaque appel va au moteur de celui qui le fait.
	for cookie, veut := range map[string]string{admin: IDAdmin, cMarie: marie.ID, cPaul: paul.ID} {
		if w := b.appeler(cookie, "Qui", "[]"); w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"resultat":"`+veut+`"}` {
			t.Errorf("appel de %s : %d %s", veut, w.Code, w.Body)
		}
	}
	avant := len(b.moteur.vus())
	_ = b.appeler(cMarie, "Effacer", `["boite"]`)
	_ = b.appeler(cMarie, "Ajouter", `[1,2]`)
	if vus := b.moteurs.de(marie.ID).vus(); len(vus) != 3 || len(b.moteur.vus()) != avant || len(b.moteurs.de(paul.ID).vus()) != 1 {
		t.Errorf("appels de marie : %v ; admin %d -> %d", vus, avant, len(b.moteur.vus()))
	}
	// Rien dans la demande ne permet de viser le moteur d'un autre.
	for _, corps := range []string{
		`{"methode":"Qui","args":[],"utilisateur":"` + paul.ID + `"}`,
		`{"methode":"Qui","args":[],"id":"` + IDAdmin + `","qui":"` + IDAdmin + `"}`,
	} {
		w := b.faire(demande{methode: "POST", chemin: "/api/appel?utilisateur=" + IDAdmin, corps: corps, entetes: dePage(), cookie: cMarie})
		if strings.TrimSpace(w.Body.String()) != `{"resultat":"`+marie.ID+`"}` {
			t.Errorf("moteur d'un autre atteint : %s", w.Body)
		}
	}

	// Les evenements : chacun les siens, sur un vrai serveur.
	srv := httptest.NewTLSServer(b.s)
	defer srv.Close()
	defer b.s.Fermer() // d'abord les flux ouverts, sinon le serveur de test les attend
	fMarie, fPaul, fAdmin := ouvrirFlux(t, srv, cMarie, ""), ouvrirFlux(t, srv, cPaul, ""), ouvrirFlux(t, srv, admin, "")
	epoques := map[string]bool{}
	for _, f := range []*fluxTest{fMarie, fPaul, fAdmin} {
		epoques[f.lire().donnees] = true
	}
	if len(epoques) != 3 {
		t.Errorf("flux communs : %v", epoques)
	}
	b.moteurs.diffuseur(marie.ID).Publier("synchro:progression", "de marie")
	b.moteurs.diffuseur(IDAdmin).Publier("synchro:progression", "de l'admin")
	b.moteurs.diffuseur(paul.ID).Publier("fin", "de paul")
	if e := fMarie.lire(); e.donnees != `{"nom":"synchro:progression","donnees":"de marie"}` {
		t.Errorf("flux de marie : %+v", e)
	}
	if e := fPaul.lire(); e.donnees != `{"nom":"fin","donnees":"de paul"}` {
		t.Errorf("flux de paul : %+v", e)
	}
	if e := fAdmin.lire(); e.donnees != `{"nom":"synchro:progression","donnees":"de l'admin"}` {
		t.Errorf("flux de l'admin : %+v", e)
	}
	// Rien d'autre n'est arrive a marie : son prochain evenement est le sien.
	b.moteurs.diffuseur(marie.ID).Publier("suite", 2)
	if e := fMarie.lire(); e.donnees != `{"nom":"suite","donnees":2}` {
		t.Errorf("marie a recu l'evenement d'un autre : %+v", e)
	}
	// Reprise avec l'identifiant d'evenement d'un autre flux : rien n'est
	// rejoue de ce flux-la.
	b.moteurs.diffuseur(IDAdmin).Publier("secret", "de l'admin")
	f := ouvrirFlux(t, srv, cMarie, b.moteurs.diffuseur(IDAdmin).epoque+":1")
	f.lire()
	b.moteurs.diffuseur(marie.ID).Publier("apres", 3)
	if e := f.lire(); e.donnees != `{"nom":"apres","donnees":3}` {
		t.Errorf("reprise sur le flux d'un autre : %+v", e)
	}
}

func TestReserveALAdministrateur(t *testing.T) {
	b := nouveauBanc(t)
	admin := b.connecter()
	marie, cMarie := b.installer(admin, "marie")
	paul, _ := b.installer(admin, "paul")
	avantReg, _ := os.ReadFile(filepath.Join(b.dossier, fichierUtilisateurs))
	ecritures := map[string]string{
		"/api/utilisateurs/creer":      enJSON(map[string]string{"identifiant": "intrus", "motDePasse": provisoireTest}),
		"/api/utilisateurs/motdepasse": enJSON(map[string]string{"id": paul.ID, "motDePasse": provisoireTest}),
		"/api/utilisateurs/actif":      enJSON(map[string]any{"id": paul.ID, "actif": false}),
		"/api/utilisateurs/supprimer":  enJSON(map[string]string{"id": paul.ID, "identifiant": "paul"}),
	}
	for nom, cookie := range map[string]string{"une autre personne": cMarie, "sans session": "", "faux jeton": "jeton-invente"} {
		veut, code := http.StatusForbidden, "admin"
		if cookie != cMarie {
			veut, code = http.StatusUnauthorized, "session"
		}
		if w := b.faire(demande{chemin: "/api/utilisateurs", cookie: cookie}); w.Code != veut || codeDe(t, w).Code != code || strings.Contains(w.Body.String(), "paul") {
			t.Errorf("liste, %s : %d %s", nom, w.Code, w.Body)
		}
		for chemin, corps := range ecritures {
			if w := b.poster(chemin, corps, cookie); w.Code != veut || codeDe(t, w).Code != code {
				t.Errorf("%s, %s : %d %s", chemin, nom, w.Code, w.Body)
			}
		}
	}
	// Ces ecritures passent par les memes controles d'origine que les appels.
	for chemin, corps := range ecritures {
		e := dePage()
		delete(e, enTeteAppel)
		if w := b.faire(demande{methode: "POST", chemin: chemin, corps: corps, entetes: e, cookie: admin}); w.Code != http.StatusForbidden || codeDe(t, w).Code != "origine" {
			t.Errorf("%s sans l'en-tete de la page : %d", chemin, w.Code)
		}
		e = dePage()
		e["Origin"] = "https://pirate.example"
		if w := b.faire(demande{methode: "POST", chemin: chemin, corps: corps, entetes: e, cookie: admin}); w.Code != http.StatusForbidden {
			t.Errorf("%s depuis un autre site : %d", chemin, w.Code)
		}
		if w := b.faire(demande{methode: "GET", chemin: chemin, cookie: admin}); w.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s en lecture : %d", chemin, w.Code)
		}
	}
	if w := b.faire(demande{methode: "POST", chemin: "/api/utilisateurs", corps: "{}", entetes: dePage(), cookie: admin}); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST sur la liste : %d", w.Code)
	}
	apresReg, _ := os.ReadFile(filepath.Join(b.dossier, fichierUtilisateurs))
	arretes, supprimes := b.moteurs.releve()
	if string(avantReg) != string(apresReg) || len(arretes)+len(supprimes) != 0 {
		t.Errorf("une demande refusee a change quelque chose : arretes %v, supprimes %v", arretes, supprimes)
	}
	// Personne visee inconnue, ou identifiant interne force.
	for _, id := range []string{"", "00000000000g", IDAdmin, "../" + marie.ID, marie.ID[:11], marie.ID + "0", " " + marie.ID} {
		for chemin, corps := range map[string]string{
			"/api/utilisateurs/motdepasse": enJSON(map[string]string{"id": id, "motDePasse": provisoireTest}),
			"/api/utilisateurs/actif":      enJSON(map[string]any{"id": id, "actif": false}),
			"/api/utilisateurs/supprimer":  enJSON(map[string]string{"id": id, "identifiant": utilisateurTest}),
		} {
			if w := b.poster(chemin, corps, admin); w.Code != http.StatusNotFound || codeDe(t, w).Code != "introuvable" {
				t.Errorf("%s sur %q : %d %s", chemin, id, w.Code, w.Body)
			}
		}
	}
	if _, supprimes := b.moteurs.releve(); len(supprimes) != 0 {
		t.Errorf("effacement demande pour un identifiant force : %v", supprimes)
	}
	if w := b.appeler(admin, "Qui", "[]"); w.Code != http.StatusOK {
		t.Errorf("l'administrateur n'a plus de session : %d", w.Code)
	}
}

func TestChangerSonMotDePasse(t *testing.T) {
	b := nouveauBanc(t)
	admin := b.connecter()
	marie, ici := b.installer(admin, "marie")
	_, ailleurs := b.entrer("marie", choisiTest, "")
	_, cPaul := b.installer(admin, "paul")
	changer := func(cookie, actuel, nouveau string) *httptest.ResponseRecorder {
		return b.poster("/api/motdepasse", enJSON(map[string]string{"actuel": actuel, "nouveau": nouveau}), cookie)
	}
	const suivant = "Encore un autre 42"
	// Refus : rien ne change.
	for nom, c := range map[string]struct {
		cookie, actuel, nouveau string
		statut                  int
		code                    string
	}{
		"sans session":       {"", choisiTest, suivant, http.StatusUnauthorized, "session"},
		"mauvais actuel":     {ici, "pas-le-bon-du-tout", suivant, http.StatusForbidden, "refus"},
		"actuel vide":        {ici, "", suivant, http.StatusForbidden, "refus"},
		"nouveau trop court": {ici, choisiTest, "1234567", http.StatusBadRequest, "court"},
		"nouveau identique":  {ici, choisiTest, choisiTest, http.StatusBadRequest, "identique"},
		"administrateur":     {admin, motDePasseTest, suivant, http.StatusForbidden, "conteneur"},
	} {
		w := changer(c.cookie, c.actuel, c.nouveau)
		if w.Code != c.statut || codeDe(t, w).Code != c.code || len(w.Result().Cookies()) != 0 {
			t.Errorf("%s : %d %s", nom, w.Code, w.Body)
		}
		b.avancer(time.Minute)
	}
	if x, _ := b.s.registre.parID(marie.ID); !x.correspond(choisiTest) {
		t.Fatal("mot de passe change par une demande refusee")
	}
	// Demande venue d'ailleurs que de la page, avec le bon mot de passe
	// actuel : refusee comme tout autre ecriture.
	bonne := enJSON(map[string]string{"actuel": choisiTest, "nouveau": suivant})
	for nom, c := range map[string]struct {
		change  func(map[string]string)
		methode string
		statut  int
	}{
		"sans l'en-tete de la page": {func(e map[string]string) { delete(e, enTeteAppel) }, "POST", http.StatusForbidden},
		"autre site":                {func(e map[string]string) { e["Origin"] = "https://pirate.example" }, "POST", http.StatusForbidden},
		"site tiers":                {func(e map[string]string) { e["Sec-Fetch-Site"] = "cross-site" }, "POST", http.StatusForbidden},
		"formulaire":                {func(e map[string]string) { e["Content-Type"] = "text/plain" }, "POST", http.StatusUnsupportedMediaType},
		"lecture":                   {func(map[string]string) {}, "GET", http.StatusMethodNotAllowed},
	} {
		e := dePage()
		c.change(e)
		if w := b.faire(demande{methode: c.methode, chemin: "/api/motdepasse", corps: bonne, entetes: e, cookie: ici}); w.Code != c.statut {
			t.Errorf("changement forge, %s : %d", nom, w.Code)
		}
	}
	if x, _ := b.s.registre.parID(marie.ID); !x.correspond(choisiTest) {
		t.Fatal("mot de passe change par une demande forgee")
	}
	// Le mot de passe d'un autre ne sert a rien : chacun le sien.
	if w := changer(cPaul, "pas-le-bon-du-tout", suivant); w.Code != http.StatusForbidden {
		t.Errorf("paul, mauvais actuel : %d", w.Code)
	}
	b.avancer(time.Hour)
	w := changer(ici, choisiTest, suivant)
	if w.Code != http.StatusOK {
		t.Fatalf("changement : %d %s", w.Code, w.Body)
	}
	// Ses anciennes sessions sont oubliees sur le champ (administrateur,
	// paul, et la session rouverte de marie : trois en tout).
	if n := b.s.sessions.nombre(); n != 3 {
		t.Errorf("%d sessions gardees apres le changement", n)
	}
	neuf := cookieDe(t, w)
	if neuf.Value == ici || !neuf.Secure || !neuf.HttpOnly || neuf.SameSite != http.SameSiteStrictMode {
		t.Errorf("cookie apres le changement : %+v", neuf)
	}
	// Cet appareil reste connecte (nouveau cookie) ; l'ancien cookie et
	// l'autre appareil ne le sont plus.
	if w := b.appeler(neuf.Value, "Qui", "[]"); w.Code != http.StatusOK {
		t.Errorf("session rouverte : %d", w.Code)
	}
	for nom, cookie := range map[string]string{"ancien cookie": ici, "autre appareil": ailleurs} {
		if w := b.appeler(cookie, "Qui", "[]"); w.Code != http.StatusUnauthorized {
			t.Errorf("%s encore valable : %d", nom, w.Code)
		}
	}
	if w := b.appeler(cPaul, "Qui", "[]"); w.Code != http.StatusOK {
		t.Errorf("paul deconnecte par le changement de marie : %d", w.Code)
	}
	if _, cookie := b.entrer("marie", choisiTest, ""); cookie != "" {
		t.Error("l'ancien mot de passe ouvre encore une session")
	}
	if _, cookie := b.entrer("marie", suivant, ""); cookie == "" {
		t.Error("le nouveau mot de passe n'ouvre pas de session")
	}
	// Les essais sur le mot de passe actuel sont limites comme les connexions.
	b.avancer(time.Hour)
	for i := 1; i < essaisLibres; i++ {
		if w := changer(neuf.Value, "faux", "peu-importe-12"); w.Code != http.StatusForbidden {
			t.Fatalf("essai %d : %d", i, w.Code)
		}
	}
	if w := changer(neuf.Value, "faux", "peu-importe-12"); codeDe(t, w).Secondes != 30 {
		t.Errorf("cinquieme essai : %s", w.Body)
	}
	if w := changer(neuf.Value, suivant, "peu-importe-12"); w.Code != http.StatusTooManyRequests {
		t.Errorf("essai pendant l'attente : %d", w.Code)
	}
	if x, _ := b.s.registre.parID(marie.ID); !x.correspond(suivant) {
		t.Error("mot de passe change pendant l'attente")
	}
}

// Une personne ne regagne pas d'essais sur le compte d'une autre en se
// connectant au sien entre deux series.
func TestReussiteSurSonCompteSeulement(t *testing.T) {
	b := nouveauBanc(t)
	admin := b.connecter()
	b.installer(admin, "invite")
	essayer := func(identifiant, motDePasse string) *httptest.ResponseRecorder {
		return b.faire(demande{methode: "POST", chemin: "/api/connexion", corps: corpsConnexion(identifiant, motDePasse), entetes: dePage(), poste: "10.0.0.7"})
	}
	examines, refuses := 0, 0
	for cycle := 0; cycle < 10; cycle++ {
		for i := 0; i < essaisLibres-1; i++ {
			switch w := essayer(utilisateurTest, "faux"); w.Code {
			case http.StatusUnauthorized:
				examines++
			case http.StatusTooManyRequests:
				refuses++
			default:
				t.Fatalf("essai sur l'administrateur : %d %s", w.Code, w.Body)
			}
		}
		if w := essayer("invite", choisiTest); w.Code != http.StatusOK && w.Code != http.StatusTooManyRequests {
			t.Fatalf("connexion de l'invite : %d %s", w.Code, w.Body)
		}
	}
	if examines != essaisLibres || refuses != 10*(essaisLibres-1)-essaisLibres {
		t.Fatalf("%d essais examines sur l'administrateur (%d refuses), attendu %d", examines, refuses, essaisLibres)
	}
	// L'attente continue de doubler : la reussite de l'invite n'y change rien.
	b.avancer(attenteBase)
	if w := essayer("invite", choisiTest); w.Code != http.StatusOK {
		t.Fatalf("invite apres l'attente : %d %s", w.Code, w.Body)
	}
	if w := essayer(utilisateurTest, "faux"); w.Code != http.StatusUnauthorized || codeDe(t, w).Secondes != 60 {
		t.Fatalf("essai suivant sur l'administrateur : %d %s", w.Code, w.Body)
	}
	// L'administrateur, depuis son poste, n'est pas gene.
	if w := b.faire(demande{methode: "POST", chemin: "/api/connexion", corps: corpsConnexion(utilisateurTest, motDePasseTest), entetes: dePage()}); w.Code != http.StatusOK {
		t.Errorf("administrateur depuis son poste : %d %s", w.Code, w.Body)
	}
	// Les fautes de frappe d'une personne sur son propre compte, elles, sont
	// effacees par sa reussite.
	for cycle := 0; cycle < 4; cycle++ {
		for i := 0; i < essaisLibres-1; i++ {
			if w := b.faire(demande{methode: "POST", chemin: "/api/connexion", corps: corpsConnexion("invite", "faux"), entetes: dePage(), poste: "10.0.0.8"}); w.Code != http.StatusUnauthorized {
				t.Fatalf("faute de frappe %d du cycle %d : %d %s", i+1, cycle+1, w.Code, w.Body)
			}
		}
		if w := b.faire(demande{methode: "POST", chemin: "/api/connexion", corps: corpsConnexion("invite", choisiTest), entetes: dePage(), poste: "10.0.0.8"}); w.Code != http.StatusOK {
			t.Fatalf("reussite du cycle %d : %d %s", cycle+1, w.Code, w.Body)
		}
	}
}

// Le mot de passe actuel, redemande pour en changer, ne s'essaie pas plus vite
// par des demandes simultanees que par des demandes a la suite.
func TestChangementsSimultanes(t *testing.T) {
	b := nouveauBanc(t)
	admin := b.connecter()
	_, marie := b.installer(admin, "marie")
	b.s.hachage <- struct{}{}
	b.s.hachage <- struct{}{}
	const rafale = 30
	reponses := make(chan *httptest.ResponseRecorder, rafale)
	for i := 0; i < rafale; i++ {
		go func() {
			reponses <- b.faire(demande{methode: "POST", chemin: "/api/motdepasse", corps: enJSON(map[string]string{"actuel": "pas-le-bon", "nouveau": "Encore un autre 42"}), entetes: dePage(), cookie: marie, poste: "10.0.0.9"})
		}()
	}
	for i := 0; i < rafale-essaisLibres; i++ {
		select {
		case w := <-reponses:
			if w.Code != http.StatusTooManyRequests || codeDe(t, w).Code != "attente" {
				t.Fatalf("demande en trop : %d %s", w.Code, w.Body)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("%d demandes refusees seulement, attendu %d", i, rafale-essaisLibres)
		}
	}
	<-b.s.hachage
	<-b.s.hachage
	for i := 0; i < essaisLibres; i++ {
		select {
		case w := <-reponses:
			if w.Code != http.StatusForbidden || codeDe(t, w).Code != "refus" {
				t.Fatalf("demande admise : %d %s", w.Code, w.Body)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("une demande admise n'a pas eu de reponse")
		}
	}
	// Le poste attend, meme avec le bon mot de passe actuel ; rien n'a change.
	w := b.faire(demande{methode: "POST", chemin: "/api/motdepasse", corps: enJSON(map[string]string{"actuel": choisiTest, "nouveau": "Encore un autre 42"}), entetes: dePage(), cookie: marie, poste: "10.0.0.9"})
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "30" {
		t.Fatalf("apres la rafale : %d %s", w.Code, w.Body)
	}
	if _, cookie := b.entrer("marie", choisiTest, ""); cookie == "" {
		t.Error("mot de passe change pendant la rafale")
	}
}

func TestMotDePasseProvisoireRedonne(t *testing.T) {
	b := nouveauBanc(t)
	admin := b.connecter()
	marie, cMarie := b.installer(admin, "marie")
	_, cPaul := b.installer(admin, "paul")
	const redonne = "redonne-par-l-admin"
	if w := b.poster("/api/utilisateurs/motdepasse", enJSON(map[string]string{"id": marie.ID, "motDePasse": "court"}), admin); w.Code != http.StatusBadRequest || codeDe(t, w).Code != "court" {
		t.Errorf("provisoire trop court : %d %s", w.Code, w.Body)
	}
	if w := b.appeler(cMarie, "Qui", "[]"); w.Code != http.StatusOK {
		t.Fatal("session perdue pour une demande refusee")
	}
	if w := b.poster("/api/utilisateurs/motdepasse", enJSON(map[string]string{"id": marie.ID, "motDePasse": redonne}), admin); w.Code != http.StatusOK {
		t.Fatalf("mot de passe redonne : %d %s", w.Code, w.Body)
	}
	if n := b.s.sessions.nombre(); n != 2 {
		t.Errorf("%d sessions gardees apres le mot de passe redonne (attendu : administrateur et paul)", n)
	}
	// Ses sessions tombent, son ancien mot de passe aussi ; les autres
	// personnes ne sont pas touchees.
	if w := b.appeler(cMarie, "Qui", "[]"); w.Code != http.StatusUnauthorized {
		t.Errorf("session de marie : %d", w.Code)
	}
	if w := b.appeler(cPaul, "Qui", "[]"); w.Code != http.StatusOK {
		t.Errorf("session de paul : %d", w.Code)
	}
	if w := b.appeler(admin, "Qui", "[]"); w.Code != http.StatusOK {
		t.Errorf("session de l'administrateur : %d", w.Code)
	}
	if _, cookie := b.entrer("marie", choisiTest, ""); cookie != "" {
		t.Error("l'ancien mot de passe ouvre encore une session")
	}
	// Le mot de passe redonne est provisoire : il faut de nouveau en choisir
	// un, et celui d'avant est accepte (seul le provisoire est exclu).
	if w, cookie := b.entrer("marie", redonne, ""); w.Code != http.StatusConflict || cookie != "" {
		t.Errorf("mot de passe redonne : %d", w.Code)
	}
	if l := b.liste(admin); !l[0].Provisoire {
		t.Error("fiche : le mot de passe redonne n'est pas note provisoire")
	}
	if w, cookie := b.entrer("marie", redonne, choisiTest); w.Code != http.StatusOK || cookie == "" {
		t.Errorf("nouveau choix : %d %s", w.Code, w.Body)
	}
	// Son moteur n'a pas ete touche : sa synchro automatique continue.
	if arretes, supprimes := b.moteurs.releve(); len(arretes)+len(supprimes) != 0 {
		t.Errorf("moteur touche : %v %v", arretes, supprimes)
	}
}

func TestDesactiverUnePersonne(t *testing.T) {
	b := nouveauBanc(t)
	admin := b.connecter()
	marie, cMarie := b.installer(admin, "marie")
	paul, cPaul := b.installer(admin, "paul")
	_ = b.appeler(cMarie, "Qui", "[]")
	d := b.moteurs.diffuseur(marie.ID)
	activer := func(id string, actif bool) *httptest.ResponseRecorder {
		return b.poster("/api/utilisateurs/actif", enJSON(map[string]any{"id": id, "actif": actif}), admin)
	}
	if w := activer(marie.ID, false); w.Code != http.StatusOK {
		t.Fatalf("desactivation : %d %s", w.Code, w.Body)
	}
	if w := b.appeler(cMarie, "Qui", "[]"); w.Code != http.StatusUnauthorized {
		t.Errorf("session d'une personne desactivee : %d", w.Code)
	}
	if w := b.faire(demande{chemin: "/", cookie: cMarie}); w.Code != http.StatusSeeOther {
		t.Errorf("interface pour une personne desactivee : %d", w.Code)
	}
	// Sa connexion est refusee comme un mauvais mot de passe, sans dire
	// qu'elle existe.
	inconnu, _ := b.entrer("personne", choisiTest, "")
	w, cookie := b.entrer("marie", choisiTest, "")
	if cookie != "" || w.Code != http.StatusUnauthorized || w.Body.String() != inconnu.Body.String() {
		t.Errorf("connexion d'une personne desactivee : %d %s", w.Code, w.Body)
	}
	// Son moteur est arrete (plus de synchro automatique), ses flux fermes,
	// et il n'est pas relance, meme par une demande deja en route.
	attendre(t, "arret du moteur", func() bool { arretes, _ := b.moteurs.releve(); return len(arretes) == 1 && arretes[0] == marie.ID })
	select {
	case <-d.fin:
	default:
		t.Error("flux d'evenements laisse ouvert")
	}
	if _, err := b.s.moteurDe(marie.ID); !errors.Is(err, ErrMoteurIndisponible) || b.moteurs.de(marie.ID) != nil {
		t.Errorf("moteur d'une personne desactivee relance : %v", err)
	}
	if l := b.liste(admin); l[0].Actif || !l[1].Actif {
		t.Errorf("fiches : %+v", l)
	}
	if w := b.appeler(cPaul, "Qui", "[]"); w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"resultat":"`+paul.ID+`"}` {
		t.Errorf("paul touche par la desactivation de marie : %d", w.Code)
	}
	if _, supprimes := b.moteurs.releve(); len(supprimes) != 0 {
		t.Error("donnees effacees par une desactivation")
	}
	// Apres un redemarrage du serveur (aucun moteur ne tourne encore) : ceux
	// de l'administrateur et des personnes actives sont lances sans attendre
	// leur connexion, pas le sien.
	o := b.options()
	neufs := nouveauxMoteursTest()
	o.Moteurs = neufs
	s2, err := Nouveau(o)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Fermer()
	s2.DemarrerMoteurs()
	if neufs.de(marie.ID) != nil || neufs.de(paul.ID) == nil || neufs.de(IDAdmin) == nil {
		t.Error("au demarrage : le moteur d'une personne desactivee est lance, ou celui d'une personne active ne l'est pas")
	}
	// Reactivee : elle se reconnecte avec le meme mot de passe ; ses
	// anciennes sessions ne reviennent pas.
	if w := activer(marie.ID, true); w.Code != http.StatusOK {
		t.Fatalf("reactivation : %d", w.Code)
	}
	attendre(t, "relance du moteur", func() bool { return b.moteurs.de(marie.ID) != nil })
	if w := b.appeler(cMarie, "Qui", "[]"); w.Code != http.StatusUnauthorized {
		t.Errorf("ancienne session revenue : %d", w.Code)
	}
	if _, cookie := b.entrer("marie", choisiTest, ""); cookie == "" {
		t.Error("reconnexion refusee apres reactivation")
	}
}

func TestSupprimerUnePersonne(t *testing.T) {
	b := nouveauBanc(t)
	admin := b.connecter()
	marie, cMarie := b.installer(admin, "marie")
	paul, cPaul := b.installer(admin, "paul")
	supprimer := func(id, identifiant string) *httptest.ResponseRecorder {
		return b.poster("/api/utilisateurs/supprimer", enJSON(map[string]string{"id": id, "identifiant": identifiant}), admin)
	}
	// L'identifiant retape doit etre le sien, a la lettre.
	for _, retape := range []string{"", "paul", "Marie", "marie "} {
		if w := supprimer(marie.ID, retape); w.Code != http.StatusBadRequest || codeDe(t, w).Code != "confirmation" {
			t.Errorf("confirmation %q : %d %s", retape, w.Code, w.Body)
		}
	}
	if w := b.appeler(cMarie, "Qui", "[]"); w.Code != http.StatusOK {
		t.Fatal("personne touchee par une suppression refusee")
	}
	if w := supprimer(marie.ID, "marie"); w.Code != http.StatusOK {
		t.Fatalf("suppression : %d %s", w.Code, w.Body)
	}
	if _, supprimes := b.moteurs.releve(); len(supprimes) != 1 || supprimes[0] != marie.ID {
		t.Errorf("donnees effacees : %v", supprimes)
	}
	if w := b.appeler(cMarie, "Qui", "[]"); w.Code != http.StatusUnauthorized {
		t.Errorf("session d'une personne retiree : %d", w.Code)
	}
	if _, cookie := b.entrer("marie", choisiTest, ""); cookie != "" {
		t.Error("une personne retiree se connecte encore")
	}
	if l := b.liste(admin); len(l) != 1 || l[0].ID != paul.ID {
		t.Errorf("liste : %+v", l)
	}
	if w := b.appeler(cPaul, "Qui", "[]"); w.Code != http.StatusOK {
		t.Errorf("paul touche par la suppression de marie : %d", w.Code)
	}
	// Son identifiant redevient libre ; la nouvelle personne ne retrouve ni
	// son identifiant interne (donc ni son dossier), ni son mot de passe.
	marie2 := b.creer(admin, "marie", provisoireTest)
	if marie2.ID == marie.ID {
		t.Error("identifiant interne reutilise")
	}
	if _, cookie := b.entrer("marie", choisiTest, ""); cookie != "" {
		t.Error("l'ancien mot de passe vaut pour la nouvelle personne")
	}

	// Effacement des donnees impossible sur le moment : la personne ne peut
	// plus rien, elle reste notee « a effacer », et l'effacement est retente.
	b.moteurs.echecSuppression = errors.New("disque occupe")
	if w := supprimer(paul.ID, "paul"); w.Code != http.StatusInternalServerError || codeDe(t, w).Code != "donnees" {
		t.Fatalf("effacement en echec : %d %s", w.Code, w.Body)
	}
	if w := b.appeler(cPaul, "Qui", "[]"); w.Code != http.StatusUnauthorized {
		t.Errorf("session apres un effacement en echec : %d", w.Code)
	}
	if _, cookie := b.entrer("paul", choisiTest, ""); cookie != "" {
		t.Error("connexion apres un effacement en echec")
	}
	if _, err := b.s.moteurDe(paul.ID); !errors.Is(err, ErrMoteurIndisponible) {
		t.Errorf("moteur d'une personne retiree : %v", err)
	}
	var paulVu *vueUtilisateur
	for _, u := range b.liste(admin) {
		if u.ID == paul.ID {
			paulVu = &u
		}
	}
	if paulVu == nil || !paulVu.Suppression || paulVu.Actif {
		t.Fatalf("fiche pendant l'effacement : %+v", paulVu)
	}
	// Ni reactivable, ni recreable sous le meme identifiant entre-temps.
	if w := b.poster("/api/utilisateurs/actif", enJSON(map[string]any{"id": paul.ID, "actif": true}), admin); w.Code != http.StatusNotFound {
		t.Errorf("reactivation d'une personne retiree : %d", w.Code)
	}
	if w := b.poster("/api/utilisateurs/creer", enJSON(map[string]string{"identifiant": "paul", "motDePasse": provisoireTest}), admin); codeDe(t, w).Code != "pris" {
		t.Errorf("recreation pendant l'effacement : %s", w.Body)
	}
	// Meme apres un redemarrage : pas de moteur, pas de connexion.
	s2, err := Nouveau(b.options())
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Fermer()
	s2.DemarrerMoteurs()
	if b.moteurs.de(paul.ID) != nil {
		t.Error("moteur d'une personne retiree lance au demarrage")
	}
	// L'effacement finit par passer, au demarrage suivant, sans que
	// l'administrateur ait a rouvrir la liste : la personne disparait.
	b.moteurs.echecSuppression = nil
	s3, err := Nouveau(b.options())
	if err != nil {
		t.Fatal(err)
	}
	defer s3.Fermer()
	s3.DemarrerMoteurs()
	if _, ok := s3.registre.parID(paul.ID); ok {
		t.Error("effacement non repris au demarrage")
	}
	for _, u := range b.liste(admin) {
		if u.ID == paul.ID {
			t.Errorf("personne encore listee : %+v", u)
		}
	}
	if _, supprimes := b.moteurs.releve(); supprimes[len(supprimes)-1] != paul.ID {
		t.Errorf("effacement retente : %v", supprimes)
	}
}

func TestSessionsParPersonne(t *testing.T) {
	b := nouveauBanc(t)
	admin := b.connecter()
	marie, cMarie := b.installer(admin, "marie")
	// Le plafond de sessions est par personne : les nombreuses connexions de
	// l'une ne ferment pas la session de l'autre.
	for i := 0; i < sessionsMax+3; i++ {
		b.avancer(time.Minute)
		if _, cookie := b.entrer(utilisateurTest, motDePasseTest, ""); cookie == "" {
			t.Fatal("connexion de l'administrateur refusee")
		}
	}
	if w := b.appeler(cMarie, "Qui", "[]"); w.Code != http.StatusOK {
		t.Errorf("session de marie fermee par celles de l'administrateur : %d", w.Code)
	}
	if w := b.appeler(admin, "Qui", "[]"); w.Code != http.StatusUnauthorized {
		t.Errorf("plus ancienne session de l'administrateur encore la : %d", w.Code)
	}
	// Redemarrage : la session de marie tient ; un changement du mot de passe
	// de l'administrateur ne la touche pas.
	o := b.options()
	o.MotDePasse = motDePasseTest + "!"
	s2, err := Nouveau(o)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Fermer()
	b2 := &banc{t: t, s: s2, moteur: b.moteur, moteurs: b.moteurs, dossier: b.dossier}
	if w := b2.appeler(cMarie, "Qui", "[]"); w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"resultat":"`+marie.ID+`"}` {
		t.Errorf("session de marie apres redemarrage : %d %s", w.Code, w.Body)
	}
	if n := s2.sessions.nombre(); n != 1 {
		t.Errorf("%d sessions gardees (celles de l'administrateur auraient du tomber)", n)
	}
	// Une session ne se transporte pas d'une personne a l'autre en recopiant
	// son sceau : il porte l'identite de la personne.
	paul := b2.creer(b2.connecterAvec(motDePasseTest+"!"), "paul", provisoireTest)
	var c contenuSessions
	brut, _ := os.ReadFile(filepath.Join(b.dossier, fichierSessions))
	_ = json.Unmarshal(brut, &c)
	for i, x := range c.Sessions {
		if x.Qui == marie.ID {
			c.Sessions[i].Qui = paul.ID
		}
	}
	brut, _ = json.Marshal(c)
	_ = os.WriteFile(filepath.Join(b.dossier, fichierSessions), brut, 0o600)
	s3, err := Nouveau(o)
	if err != nil {
		t.Fatal(err)
	}
	defer s3.Fermer()
	b3 := &banc{t: t, s: s3, moteur: b.moteur, moteurs: b.moteurs, dossier: b.dossier}
	if w := b3.appeler(cMarie, "Qui", "[]"); w.Code != http.StatusUnauthorized {
		t.Errorf("session reattribuee a une autre personne : %d %s", w.Code, w.Body)
	}
}

// Fichier de sessions de la version a une seule personne : ses sessions
// restent celles de l'administrateur.
func TestSessionsAncienFormat(t *testing.T) {
	b := nouveauBanc(t)
	jeton := "jeton-de-l-ancienne-version"
	ss := b.s.sessions
	ancien := contenuSessions{
		Cle: enBase64(ss.cle), Empreinte: ss.sceller(utilisateurTest, motDePasseTest),
		Sessions: []session{{Hache: hacheJeton(jeton), Creee: 1, Vue: 1, Expire: b.maintenant().Add(time.Hour).Unix()}},
	}
	brut, _ := json.Marshal(ancien)
	if err := os.WriteFile(filepath.Join(b.dossier, fichierSessions), brut, 0o600); err != nil {
		t.Fatal(err)
	}
	s2, err := Nouveau(b.options())
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Fermer()
	b2 := &banc{t: t, s: s2, moteur: b.moteur, moteurs: b.moteurs, dossier: b.dossier}
	if w := b2.appeler(jeton, "Qui", "[]"); w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"resultat":"`+IDAdmin+`"}` {
		t.Errorf("session de l'ancienne version : %d %s", w.Code, w.Body)
	}
	// Avec un autre mot de passe d'administrateur, elle ne vaut plus rien.
	ancien.Sessions[0].Hache = hacheJeton(jeton + "2")
	brut, _ = json.Marshal(ancien)
	_ = os.WriteFile(filepath.Join(b.dossier, fichierSessions), brut, 0o600)
	o := b.options()
	o.MotDePasse = motDePasseTest + "?"
	s3, err := Nouveau(o)
	if err != nil {
		t.Fatal(err)
	}
	defer s3.Fermer()
	b3 := &banc{t: t, s: s3, moteur: b.moteur, moteurs: b.moteurs, dossier: b.dossier}
	if w := b3.appeler(jeton+"2", "Qui", "[]"); w.Code != http.StatusUnauthorized || s3.sessions.nombre() != 0 {
		t.Errorf("ancienne session avec un autre mot de passe : %d", w.Code)
	}
}

func TestMoteurIndisponible(t *testing.T) {
	b := nouveauBanc(t)
	admin := b.connecter()
	b.s.suspendre(IDAdmin, true)
	if w := b.appeler(admin, "Qui", "[]"); w.Code != http.StatusServiceUnavailable || codeDe(t, w).Code != "moteur" {
		t.Errorf("appel sans moteur : %d %s", w.Code, w.Body)
	}
	if w := b.faire(demande{chemin: "/api/evenements", cookie: admin}); w.Code != http.StatusServiceUnavailable || codeDe(t, w).Code != "moteur" {
		t.Errorf("flux sans moteur : %d %s", w.Code, w.Body)
	}
	// La session, elle, tient : la page attend le retour du moteur.
	if w := b.faire(demande{chemin: "/api/session", cookie: admin}); !strings.Contains(w.Body.String(), `"ouverte":true`) {
		t.Errorf("session : %s", w.Body)
	}
	b.s.suspendre(IDAdmin, false)
	if w := b.appeler(admin, "Qui", "[]"); w.Code != http.StatusOK {
		t.Errorf("moteur revenu : %d", w.Code)
	}
}

func TestRegistreRelu(t *testing.T) {
	b := nouveauBanc(t)
	admin := b.connecter()
	marie, cMarie := b.installer(admin, "marie")
	b.creer(admin, "paul", provisoireTest)
	s2, err := Nouveau(b.options())
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Fermer()
	b2 := &banc{t: t, s: s2, moteur: b.moteur, moteurs: b.moteurs, dossier: b.dossier}
	if l := b2.liste(b2.connecter()); len(l) != 2 || l[0].ID != marie.ID || l[0].Provisoire || !l[1].Provisoire {
		t.Errorf("registre relu : %+v", l)
	}
	if w := b2.appeler(cMarie, "Qui", "[]"); w.Code != http.StatusOK {
		t.Errorf("session de marie : %d", w.Code)
	}
	if _, cookie := b2.entrer("marie", choisiTest, ""); cookie == "" {
		t.Error("mot de passe de marie perdu au redemarrage")
	}
	// Entrees que le serveur refuse de charger (plutot que de repartir d'un
	// registre vide).
	bon, _ := os.ReadFile(filepath.Join(b.dossier, fichierUtilisateurs))
	for nom, change := range map[string]func(string) string{
		"identifiant interne en chemin": func(s string) string { return strings.Replace(s, marie.ID, "../../etc", 1) },
		"identifiant interne en double": func(s string) string { return strings.Replace(s, marie.ID, s2.registre.lister()[1].ID, 1) },
		"identifiant avec une barre":    func(s string) string { return strings.Replace(s, `"marie"`, `"ma/rie"`, 1) },
		"empreinte tronquee":            func(s string) string { return strings.Replace(s, `"hache": "`, `"hache": "AAAA`, 1) },
		"iterations a zero":             func(s string) string { return strings.Replace(s, `"iterations": 1000`, `"iterations": 0`, 1) },
		"entree nulle":                  func(s string) string { return `{"utilisateurs":[null]}` },
	} {
		change2 := change(string(bon))
		if change2 == string(bon) {
			t.Fatalf("%s : le fichier n'a pas ete modifie", nom)
		}
		_ = os.WriteFile(filepath.Join(b.dossier, fichierUtilisateurs), []byte(change2), 0o600)
		if s3, err := Nouveau(b.options()); err == nil {
			s3.Fermer()
			t.Errorf("%s : registre accepte", nom)
		}
	}
	_ = os.WriteFile(filepath.Join(b.dossier, fichierUtilisateurs), bon, 0o600)
	if s4, err := Nouveau(b.options()); err != nil {
		t.Errorf("registre remis en etat : %v", err)
	} else {
		s4.Fermer()
	}
}

func TestIDValide(t *testing.T) {
	for id, veut := range map[string]bool{
		"0123456789ab": true, "ffffffffffff": true,
		"": false, IDAdmin: false, "0123456789a": false, "0123456789abc": false, "0123456789AB": false,
		"../123456789": false, "0123456789a/": false, "0123456789a\n": false, "g123456789ab": false,
	} {
		if IDValide(id) != veut {
			t.Errorf("IDValide(%q) = %v", id, !veut)
		}
	}
}

// Le sceau d'une session : a lui seul, sans que personne ait pense a fermer
// les sessions, il les fait tomber quand la personne change de mot de passe,
// est desactivee, retiree, ou disparait du registre.
func TestSceauDesSessions(t *testing.T) {
	for nom, change := range map[string]func(b *banc, id string){
		"mot de passe change": func(b *banc, id string) {
			if err := b.s.registre.definirMotDePasse(id, "Tout autre chose 7", false); err != nil {
				t.Fatal(err)
			}
		},
		"desactivee": func(b *banc, id string) { _ = b.s.registre.modifier(id, func(u *utilisateur) { u.Actif = false }) },
		"retiree":    func(b *banc, id string) { _ = b.s.registre.modifier(id, func(u *utilisateur) { u.Supprime = true }) },
		"disparue":   func(b *banc, id string) { _ = b.s.registre.retirer(id) },
	} {
		b := nouveauBanc(t)
		admin := b.connecter()
		marie, cMarie := b.installer(admin, "marie")
		_, cPaul := b.installer(admin, "paul")
		change(b, marie.ID)
		if w := b.appeler(cMarie, "Qui", "[]"); w.Code != http.StatusUnauthorized {
			t.Errorf("%s : session encore valable (%d)", nom, w.Code)
		}
		if w := b.faire(demande{chemin: "/", cookie: cMarie}); w.Code != http.StatusSeeOther {
			t.Errorf("%s : interface encore servie (%d)", nom, w.Code)
		}
		if w := b.appeler(cPaul, "Qui", "[]"); w.Code != http.StatusOK {
			t.Errorf("%s : paul touche (%d)", nom, w.Code)
		}
	}
	// Une personne notee retiree ne se connecte plus, meme si le registre la
	// dit encore active (fichier retouche a la main).
	b := nouveauBanc(t)
	admin := b.connecter()
	marie, _ := b.installer(admin, "marie")
	_ = b.s.registre.modifier(marie.ID, func(u *utilisateur) { u.Supprime, u.Actif = true, true })
	if _, cookie := b.entrer("marie", choisiTest, ""); cookie != "" {
		t.Error("une personne retiree se connecte")
	}
	// Deux personnes a la meme empreinte de mot de passe (registre recopie) :
	// la session de l'une ne vaut toujours pas pour l'autre.
	b = nouveauBanc(t)
	admin = b.connecter()
	marie, cMarie := b.installer(admin, "marie")
	paul, _ := b.installer(admin, "paul")
	m, _ := b.s.registre.parID(marie.ID)
	_ = b.s.registre.modifier(paul.ID, func(u *utilisateur) { u.Sel, u.Hache, u.Iterations = m.Sel, m.Hache, m.Iterations })
	b.s.sessions.mu.Lock()
	for _, x := range b.s.sessions.parHache {
		if x.Qui == marie.ID {
			x.Qui = paul.ID
		}
	}
	b.s.sessions.mu.Unlock()
	if w := b.appeler(cMarie, "Qui", "[]"); w.Code != http.StatusUnauthorized {
		t.Errorf("session de marie acceptee pour paul : %d %s", w.Code, w.Body)
	}
}

// Le flux d'evenements d'une personne se ferme quand son moteur s'arrete :
// la page revient alors voir ou elle en est (connexion, ou moteur relance).
func TestFluxFermeALArretDuMoteur(t *testing.T) {
	b := nouveauBanc(t)
	admin := b.connecter()
	marie, cMarie := b.installer(admin, "marie")
	srv := httptest.NewTLSServer(b.s)
	defer srv.Close()
	defer b.s.Fermer()
	fMarie, fAdmin := ouvrirFlux(t, srv, cMarie, ""), ouvrirFlux(t, srv, admin, "")
	fMarie.lire()
	fAdmin.lire()
	b.moteurs.Arreter(marie.ID)
	fini := make(chan error, 1)
	go func() { _, err := fMarie.lignes.ReadString('\n'); fini <- err }()
	select {
	case err := <-fini:
		if err == nil {
			t.Error("le flux continue apres l'arret du moteur")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("flux laisse ouvert apres l'arret du moteur")
	}
	// Celui de l'administrateur n'est pas touche.
	b.moteurs.diffuseur(IDAdmin).Publier("encore", 1)
	if e := fAdmin.lire(); e.donnees != `{"nom":"encore","donnees":1}` {
		t.Errorf("flux de l'administrateur : %+v", e)
	}
}

// L'empreinte d'un mot de passe : PBKDF2-HMAC-SHA256, avec le sel et le
// nombre d'iterations donnes (valeurs de reference connues).
func TestHacher(t *testing.T) {
	for iterations, veut := range map[int]string{
		1:    "120fb6cffcf8b32c43e7225256c4f837a86548c92ccc35480805987cb70be17b",
		2:    "ae4d0c95af6b46d32d0adff928f06dd02a303f8ef3c251dfd6e2d85a95474c43",
		4096: "c5e478d59288c841aa530db6845c4c8d962893a001ce4e11a4963873aa98134a",
	} {
		if h := hex.EncodeToString(hacher("password", []byte("salt"), iterations)); h != veut {
			t.Errorf("%d iterations : %s", iterations, h)
		}
	}
	if string(hacher("password", []byte("salt"), 2)) == string(hacher("password", []byte("sel2"), 2)) {
		t.Error("le sel ne change rien")
	}
}

// Le sceau : ses elements ne se confondent pas quand on deplace la coupure,
// et celui de l'administrateur est reste celui de la version a une seule
// personne (ses sessions d'alors valent encore).
func TestSceller(t *testing.T) {
	b := nouveauBanc(t)
	ss := b.s.sessions
	if ss.sceller("ab", "c") == ss.sceller("a", "bc") || ss.sceller("ab", "c") == ss.sceller("abc") || ss.sceller("a", "") == ss.sceller("a") {
		t.Error("elements confondus")
	}
	mac := hmac.New(sha256.New, ss.cle)
	mac.Write([]byte("ab\x00c"))
	if ss.sceller("ab", "c") != hex.EncodeToString(mac.Sum(nil)) {
		t.Error("le sceau a change de forme")
	}
}

// Le sceau de l'administrateur porte sur l'empreinte de son mot de passe : le
// fichier des sessions ne permet pas d'essayer des mots de passe plus vite
// que l'empreinte elle-meme.
func TestSceauDeLAdministrateur(t *testing.T) {
	b := nouveauBanc(t)
	ss := b.s.sessions
	rapide := ss.sceller(utilisateurTest, motDePasseTest)
	lent := ss.sceller("a", utilisateurTest, hex.EncodeToString(hacher(motDePasseTest, ss.selAdmin(), iterationsMotDePasse)))
	if b.s.adminSceau != lent || b.s.adminSceau == rapide {
		t.Fatal("le sceau de l'administrateur ne porte pas sur l'empreinte de son mot de passe")
	}
	if len(ss.selAdmin()) != tailleSel || string(ss.selAdmin()) != string(ss.selAdmin()) {
		t.Fatal("sel de l'administrateur instable")
	}
	jeton := b.connecter()
	fichier := filepath.Join(b.dossier, fichierSessions)
	brut, _ := os.ReadFile(fichier)
	if strings.Contains(string(brut), rapide) || !strings.Contains(string(brut), lent) {
		t.Fatal("le fichier des sessions garde un sceau calcule sur le mot de passe lui-meme")
	}
	// Une autre installation (autre cle) : autre sel, autre sceau.
	autre := nouveauBanc(t)
	if string(autre.s.sessions.selAdmin()) == string(ss.selAdmin()) || autre.s.adminSceau == b.s.adminSceau {
		t.Error("sel ou sceau communs a deux installations")
	}
	// Fichier de la version 1.0.0 : les sessions de l'administrateur y
	// portent l'ancien sceau. Elles sont gardees, et l'ancien sceau disparait
	// du fichier des le demarrage.
	var c contenuSessions
	if err := json.Unmarshal(brut, &c); err != nil || len(c.Sessions) != 1 {
		t.Fatalf("fichier des sessions : %v %s", err, brut)
	}
	c.Sessions[0].Sceau = rapide
	brut, _ = json.Marshal(c)
	if err := os.WriteFile(fichier, brut, 0o600); err != nil {
		t.Fatal(err)
	}
	s2, err := Nouveau(b.options())
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Fermer()
	brut, _ = os.ReadFile(fichier)
	if strings.Contains(string(brut), rapide) || !strings.Contains(string(brut), lent) {
		t.Fatalf("ancien sceau encore dans le fichier apres le demarrage : %s", brut)
	}
	b2 := &banc{t: t, s: s2, moteur: b.moteur, moteurs: b.moteurs, dossier: b.dossier}
	if w := b2.appeler(jeton, "Qui", "[]"); w.Code != http.StatusOK {
		t.Errorf("session de la version 1.0.0 perdue : %d %s", w.Code, w.Body)
	}
	// L'ancien sceau d'un autre mot de passe ne vaut rien.
	c.Sessions[0].Sceau = ss.sceller(utilisateurTest, motDePasseTest+"?")
	brut, _ = json.Marshal(c)
	_ = os.WriteFile(fichier, brut, 0o600)
	s3, err := Nouveau(b.options())
	if err != nil {
		t.Fatal(err)
	}
	defer s3.Fermer()
	b3 := &banc{t: t, s: s3, moteur: b.moteur, moteurs: b.moteurs, dossier: b.dossier}
	if w := b3.appeler(jeton, "Qui", "[]"); w.Code != http.StatusUnauthorized || s3.sessions.nombre() != 0 {
		t.Errorf("session a l'ancien sceau d'un autre mot de passe : %d", w.Code)
	}
	// Le sceau de l'administrateur ne vaut pas pour une autre personne.
	admin := b.connecter()
	marie, _ := b.installer(admin, "marie")
	b.s.sessions.mu.Lock()
	for _, x := range b.s.sessions.parHache {
		if x.Qui == IDAdmin {
			x.Qui = marie.ID
		}
	}
	b.s.sessions.mu.Unlock()
	if w := b.appeler(admin, "Qui", "[]"); w.Code != http.StatusUnauthorized {
		t.Errorf("session de l'administrateur acceptee pour marie : %d %s", w.Code, w.Body)
	}
}
