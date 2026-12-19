export namespace app {
	
	export class LigneBlocage {
	    adresse: string;
	    nom: string;
	    messages: number;
	    deja: boolean;
	
	    static createFrom(source: any = {}) {
	        return new LigneBlocage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.adresse = source["adresse"];
	        this.nom = source["nom"];
	        this.messages = source["messages"];
	        this.deja = source["deja"];
	    }
	}
	export class ApercuBlocage {
	    lignes: LigneBlocage[];
	    autres: number;
	
	    static createFrom(source: any = {}) {
	        return new ApercuBlocage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.lignes = this.convertValues(source["lignes"], LigneBlocage);
	        this.autres = source["autres"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class LigneCorbeilleMS {
	    dossier: string;
	    role: string;
	    nombre: number;
	    taille: number;
	    deplacable: boolean;
	
	    static createFrom(source: any = {}) {
	        return new LigneCorbeilleMS(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.dossier = source["dossier"];
	        this.role = source["role"];
	        this.nombre = source["nombre"];
	        this.taille = source["taille"];
	        this.deplacable = source["deplacable"];
	    }
	}
	export class ApercuCorbeilleMS {
	    lignes: LigneCorbeilleMS[];
	    corbeilleNombre: number;
	    corbeilleTaille: number;
	
	    static createFrom(source: any = {}) {
	        return new ApercuCorbeilleMS(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.lignes = this.convertValues(source["lignes"], LigneCorbeilleMS);
	        this.corbeilleNombre = source["corbeilleNombre"];
	        this.corbeilleTaille = source["corbeilleTaille"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ApercuIndesirables {
	    nombre: number;
	    taille: number;
	    deja: number;
	    fixes: number;
	
	    static createFrom(source: any = {}) {
	        return new ApercuIndesirables(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.nombre = source["nombre"];
	        this.taille = source["taille"];
	        this.deja = source["deja"];
	        this.fixes = source["fixes"];
	    }
	}
	export class PieceApercu {
	    nom: string;
	    type: string;
	    taille: number;
	    integree: boolean;
	
	    static createFrom(source: any = {}) {
	        return new PieceApercu(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.nom = source["nom"];
	        this.type = source["type"];
	        this.taille = source["taille"];
	        this.integree = source["integree"];
	    }
	}
	export class ApercuMessageMS {
	    ok: boolean;
	    code?: string;
	    detail?: string;
	    texte: string;
	    tronque: boolean;
	    depuisHtml: boolean;
	    incomplet: boolean;
	    pieces: PieceApercu[];
	
	    static createFrom(source: any = {}) {
	        return new ApercuMessageMS(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.code = source["code"];
	        this.detail = source["detail"];
	        this.texte = source["texte"];
	        this.tronque = source["tronque"];
	        this.depuisHtml = source["depuisHtml"];
	        this.incomplet = source["incomplet"];
	        this.pieces = this.convertValues(source["pieces"], PieceApercu);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class LigneSignalement {
	    uid: number;
	    expediteur: string;
	    nom: string;
	    objet: string;
	    taille: number;
	
	    static createFrom(source: any = {}) {
	        return new LigneSignalement(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.uid = source["uid"];
	        this.expediteur = source["expediteur"];
	        this.nom = source["nom"];
	        this.objet = source["objet"];
	        this.taille = source["taille"];
	    }
	}
	export class ApercuSignalement {
	    configure: boolean;
	    identifiant: string;
	    nombre: number;
	    max: number;
	    taille: number;
	    lignes: LigneSignalement[];
	    tropGros: number;
	
	    static createFrom(source: any = {}) {
	        return new ApercuSignalement(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.configure = source["configure"];
	        this.identifiant = source["identifiant"];
	        this.nombre = source["nombre"];
	        this.max = source["max"];
	        this.taille = source["taille"];
	        this.lignes = this.convertValues(source["lignes"], LigneSignalement);
	        this.tropGros = source["tropGros"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ExpediteurIndesirable {
	    adresse: string;
	    nom: string;
	    messages: number;
	    taille: number;
	    bloque: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ExpediteurIndesirable(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.adresse = source["adresse"];
	        this.nom = source["nom"];
	        this.messages = source["messages"];
	        this.taille = source["taille"];
	        this.bloque = source["bloque"];
	    }
	}
	export class ApercuVidageIndesirables {
	    nombre: number;
	    taille: number;
	    expediteurs: ExpediteurIndesirable[];
	    autres: number;
	
	    static createFrom(source: any = {}) {
	        return new ApercuVidageIndesirables(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.nombre = source["nombre"];
	        this.taille = source["taille"];
	        this.expediteurs = this.convertValues(source["expediteurs"], ExpediteurIndesirable);
	        this.autres = source["autres"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class CompteHistorique {
	    id: string;
	    nom: string;
	
	    static createFrom(source: any = {}) {
	        return new CompteHistorique(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.nom = source["nom"];
	    }
	}
	export class CompteVue {
	    id: string;
	    nom: string;
	    adresse: string;
	    couleur: string;
	    fournisseur: string;
	    synchroComplete: boolean;
	    derniereSynchro: string;
	    hote: string;
	    lectureSeule: boolean;
	
	    static createFrom(source: any = {}) {
	        return new CompteVue(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.nom = source["nom"];
	        this.adresse = source["adresse"];
	        this.couleur = source["couleur"];
	        this.fournisseur = source["fournisseur"];
	        this.synchroComplete = source["synchroComplete"];
	        this.derniereSynchro = source["derniereSynchro"];
	        this.hote = source["hote"];
	        this.lectureSeule = source["lectureSeule"];
	    }
	}
	export class DemandeConnexionMS {
	    mode: string;
	    codeUtilisateur: string;
	    adresse: string;
	    expireSecondes: number;
	    url: string;
	    code: string;
	    detail: string;
	
	    static createFrom(source: any = {}) {
	        return new DemandeConnexionMS(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mode = source["mode"];
	        this.codeUtilisateur = source["codeUtilisateur"];
	        this.adresse = source["adresse"];
	        this.expireSecondes = source["expireSecondes"];
	        this.url = source["url"];
	        this.code = source["code"];
	        this.detail = source["detail"];
	    }
	}
	export class EtatApp {
	    comptes: CompteVue[];
	    actif: string;
	    langue: string;
	    version: string;
	    coffreRepli: boolean;
	    systeme: string;
	    synchroAuto: boolean;
	    reglages: comptes.Reglages;
	    erreur: string;
	
	    static createFrom(source: any = {}) {
	        return new EtatApp(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.comptes = this.convertValues(source["comptes"], CompteVue);
	        this.actif = source["actif"];
	        this.langue = source["langue"];
	        this.version = source["version"];
	        this.coffreRepli = source["coffreRepli"];
	        this.systeme = source["systeme"];
	        this.synchroAuto = source["synchroAuto"];
	        this.reglages = this.convertValues(source["reglages"], comptes.Reglages);
	        this.erreur = source["erreur"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class EtatBlocages {
	    bloques: cache.Bloque[];
	    journal: cache.EntreeBlocage[];
	    enAttente: number;
	    plafond: number;
	
	    static createFrom(source: any = {}) {
	        return new EtatBlocages(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.bloques = this.convertValues(source["bloques"], cache.Bloque);
	        this.journal = this.convertValues(source["journal"], cache.EntreeBlocage);
	        this.enAttente = source["enAttente"];
	        this.plafond = source["plafond"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class EtatLettres {
	    lignes: cache.Lettre[];
	    analyseLe: number;
	    lot: number;
	
	    static createFrom(source: any = {}) {
	        return new EtatLettres(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.lignes = this.convertValues(source["lignes"], cache.Lettre);
	        this.analyseLe = source["analyseLe"];
	        this.lot = source["lot"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class LigneRebut {
	    dossier: string;
	    nombre: number;
	    taille: number;
	
	    static createFrom(source: any = {}) {
	        return new LigneRebut(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.dossier = source["dossier"];
	        this.nombre = source["nombre"];
	        this.taille = source["taille"];
	    }
	}
	export class EtatRebut {
	    vue: string;
	    synchronise: boolean;
	    indesirables: LigneRebut;
	    corbeille: LigneRebut;
	
	    static createFrom(source: any = {}) {
	        return new EtatRebut(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.vue = source["vue"];
	        this.synchronise = source["synchronise"];
	        this.indesirables = this.convertValues(source["indesirables"], LigneRebut);
	        this.corbeille = this.convertValues(source["corbeille"], LigneRebut);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class EtatSignalSpam {
	    configure: boolean;
	    identifiant: string;
	
	    static createFrom(source: any = {}) {
	        return new EtatSignalSpam(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.configure = source["configure"];
	        this.identifiant = source["identifiant"];
	    }
	}
	
	export class IssueSignalement {
	    uid: number;
	    ok: boolean;
	    code?: string;
	    detail?: string;
	
	    static createFrom(source: any = {}) {
	        return new IssueSignalement(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.uid = source["uid"];
	        this.ok = source["ok"];
	        this.code = source["code"];
	        this.detail = source["detail"];
	    }
	}
	
	
	export class LigneDesinscription {
	    expediteur: string;
	    nom: string;
	    messages: number;
	    taille: number;
	    methode: string;
	    cible: string;
	    lien: string;
	    ouvrable?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new LigneDesinscription(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.expediteur = source["expediteur"];
	        this.nom = source["nom"];
	        this.messages = source["messages"];
	        this.taille = source["taille"];
	        this.methode = source["methode"];
	        this.cible = source["cible"];
	        this.lien = source["lien"];
	        this.ouvrable = source["ouvrable"];
	    }
	}
	
	
	export class NouveauCompte {
	    nom: string;
	    adresse: string;
	    couleur: string;
	    motDePasse: string;
	    fournisseur: string;
	    hote: string;
	    port: number;
	    identifiant: string;
	
	    static createFrom(source: any = {}) {
	        return new NouveauCompte(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.nom = source["nom"];
	        this.adresse = source["adresse"];
	        this.couleur = source["couleur"];
	        this.motDePasse = source["motDePasse"];
	        this.fournisseur = source["fournisseur"];
	        this.hote = source["hote"];
	        this.port = source["port"];
	        this.identifiant = source["identifiant"];
	    }
	}
	
	export class PreparationDesinscription {
	    ok: boolean;
	    code?: string;
	    detail?: string;
	    lignes: LigneDesinscription[];
	    autres: number;
	
	    static createFrom(source: any = {}) {
	        return new PreparationDesinscription(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.code = source["code"];
	        this.detail = source["detail"];
	        this.lignes = this.convertValues(source["lignes"], LigneDesinscription);
	        this.autres = source["autres"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ProgressionCorbeille {
	    compte: string;
	    etape: string;
	    faits: number;
	    total: number;
	    action?: string;
	
	    static createFrom(source: any = {}) {
	        return new ProgressionCorbeille(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.compte = source["compte"];
	        this.etape = source["etape"];
	        this.faits = source["faits"];
	        this.total = source["total"];
	        this.action = source["action"];
	    }
	}
	export class ResultatAnalyse {
	    ok: boolean;
	    code?: string;
	    detail?: string;
	    lus: number;
	
	    static createFrom(source: any = {}) {
	        return new ResultatAnalyse(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.code = source["code"];
	        this.detail = source["detail"];
	        this.lus = source["lus"];
	    }
	}
	export class ResultatBlocages {
	    compte: string;
	    deplaces: number;
	    expediteurs: number;
	    refuses: number;
	    enAttente: number;
	    code?: string;
	    detail?: string;
	
	    static createFrom(source: any = {}) {
	        return new ResultatBlocages(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.compte = source["compte"];
	        this.deplaces = source["deplaces"];
	        this.expediteurs = source["expediteurs"];
	        this.refuses = source["refuses"];
	        this.enAttente = source["enAttente"];
	        this.code = source["code"];
	        this.detail = source["detail"];
	    }
	}
	export class ResultatConnexionMS {
	    ok: boolean;
	    code: string;
	    detail: string;
	    url: string;
	
	    static createFrom(source: any = {}) {
	        return new ResultatConnexionMS(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.code = source["code"];
	        this.detail = source["detail"];
	        this.url = source["url"];
	    }
	}
	export class ResultatCorbeille {
	    deplaces: number;
	    taille: number;
	    absents: number;
	    ambigus: number;
	    refuses: number;
	    code: string;
	    detail: string;
	
	    static createFrom(source: any = {}) {
	        return new ResultatCorbeille(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.deplaces = source["deplaces"];
	        this.taille = source["taille"];
	        this.absents = source["absents"];
	        this.ambigus = source["ambigus"];
	        this.refuses = source["refuses"];
	        this.code = source["code"];
	        this.detail = source["detail"];
	    }
	}
	export class ResultatDesinscription {
	    expediteur: string;
	    ok: boolean;
	    code?: string;
	    detail?: string;
	
	    static createFrom(source: any = {}) {
	        return new ResultatDesinscription(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.expediteur = source["expediteur"];
	        this.ok = source["ok"];
	        this.code = source["code"];
	        this.detail = source["detail"];
	    }
	}
	export class ResultatOuverture {
	    expediteur: string;
	    ok: boolean;
	    code?: string;
	    detail?: string;
	    site?: string;
	    texte?: string;
	    tronque?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ResultatOuverture(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.expediteur = source["expediteur"];
	        this.ok = source["ok"];
	        this.code = source["code"];
	        this.detail = source["detail"];
	        this.site = source["site"];
	        this.texte = source["texte"];
	        this.tronque = source["tronque"];
	    }
	}
	export class ResultatRechercheTexte {
	    ok: boolean;
	    code?: string;
	    detail?: string;
	    trouves: number;
	    dossiers: number;
	    ignores: number;
	    sansAccents: boolean;
	    mots: string;
	
	    static createFrom(source: any = {}) {
	        return new ResultatRechercheTexte(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.code = source["code"];
	        this.detail = source["detail"];
	        this.trouves = source["trouves"];
	        this.dossiers = source["dossiers"];
	        this.ignores = source["ignores"];
	        this.sansAccents = source["sansAccents"];
	        this.mots = source["mots"];
	    }
	}
	export class ResultatSignalSpam {
	    ok: boolean;
	    verifie: boolean;
	    code?: string;
	    detail?: string;
	
	    static createFrom(source: any = {}) {
	        return new ResultatSignalSpam(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.verifie = source["verifie"];
	        this.code = source["code"];
	        this.detail = source["detail"];
	    }
	}
	export class ResultatSignalement {
	    code?: string;
	    detail?: string;
	    acceptes: number[];
	    issues: IssueSignalement[];
	
	    static createFrom(source: any = {}) {
	        return new ResultatSignalement(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.detail = source["detail"];
	        this.acceptes = source["acceptes"];
	        this.issues = this.convertValues(source["issues"], IssueSignalement);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ResultatTest {
	    ok: boolean;
	    messages: number;
	    code: string;
	    detail: string;
	
	    static createFrom(source: any = {}) {
	        return new ResultatTest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.messages = source["messages"];
	        this.code = source["code"];
	        this.detail = source["detail"];
	    }
	}
	export class ResultatTestIMAP {
	    ok: boolean;
	    messages: number;
	    dossiers: microsoft.Dossier[];
	    capacites: string[];
	    accueil: string;
	    hote: string;
	    port: number;
	    deplacement: boolean;
	    suppressionCiblee: boolean;
	    corbeilleDesignee: boolean;
	    indesirablesDesignes: boolean;
	    ecritures: boolean;
	    code: string;
	    detail: string;
	
	    static createFrom(source: any = {}) {
	        return new ResultatTestIMAP(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.messages = source["messages"];
	        this.dossiers = this.convertValues(source["dossiers"], microsoft.Dossier);
	        this.capacites = source["capacites"];
	        this.accueil = source["accueil"];
	        this.hote = source["hote"];
	        this.port = source["port"];
	        this.deplacement = source["deplacement"];
	        this.suppressionCiblee = source["suppressionCiblee"];
	        this.corbeilleDesignee = source["corbeilleDesignee"];
	        this.indesirablesDesignes = source["indesirablesDesignes"];
	        this.ecritures = source["ecritures"];
	        this.code = source["code"];
	        this.detail = source["detail"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ResultatTestMS {
	    ok: boolean;
	    messages: number;
	    dossiers: microsoft.Dossier[];
	    capacites: string[];
	    code: string;
	    detail: string;
	
	    static createFrom(source: any = {}) {
	        return new ResultatTestMS(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.messages = source["messages"];
	        this.dossiers = this.convertValues(source["dossiers"], microsoft.Dossier);
	        this.capacites = source["capacites"];
	        this.code = source["code"];
	        this.detail = source["detail"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SaisieIMAP {
	    adresse: string;
	    identifiant: string;
	    motDePasse: string;
	    hote: string;
	    port: number;
	
	    static createFrom(source: any = {}) {
	        return new SaisieIMAP(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.adresse = source["adresse"];
	        this.identifiant = source["identifiant"];
	        this.motDePasse = source["motDePasse"];
	        this.hote = source["hote"];
	        this.port = source["port"];
	    }
	}
	export class TotauxRecherche {
	    rapideNombre: number;
	    rapideTaille: number;
	    nombre: number;
	    taille: number;
	    texte: boolean;
	
	    static createFrom(source: any = {}) {
	        return new TotauxRecherche(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rapideNombre = source["rapideNombre"];
	        this.rapideTaille = source["rapideTaille"];
	        this.nombre = source["nombre"];
	        this.taille = source["taille"];
	        this.texte = source["texte"];
	    }
	}
	export class VueHistorique {
	    lignes: historique.Entree[];
	    total: number;
	    supprimes: number;
	    liberes: number;
	    comptes: CompteHistorique[];
	    conservation: number;
	    lignesMax: number;
	
	    static createFrom(source: any = {}) {
	        return new VueHistorique(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.lignes = this.convertValues(source["lignes"], historique.Entree);
	        this.total = source["total"];
	        this.supprimes = source["supprimes"];
	        this.liberes = source["liberes"];
	        this.comptes = this.convertValues(source["comptes"], CompteHistorique);
	        this.conservation = source["conservation"];
	        this.lignesMax = source["lignesMax"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace cache {
	
	export class Bloque {
	    adresse: string;
	    nom: string;
	    depuis: number;
	    deplaces: number;
	
	    static createFrom(source: any = {}) {
	        return new Bloque(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.adresse = source["adresse"];
	        this.nom = source["nom"];
	        this.depuis = source["depuis"];
	        this.deplaces = source["deplaces"];
	    }
	}
	export class DetailMessage {
	    objet: string;
	    expediteur: string;
	    nom: string;
	    date: number;
	    taille: number;
	    lu: boolean;
	    categorie: string;
	    libelles: string[];
	    gmMsgId: string;
	    boite: string;
	    destinataires: string[];
	
	    static createFrom(source: any = {}) {
	        return new DetailMessage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.objet = source["objet"];
	        this.expediteur = source["expediteur"];
	        this.nom = source["nom"];
	        this.date = source["date"];
	        this.taille = source["taille"];
	        this.lu = source["lu"];
	        this.categorie = source["categorie"];
	        this.libelles = source["libelles"];
	        this.gmMsgId = source["gmMsgId"];
	        this.boite = source["boite"];
	        this.destinataires = source["destinataires"];
	    }
	}
	export class Repartition {
	    cle: string;
	    libelle: string;
	    nombre: number;
	    taille: number;
	
	    static createFrom(source: any = {}) {
	        return new Repartition(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.cle = source["cle"];
	        this.libelle = source["libelle"];
	        this.nombre = source["nombre"];
	        this.taille = source["taille"];
	    }
	}
	export class Detail {
	    nombre: number;
	    taille: number;
	    premiere: number;
	    derniere: number;
	    nonLus: number;
	    parAnnee: Repartition[];
	    expediteurs: Repartition[];
	    destinataires: Repartition[];
	    pieces: Repartition[];
	    categories: Repartition[];
	    message?: DetailMessage;
	
	    static createFrom(source: any = {}) {
	        return new Detail(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.nombre = source["nombre"];
	        this.taille = source["taille"];
	        this.premiere = source["premiere"];
	        this.derniere = source["derniere"];
	        this.nonLus = source["nonLus"];
	        this.parAnnee = this.convertValues(source["parAnnee"], Repartition);
	        this.expediteurs = this.convertValues(source["expediteurs"], Repartition);
	        this.destinataires = this.convertValues(source["destinataires"], Repartition);
	        this.pieces = this.convertValues(source["pieces"], Repartition);
	        this.categories = this.convertValues(source["categories"], Repartition);
	        this.message = this.convertValues(source["message"], DetailMessage);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class EntreeBlocage {
	    date: number;
	    adresse: string;
	    nombre: number;
	
	    static createFrom(source: any = {}) {
	        return new EntreeBlocage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.date = source["date"];
	        this.adresse = source["adresse"];
	        this.nombre = source["nombre"];
	    }
	}
	export class EtatPurgatoire {
	    nombre: number;
	    taille: number;
	    pj: number;
	    nonLus: number;
	    totalNombre: number;
	    totalTaille: number;
	
	    static createFrom(source: any = {}) {
	        return new EtatPurgatoire(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.nombre = source["nombre"];
	        this.taille = source["taille"];
	        this.pj = source["pj"];
	        this.nonLus = source["nonLus"];
	        this.totalNombre = source["totalNombre"];
	        this.totalTaille = source["totalTaille"];
	    }
	}
	export class Filtre {
	    axe: string;
	    valeur: string;
	    exclure: string[];
	
	    static createFrom(source: any = {}) {
	        return new Filtre(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.axe = source["axe"];
	        this.valeur = source["valeur"];
	        this.exclure = source["exclure"];
	    }
	}
	export class IndexListe {
	    uids: number[];
	    tailles: number[];
	
	    static createFrom(source: any = {}) {
	        return new IndexListe(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.uids = source["uids"];
	        this.tailles = source["tailles"];
	    }
	}
	export class Lettre {
	    adresse: string;
	    nom: string;
	    messages: number;
	    taille: number;
	    dernier: number;
	    methode: string;
	    cible: string;
	    ouvrable: boolean;
	    luLe: number;
	    demandeLe: number;
	    moyen: string;
	    depuis: number;
	    bloque: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Lettre(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.adresse = source["adresse"];
	        this.nom = source["nom"];
	        this.messages = source["messages"];
	        this.taille = source["taille"];
	        this.dernier = source["dernier"];
	        this.methode = source["methode"];
	        this.cible = source["cible"];
	        this.ouvrable = source["ouvrable"];
	        this.luLe = source["luLe"];
	        this.demandeLe = source["demandeLe"];
	        this.moyen = source["moyen"];
	        this.depuis = source["depuis"];
	        this.bloque = source["bloque"];
	    }
	}
	export class LigneDossier {
	    dossier: string;
	    role: string;
	    nombre: number;
	    taille: number;
	
	    static createFrom(source: any = {}) {
	        return new LigneDossier(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.dossier = source["dossier"];
	        this.role = source["role"];
	        this.nombre = source["nombre"];
	        this.taille = source["taille"];
	    }
	}
	export class LigneLibelle {
	    libelle: string;
	    nombre: number;
	    taille: number;
	
	    static createFrom(source: any = {}) {
	        return new LigneLibelle(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.libelle = source["libelle"];
	        this.nombre = source["nombre"];
	        this.taille = source["taille"];
	    }
	}
	export class LigneMessage {
	    uid: number;
	    gmMsgId: string;
	    objet: string;
	    expediteur: string;
	    nom: string;
	    destinataire: string;
	    date: number;
	    taille: number;
	    pj: number;
	    lu: boolean;
	    boite: string;
	    libelles: string[];
	
	    static createFrom(source: any = {}) {
	        return new LigneMessage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.uid = source["uid"];
	        this.gmMsgId = source["gmMsgId"];
	        this.objet = source["objet"];
	        this.expediteur = source["expediteur"];
	        this.nom = source["nom"];
	        this.destinataire = source["destinataire"];
	        this.date = source["date"];
	        this.taille = source["taille"];
	        this.pj = source["pj"];
	        this.lu = source["lu"];
	        this.boite = source["boite"];
	        this.libelles = source["libelles"];
	    }
	}
	export class Lot {
	    uids: number[];
	    nombre: number;
	    taille: number;
	    ecart: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Lot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.uids = source["uids"];
	        this.nombre = source["nombre"];
	        this.taille = source["taille"];
	        this.ecart = source["ecart"];
	    }
	}
	export class Mots {
	    recherche: string;
	    texte: boolean;
	    libelle: string;
	
	    static createFrom(source: any = {}) {
	        return new Mots(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.recherche = source["recherche"];
	        this.texte = source["texte"];
	        this.libelle = source["libelle"];
	    }
	}
	export class Noeud {
	    cle: string;
	    libelle: string;
	    domaine: string;
	    nombre: number;
	    taille: number;
	    autres: number;
	    exclure: string[];
	
	    static createFrom(source: any = {}) {
	        return new Noeud(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.cle = source["cle"];
	        this.libelle = source["libelle"];
	        this.domaine = source["domaine"];
	        this.nombre = source["nombre"];
	        this.taille = source["taille"];
	        this.autres = source["autres"];
	        this.exclure = source["exclure"];
	    }
	}
	export class Niveau {
	    axe: string;
	    noeuds: Noeud[];
	    nombre: number;
	    taille: number;
	
	    static createFrom(source: any = {}) {
	        return new Niveau(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.axe = source["axe"];
	        this.noeuds = this.convertValues(source["noeuds"], Noeud);
	        this.nombre = source["nombre"];
	        this.taille = source["taille"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class RequeteBloc {
	    chemin: Filtre[];
	    boite: string;
	    lecture: string;
	    nombre: number;
	    taille: number;
	    recherche: string;
	    texte: boolean;
	    libelle: string;
	
	    static createFrom(source: any = {}) {
	        return new RequeteBloc(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.chemin = this.convertValues(source["chemin"], Filtre);
	        this.boite = source["boite"];
	        this.lecture = source["lecture"];
	        this.nombre = source["nombre"];
	        this.taille = source["taille"];
	        this.recherche = source["recherche"];
	        this.texte = source["texte"];
	        this.libelle = source["libelle"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class RequeteCarte {
	    axes: string[];
	    chemin: Filtre[];
	    metrique: string;
	    boite: string;
	    lecture: string;
	    recherche: string;
	    texte: boolean;
	    libelle: string;
	
	    static createFrom(source: any = {}) {
	        return new RequeteCarte(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.axes = source["axes"];
	        this.chemin = this.convertValues(source["chemin"], Filtre);
	        this.metrique = source["metrique"];
	        this.boite = source["boite"];
	        this.lecture = source["lecture"];
	        this.recherche = source["recherche"];
	        this.texte = source["texte"];
	        this.libelle = source["libelle"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class RequeteDetail {
	    chemin: Filtre[];
	    uid: number;
	    metrique: string;
	    boite: string;
	    lecture: string;
	    recherche: string;
	    texte: boolean;
	    libelle: string;
	
	    static createFrom(source: any = {}) {
	        return new RequeteDetail(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.chemin = this.convertValues(source["chemin"], Filtre);
	        this.uid = source["uid"];
	        this.metrique = source["metrique"];
	        this.boite = source["boite"];
	        this.lecture = source["lecture"];
	        this.recherche = source["recherche"];
	        this.texte = source["texte"];
	        this.libelle = source["libelle"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class RequeteListe {
	    chemin: Filtre[];
	    boite: string;
	    lecture: string;
	    tri: string;
	    desc: boolean;
	    purgatoire: boolean;
	    recherche: string;
	    texte: boolean;
	    libelle: string;
	
	    static createFrom(source: any = {}) {
	        return new RequeteListe(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.chemin = this.convertValues(source["chemin"], Filtre);
	        this.boite = source["boite"];
	        this.lecture = source["lecture"];
	        this.tri = source["tri"];
	        this.desc = source["desc"];
	        this.purgatoire = source["purgatoire"];
	        this.recherche = source["recherche"];
	        this.texte = source["texte"];
	        this.libelle = source["libelle"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Resume {
	    messages: number;
	    expediteurs: number;
	    domaines: number;
	    fils: number;
	    taille: number;
	    premiereDate: number;
	    derniereDate: number;
	
	    static createFrom(source: any = {}) {
	        return new Resume(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.messages = source["messages"];
	        this.expediteurs = source["expediteurs"];
	        this.domaines = source["domaines"];
	        this.fils = source["fils"];
	        this.taille = source["taille"];
	        this.premiereDate = source["premiereDate"];
	        this.derniereDate = source["derniereDate"];
	    }
	}

}

export namespace comptes {
	
	export class Reglages {
	    periode_synchro?: number;
	    plafond_blocage?: number;
	    lettres_max?: number;
	    historique_jours?: number;
	    theme?: string;
	    daltonien?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Reglages(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.periode_synchro = source["periode_synchro"];
	        this.plafond_blocage = source["plafond_blocage"];
	        this.lettres_max = source["lettres_max"];
	        this.historique_jours = source["historique_jours"];
	        this.theme = source["theme"];
	        this.daltonien = source["daltonien"];
	    }
	}

}

export namespace generique {
	
	export class Prereglage {
	    cle: string;
	    nom: string;
	    hote: string;
	    port: number;
	    domaines: string[];
	
	    static createFrom(source: any = {}) {
	        return new Prereglage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.cle = source["cle"];
	        this.nom = source["nom"];
	        this.hote = source["hote"];
	        this.port = source["port"];
	        this.domaines = source["domaines"];
	    }
	}

}

export namespace historique {
	
	export class Entree {
	    date: number;
	    compte: string;
	    nom?: string;
	    action: string;
	    mode?: string;
	    nombre?: number;
	    taille?: number;
	    laisses?: number;
	    issue: string;
	    code?: string;
	    qui?: string;
	
	    static createFrom(source: any = {}) {
	        return new Entree(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.date = source["date"];
	        this.compte = source["compte"];
	        this.nom = source["nom"];
	        this.action = source["action"];
	        this.mode = source["mode"];
	        this.nombre = source["nombre"];
	        this.taille = source["taille"];
	        this.laisses = source["laisses"];
	        this.issue = source["issue"];
	        this.code = source["code"];
	        this.qui = source["qui"];
	    }
	}

}

export namespace microsoft {
	
	export class Dossier {
	    nom: string;
	    role: string;
	    attributs: string[];
	    messages: number;
	    compte: boolean;
	    devine: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Dossier(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.nom = source["nom"];
	        this.role = source["role"];
	        this.attributs = source["attributs"];
	        this.messages = source["messages"];
	        this.compte = source["compte"];
	        this.devine = source["devine"];
	    }
	}

}

