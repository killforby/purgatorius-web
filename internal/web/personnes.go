package web

// Ce qu'une personne connectee peut faire de son propre acces (changer son
// mot de passe), et ce que l'administrateur peut faire des autres personnes
// (les creer, leur redonner un mot de passe provisoire, les desactiver, les
// retirer). Codes de refus propres a ce fichier : « admin » (reserve a
// l'administrateur), « conteneur » (le mot de passe de l'administrateur se
// regle sur le conteneur), « identifiant » (invalide), « pris », « plein »
// (nombre maximal atteint), « introuvable », « confirmation » (l'identifiant
// retape ne correspond pas), « donnees » (donnees pas encore effacees).

import (
	"errors"
	"log"
	"net/http"
)

// changerMotDePasse : la personne connectee remplace son mot de passe. Ses
// autres sessions tombent ; celle-ci est rouverte.
func (s *Serveur) changerMotDePasse(w http.ResponseWriter, r *http.Request) {
	if !s.deLaPage(w, r) {
		return
	}
	_, qui, ok := s.session(w, r)
	if !ok {
		repondre(w, http.StatusUnauthorized, reponse{Code: "session"})
		return
	}
	if qui.admin {
		repondre(w, http.StatusForbidden, reponse{Code: "conteneur"})
		return
	}
	poste := posteDe(r)
	if d := s.garde.attente(poste); d > 0 {
		refuserAttente(w, d)
		return
	}
	var saisie struct {
		Actuel  string `json:"actuel"`
		Nouveau string `json:"nouveau"`
	}
	if !lireCorps(w, r, tailleMaxConnexion, &saisie) {
		return
	}
	// Le mot de passe actuel est redemande : une session laissee ouverte sur
	// un appareil ne suffit pas a s'approprier le compte.
	u, _ := s.registre.parID(qui.id)
	compte := compteDe(u.Identifiant)
	if d, ok := s.garde.entrer(poste); !ok {
		refuserAttente(w, d)
		return
	}
	juge := false
	defer func() {
		if !juge {
			s.garde.abandon(poste)
		}
	}()
	s.hachage <- struct{}{}
	bon := u.correspond(saisie.Actuel)
	<-s.hachage
	juge = true
	if !bon {
		s.garde.echec(poste, compte)
		s.pause(delaiEchec)
		repondre(w, http.StatusForbidden, reponse{Code: "refus", Secondes: secondes(s.garde.attente(poste))})
		return
	}
	s.garde.succes(poste, compte)
	if err := s.registre.definirMotDePasse(qui.id, saisie.Nouveau, false); err != nil {
		if !refuserMotDePasse(w, err) {
			repondre(w, http.StatusInternalServerError, reponse{Code: "demande"})
		}
		return
	}
	s.sessions.fermerCellesDe(qui.id)
	// Un seul cookie dans la reponse : celui de la session rouverte (et non
	// celui, deja perime, d'une prolongation de l'ancienne).
	w.Header().Del("Set-Cookie")
	if !s.ouvrirSession(w, qui) {
		repondre(w, http.StatusInternalServerError, reponse{Code: "demande"})
		return
	}
	log.Printf("web : mot de passe change (%s)", qui.id)
	repondre(w, http.StatusOK, reponse{OK: true})
}

// administrateur dit si la demande vient de l'administrateur connecte.
// ecriture : elle doit aussi venir de la page (voir deLaPage). Sinon la
// reponse est deja envoyee.
func (s *Serveur) administrateur(w http.ResponseWriter, r *http.Request, ecriture bool) bool {
	if ecriture && !s.deLaPage(w, r) {
		return false
	}
	if !ecriture && !lecture(w, r) {
		return false
	}
	_, qui, ok := s.session(w, r)
	if !ok {
		repondre(w, http.StatusUnauthorized, reponse{Code: "session"})
		return false
	}
	if !qui.admin {
		repondre(w, http.StatusForbidden, reponse{Code: "admin"})
		return false
	}
	return true
}

