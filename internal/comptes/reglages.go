package comptes

// Reglages de l'ecran Administration, gardes dans le registre des comptes.
// Une valeur absente ou hors des choix proposes vaut son defaut : un registre
// retouche a la main ne peut pas sortir des bornes.

// Valeurs par defaut et bornes.
const (
	PeriodeSynchroDefaut  = 60  // minutes
	PlafondBlocageDefaut  = 100 // messages
	PlafondBlocageMin     = 10
	LettresMaxDefaut      = 100 // expediteurs
	HistoriqueJoursDefaut = 365
	// HistoriqueToujours : l'historique n'est pas elague par l'age (il reste
	// borne en nombre de lignes).
	HistoriqueToujours = -1
)

// Choix proposes.
var (
	PeriodesSynchro  = []int{30, 60, 180, 720}
	PlafondsBlocage  = []int{10, 25, 50, 100}
	ChoixLettresMax  = []int{50, 100, 200}
	DureesHistorique = []int{90, 365, HistoriqueToujours}
)

// Themes de l'interface : ThemeSysteme suit le reglage du systeme.
const (
	ThemeSysteme = ""
	ThemeClair   = "clair"
	ThemeSombre  = "sombre"
)

// Reglages : valeurs choisies dans l'ecran Administration. La valeur nulle
// de chaque champ est son defaut (voir Effectifs).
type Reglages struct {
	// PeriodeSynchro : minutes entre deux synchros automatiques d'un compte.
	PeriodeSynchro int `json:"periode_synchro,omitempty"`
	// PlafondBlocage : au-dela de ce nombre de messages d'expediteurs
	// bloques a deplacer d'un coup, rien ne part sans confirmation. Il ne
	// depasse jamais PlafondBlocageDefaut.
	PlafondBlocage int `json:"plafond_blocage,omitempty"`
	// LettresMax : nombre d'expediteurs de l'ecran Newsletters.
	LettresMax int `json:"lettres_max,omitempty"`
	// HistoriqueJours : age au-dela duquel l'historique des actions est
	// elague (HistoriqueToujours : jamais).
	HistoriqueJours int `json:"historique_jours,omitempty"`
	// Theme : ThemeSysteme, ThemeClair ou ThemeSombre.
	Theme string `json:"theme,omitempty"`
	// Daltonien : teintes de la carte et couleurs d'etat choisies pour
	// rester distinctes sans la perception du rouge et du vert.
	Daltonien bool `json:"daltonien,omitempty"`
}

func parmi(v int, choix []int, defaut int) int {
	for _, c := range choix {
		if v == c {
			return v
		}
	}
	return defaut
}

// Effectifs rend les reglages a appliquer : chaque valeur absente ou hors
// des choix proposes est remplacee par son defaut.
func (r Reglages) Effectifs() Reglages {
	e := Reglages{
		PeriodeSynchro:  parmi(r.PeriodeSynchro, PeriodesSynchro, PeriodeSynchroDefaut),
		PlafondBlocage:  r.PlafondBlocage,
		LettresMax:      parmi(r.LettresMax, ChoixLettresMax, LettresMaxDefaut),
		HistoriqueJours: parmi(r.HistoriqueJours, DureesHistorique, HistoriqueJoursDefaut),
		Daltonien:       r.Daltonien,
	}
	if e.PlafondBlocage < PlafondBlocageMin || e.PlafondBlocage > PlafondBlocageDefaut {
		e.PlafondBlocage = PlafondBlocageDefaut
	}
	if r.Theme == ThemeClair || r.Theme == ThemeSombre {
		e.Theme = r.Theme
	}
	return e
}
