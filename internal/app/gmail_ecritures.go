package app

// Ecritures du fork dans une boite Gmail.
//
//   - La mise en spam de messages choisis (clic droit, selection, messages des
//     expediteurs bloques) : de « Tous les messages » vers le dossier que Gmail
//     designe par \Junk, par le deplacement verifie de la mise a la corbeille
//     d'origine (synchro.MettreEnSpamGmail). Gmail garde le spam 30 jours :
//     rien n'est supprime. Meme deroulement qu'une ecriture d'une boite a
//     dossiers (ecrireOutlook) : une seule ecriture a la fois par compte, la
//     synchro arretee avant, l'avancement puis la fin emis, l'historique note.
//   - Le vidage du spam et de la corbeille : dans la vue « spam et corbeille »
//     du compte (gmail_rebut.go), par les vidages des boites a dossiers
//     (ViderIndesirablesOutlook, ViderCorbeilleOutlook). Ce sont les deux
//     seules ecritures ouvertes a la vue.

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/comptes"
	"github.com/louis49/purgatorius/internal/historique"
	"github.com/louis49/purgatorius/internal/secrets"
	"github.com/louis49/purgatorius/internal/synchro"
)

// estGmail : id est un compte Gmail enregistre (jamais sa vue « spam et
// corbeille »).
func estGmail(id string) bool {
	r, err := comptes.Lire()
	if err != nil {
		return false
	}
	c, ok := r.Compte(id)
	return ok && c.Fournisseur() == comptes.FournisseurGmail
}

// blocagesOuverts : la mise en indesirables et les expediteurs bloques sont
// proposes pour la boite de ce compte. Une boite a dossiers ou les ecritures
// sont ouvertes (ecrituresOuvertes), ou une boite Gmail.
func blocagesOuverts(c comptes.Compte) bool {
	return !c.Rebut && (c.Fournisseur() == comptes.FournisseurGmail || ecrituresOuvertes(c))
}

// vidageOuvert : action est un vidage que la boite de ce compte permet. Pour
// la vue « spam et corbeille » d'un compte Gmail, ce sont ses deux seules
// ecritures.
func vidageOuvert(c comptes.Compte, action string) bool {
	return c.Rebut && (action == actionVidage || action == actionVidageIndesirables)
}

// optionsVidageRebut : session d'ecriture dans la vue « spam et corbeille »
// d'un compte Gmail, pour ses seuls vidages. Comme sa session de lecture
// (optionsIMAP : les deux dossiers que le serveur designe, la session ouverte
// comme celle de la synchro du compte), les ecritures permises.
func (a *App) optionsVidageRebut(c comptes.Compte) synchro.OptionsDossiers {
	opt := a.optionsIMAP(c)
	opt.LectureSeule = !c.Rebut
	return opt
}

// mettreEnIndesirables deplace les messages uids (numeros du cache) vers le
// courrier indesirable de la boite du compte : dossier par dossier pour une
// boite a dossiers, de « Tous les messages » vers le spam pour une boite
// Gmail. action : actionIndesirables (demande a l'ecran) ou actionBlocage
// (messages des expediteurs bloques).
func (a *App) mettreEnIndesirables(id string, uids []uint32, attendu int, action string) ResultatCorbeille {
	if estGmail(id) {
		return a.ecrireGmail(id, attendu, action, func(ctx context.Context, cc *cache.Cache, opt synchro.Options, rappel func(string, int, int)) (synchro.BilanCorbeille, error) {
			return synchro.MettreEnSpamGmail(ctx, cc, opt, uids, attendu, rappel)
		})
	}
	return a.ecrireOutlook(id, attendu, action, func(ctx context.Context, cc *cache.Cache, opt synchro.OptionsDossiers, rappel func(string, int, int)) (synchro.BilanCorbeille, error) {
		return synchro.MettreEnIndesirablesDossiers(ctx, cc, opt, uids, attendu, rappel)
	})
}