// vueUtilisateur : ce que l'administrateur voit d'une personne. Jamais
// l'empreinte de son mot de passe.
type vueUtilisateur struct {
	ID          string `json:"id"`
	Identifiant string `json:"identifiant"`
	Actif       bool   `json:"actif"`
	Provisoire  bool   `json:"provisoire"`
	Cree        int64  `json:"cree"`
	Connexion   int64  `json:"connexion"`
	// Suppression : personne retiree dont les donnees restent a effacer.
	Suppression bool `json:"suppression"`
}

func vueDe(u utilisateur) vueUtilisateur {
	return vueUtilisateur{u.ID, u.Identifiant, u.Actif, u.Provisoire, u.Cree, u.Connexion, u.Supprime}
}

// finirSuppressions retente d'effacer les donnees des personnes retirees.
func (s *Serveur) finirSuppressions() {
	for _, u := range s.registre.lister() {
		if !u.Supprime {
			continue
		}
		if err := s.moteurs.Supprimer(u.ID); err != nil {
			log.Printf("web : donnees de %s pas encore effacees (%v)", u.ID, err)
			continue
		}
		_ = s.registre.retirer(u.ID)
	}
}

func (s *Serveur) listerUtilisateurs(w http.ResponseWriter, r *http.Request) {
	if !s.administrateur(w, r, false) {
		return
	}
	s.finirSuppressions()
	vues := []vueUtilisateur{}
	for _, u := range s.registre.lister() {
		vues = append(vues, vueDe(u))
	}
	repondre(w, http.StatusOK, struct {
		Admin        string           `json:"admin"`
		Max          int              `json:"max"`
		Utilisateurs []vueUtilisateur `json:"utilisateurs"`
	}{s.adminNom, UtilisateursMax, vues})
}

func (s *Serveur) creerUtilisateur(w http.ResponseWriter, r *http.Request) {
	if !s.administrateur(w, r, true) {
		return
	}
	var saisie struct {
		Identifiant string `json:"identifiant"`
		MotDePasse  string `json:"motDePasse"`
	}
	if !lireCorps(w, r, tailleMaxConnexion, &saisie) {
		return
	}
	u, err := s.registre.creer(saisie.Identifiant, saisie.MotDePasse)
	switch {
	case errors.Is(err, ErrIdentifiantInvalide):
		repondre(w, http.StatusBadRequest, reponse{Code: "identifiant"})
	case errors.Is(err, ErrIdentifiantPris):
		repondre(w, http.StatusBadRequest, reponse{Code: "pris"})
	case errors.Is(err, ErrTropDUtilisateurs):
		repondre(w, http.StatusBadRequest, reponse{Code: "plein"})
	case err != nil:
		if !refuserMotDePasse(w, err) {
			repondre(w, http.StatusInternalServerError, reponse{Code: "demande"})
		}
	default:
		log.Printf("web : utilisateur cree (%s)", u.ID)
		repondre(w, http.StatusOK, struct {
			OK          bool           `json:"ok"`
			Utilisateur vueUtilisateur `json:"utilisateur"`
		}{true, vueDe(u)})
	}
}

// cible lit l'identifiant interne vise par une demande de l'administrateur
// et rend la personne. Faux : introuvable, la reponse est deja envoyee.
func (s *Serveur) cible(w http.ResponseWriter, id string) (utilisateur, bool) {
	u, ok := s.registre.parID(id)
	if !ok || u.Supprime {
		repondre(w, http.StatusNotFound, reponse{Code: "introuvable"})
		return utilisateur{}, false
	}
	return u, true
}

