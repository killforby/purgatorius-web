package app

// Synchro automatique : tant que l'application tourne (dans un conteneur,
// c'est en permanence, page web ouverte ou non), chaque compte deja
// synchronise une premiere fois est relu toutes les heures. La synchro est en
// lecture seule ; pour une boite Outlook, elle est suivie de l'application
// des expediteurs bloques (blocage_microsoft.go).
//
// Un compte n'est pas relance tant qu'une synchro ou une ecriture le concerne,
// ni pendant que la personne se sert de l'ecran : la carte et la liste se
// rechargent a la fin d'une synchro, ce qui lui ferait perdre sa selection.

import (
	"context"
	"log"
	"time"

	"github.com/louis49/purgatorius/internal/comptes"
)

const (
	// periodeSynchroAuto : delai entre deux synchros d'un compte, par
	// defaut (le reglage comptes.Reglages.PeriodeSynchro le remplace).
	periodeSynchroAuto = comptes.PeriodeSynchroDefaut * time.Minute
	// battementSynchroAuto : frequence a laquelle les comptes sont passes en
	// revue.
	battementSynchroAuto = time.Minute
	// reposSynchroAuto : temps sans action a l'ecran avant de lancer une
	// synchro automatique.
	reposSynchroAuto = 5 * time.Minute
)

// DefinirSynchroAuto active ou coupe la synchro automatique.
func (a *App) DefinirSynchroAuto(active bool) error {
	_, err := comptes.Modifier(func(r *comptes.Registre) error { r.SynchroManuelle = !active; return nil })
	return err
}

// NoterActivite : la personne vient de se servir de l'ecran (appele par
// l'interface, au plus quelques fois par minute). La synchro automatique
// attend qu'elle ait fini.
func (a *App) NoterActivite() {
	a.mu.Lock()
	a.activite = time.Now()
	a.mu.Unlock()
}

// oublierSynchroAuto : le compte part.
func (a *App) oublierSynchroAuto(id string) {
	a.mu.Lock()
	delete(a.essaisAuto, id)
	delete(a.motsDePasseRefuses, id)
	a.mu.Unlock()
}

// noterMotDePasseRefuse retient (ou oublie) que le serveur d'une boite IMAP
// generique a refuse son mot de passe : tant que c'est le cas, la synchro
// automatique ne la relance pas (voir App.motsDePasseRefuses). Une synchro
// lancee a la main reste possible.
func (a *App) noterMotDePasseRefuse(id string, refuse bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if refuse {
		a.motsDePasseRefuses[id] = true
	} else {
		delete(a.motsDePasseRefuses, id)
	}
}

// veilleSynchroAuto passe les comptes en revue a chaque battement, jusqu'a la
// fermeture de l'application.
func (a *App) veilleSynchroAuto(ctx context.Context) {
	t := time.NewTicker(battementSynchroAuto)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case maintenant := <-t.C:
			a.passeSynchroAuto(maintenant)
		}
	}
}

// passeSynchroAuto lance la synchro des comptes dont c'est l'heure et rend
// leurs identifiants. C'est l'heure d'un compte quand sa derniere synchro
// reussie et son dernier lancement automatique datent tous deux d'au moins
// periodeSynchroAuto : un compte en echec (reseau coupe, reconnexion a faire)
// n'est donc retente qu'une fois par periode. Une boite IMAP generique dont le
// mot de passe vient d'etre refuse n'est pas retentee du tout.
func (a *App) passeSynchroAuto(maintenant time.Time) []string {
	r, err := comptes.Lire()
	if err != nil || r.SynchroManuelle {
		return nil
	}
	a.mu.Lock()
	occupe := maintenant.Sub(a.activite) < reposSynchroAuto
	a.mu.Unlock()
	if occupe {
		return nil
	}
	periode := time.Duration(r.Reglages.Effectifs().PeriodeSynchro) * time.Minute
	var lances []string
	for _, c := range r.Comptes {
		// La premiere synchro se fait a l'ecran, a la demande.
		if !c.SynchroComplete {
			continue
		}
		a.mu.Lock()
		reference := a.essaisAuto[c.ID]
		if c.DerniereSynchro != nil && c.DerniereSynchro.After(reference) {
			reference = *c.DerniereSynchro
		}
		_, enSynchro := a.synchros[c.ID]
		pris := enSynchro || a.corbeilles[c.ID] != nil || a.suppressions[c.ID] || a.motsDePasseRefuses[c.ID]
		du := maintenant.Sub(reference) >= periode
		if du && !pris {
			a.essaisAuto[c.ID] = maintenant
		}
		a.mu.Unlock()
		if !du || pris {
			continue
		}
		if err := a.LancerSynchro(c.ID); err != nil {
			log.Printf("synchro automatique %s non lancee : %v", c.ID, err)
			continue
		}
		lances = append(lances, c.ID)
	}
	if len(lances) > 0 {
		log.Printf("synchro automatique : %d compte(s)", len(lances))
	}
	return lances
}