// ecrireGmail : l'enveloppe d'une ecriture du fork dans « Tous les messages »
// d'un compte Gmail (voir ecrireOutlook). Les messages partis sortent du
// cache au fil de l'ecriture : pas de synchro de rattrapage du compte, seule
// sa vue « spam et corbeille » est relue.
func (a *App) ecrireGmail(id string, attendu int, action string, lancer func(context.Context, *cache.Cache, synchro.Options, func(string, int, int)) (synchro.BilanCorbeille, error)) ResultatCorbeille {
	a.mu.Lock()
	if err := a.verifierCompte(id); err != nil {
		a.mu.Unlock()
		return ResultatCorbeille{Code: synchro.ErreurAutre, Detail: err.Error()}
	}
	if a.corbeilles[id] != nil {
		a.mu.Unlock()
		return ResultatCorbeille{Code: "en_cours"}
	}
	a.corbeilles[id] = &ProgressionCorbeille{Compte: id, Etape: synchro.CorbeilleVerification, Total: attendu, Action: actionDeProgression(action)}
	a.mu.Unlock()
	res := a.ecritureGmail(id, action, lancer)
	a.mu.Lock()
	delete(a.corbeilles, id)
	a.mu.Unlock()
	// Les messages des expediteurs bloques sont notes par appliquerBlocages.
	if h := actionHistorique[action]; h != "" {
		a.noterEcriture(id, h, historique.Manuel, res, "")
	}
	a.emettre(EvCorbeilleFin, FinCorbeille{Compte: id, Resultat: res, Action: action})
	if res.Deplaces+res.Absents > 0 && suiteRebut {
		a.synchroniserRebut(id)
	}
	return res
}

func (a *App) ecritureGmail(id, action string, lancer func(context.Context, *cache.Cache, synchro.Options, func(string, int, int)) (synchro.BilanCorbeille, error)) ResultatCorbeille {
	quoi := "mise en spam"
	if action == actionBlocage {
		quoi = "blocage (mise en spam)"
	}
	if err := a.arreterSynchro(id, 10*time.Second); err != nil {
		return ResultatCorbeille{Code: synchro.ErreurAutre, Detail: err.Error()}
	}
	r, err := comptes.Lire()
	if err != nil {
		return ResultatCorbeille{Code: synchro.ErreurAutre, Detail: err.Error()}
	}
	c, ok := r.Compte(id)
	if !ok || c.Fournisseur() != comptes.FournisseurGmail {
		// Le mot de passe d'une autre boite ne doit jamais partir vers Gmail.
		return ResultatCorbeille{Code: synchro.ErreurAutre, Detail: "compte Gmail inconnu"}
	}
	mdp, err := secrets.Lire(secrets.Cle{ID: id, Adresse: c.Adresse})
	if err != nil {
		return ResultatCorbeille{Code: synchro.ErreurAutre, Detail: err.Error()}
	}
	cc, err := a.ouvrirCache(id)
	if err != nil {
		return ResultatCorbeille{Code: synchro.ErreurAutre, Detail: err.Error()}
	}
	defer cc.Fermer()

	debut := time.Now()
	opt := synchro.Options{Adresse: c.Adresse, MotDePasse: mdp, Connecter: a.connecterIMAP}
	b, err := lancer(a.contexte(), cc, opt, func(etape string, faits, total int) {
		p := ProgressionCorbeille{Compte: id, Etape: etape, Faits: faits, Total: total, Action: actionDeProgression(action)}
		a.mu.Lock()
		a.corbeilles[id] = &p
		a.mu.Unlock()
		a.emettre(EvCorbeille, p)
	})
	res := ResultatCorbeille{Deplaces: b.Deplaces, Taille: b.Taille, Absents: b.Absents, Ambigus: b.Ambigus, Refuses: b.Refuses}
	log.Printf("%s %s : %d faits, %d deja partis, %d ambigus, %d refuses, en %v", quoi, id, b.Deplaces, b.Absents, b.Ambigus, b.Refuses, time.Since(debut).Round(time.Millisecond))
	if err != nil {
		res.Detail = err.Error()
		switch {
		case errors.Is(err, synchro.ErrEcartCorbeille):
			res.Code = "ecart"
		case errors.Is(err, synchro.ErrNumerotation):
			res.Code = "numerotation"
		case errors.Is(err, synchro.ErrIndesirablesAbsent):
			res.Code = "indesirables_absent"
		default:
			res.Code = synchro.CodeErreur(err)
		}
		log.Printf("%s %s interrompue : %s (%s)", quoi, id, res.Code, res.Detail)
	}
	return res
}