// reinitialiserMotDePasse : l'administrateur donne a la personne un nouveau
// mot de passe provisoire. Toutes ses sessions tombent.
func (s *Serveur) reinitialiserMotDePasse(w http.ResponseWriter, r *http.Request) {
	if !s.administrateur(w, r, true) {
		return
	}
	var saisie struct {
		ID         string `json:"id"`
		MotDePasse string `json:"motDePasse"`
	}
	if !lireCorps(w, r, tailleMaxConnexion, &saisie) {
		return
	}
	u, ok := s.cible(w, saisie.ID)
	if !ok {
		return
	}
	if err := s.registre.definirMotDePasse(u.ID, saisie.MotDePasse, true); err != nil {
		if !refuserMotDePasse(w, err) {
			repondre(w, http.StatusInternalServerError, reponse{Code: "demande"})
		}
		return
	}
	s.sessions.fermerCellesDe(u.ID)
	log.Printf("web : mot de passe provisoire redonne (%s)", u.ID)
	repondre(w, http.StatusOK, reponse{OK: true})
}

// activerUtilisateur : une personne desactivee ne peut plus se connecter, ses
// sessions tombent et son moteur s'arrete (plus de synchro automatique) ; ses
// donnees restent.
func (s *Serveur) activerUtilisateur(w http.ResponseWriter, r *http.Request) {
	if !s.administrateur(w, r, true) {
		return
	}
	var saisie struct {
		ID    string `json:"id"`
		Actif bool   `json:"actif"`
	}
	if !lireCorps(w, r, tailleMaxConnexion, &saisie) {
		return
	}
	u, ok := s.cible(w, saisie.ID)
	if !ok {
		return
	}
	if err := s.registre.modifier(u.ID, func(x *utilisateur) { x.Actif = saisie.Actif }); err != nil {
		repondre(w, http.StatusInternalServerError, reponse{Code: "demande"})
		return
	}
	s.suspendre(u.ID, !saisie.Actif)
	if saisie.Actif {
		go func() {
			if _, err := s.moteurDe(u.ID); err != nil {
				log.Printf("web : moteur %s non demarre (%v)", u.ID, err)
			}
		}()
	} else {
		s.sessions.fermerCellesDe(u.ID)
		go s.moteurs.Arreter(u.ID)
	}
	log.Printf("web : utilisateur %s (actif : %v)", u.ID, saisie.Actif)
	repondre(w, http.StatusOK, reponse{OK: true})
}

// supprimerUtilisateur retire une personne et efface ses donnees sur le
// serveur. L'identifiant retape par l'administrateur doit etre le sien.
func (s *Serveur) supprimerUtilisateur(w http.ResponseWriter, r *http.Request) {
	if !s.administrateur(w, r, true) {
		return
	}
	var saisie struct {
		ID          string `json:"id"`
		Identifiant string `json:"identifiant"`
	}
	if !lireCorps(w, r, tailleMaxConnexion, &saisie) {
		return
	}
	u, ok := s.cible(w, saisie.ID)
	if !ok {
		return
	}
	if saisie.Identifiant != u.Identifiant {
		repondre(w, http.StatusBadRequest, reponse{Code: "confirmation"})
		return
	}
	// D'abord la retirer de ceux qui peuvent se connecter ; ensuite seulement
	// arreter son moteur et effacer ses donnees. Si l'effacement echoue, elle
	// reste notee « a effacer » et l'effacement est retente.
	if err := s.registre.modifier(u.ID, func(x *utilisateur) { x.Supprime, x.Actif = true, false }); err != nil {
		repondre(w, http.StatusInternalServerError, reponse{Code: "demande"})
		return
	}
	s.sessions.fermerCellesDe(u.ID)
	s.suspendre(u.ID, true)
	if err := s.moteurs.Supprimer(u.ID); err != nil {
		log.Printf("web : donnees de %s pas encore effacees (%v)", u.ID, err)
		repondre(w, http.StatusInternalServerError, reponse{Code: "donnees"})
		return
	}
	if err := s.registre.retirer(u.ID); err != nil {
		repondre(w, http.StatusInternalServerError, reponse{Code: "demande"})
		return
	}
	log.Printf("web : utilisateur retire (%s)", u.ID)
	repondre(w, http.StatusOK, reponse{OK: true})
}
